package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/aws/aws-cdk-go/awscdk/v2"
	"github.com/aws/aws-cdk-go/awscdk/v2/assertions"
	"github.com/aws/jsii-runtime-go"
)

func synthTestTemplate(t *testing.T) assertions.Template {
	t.Helper()
	t.Setenv("UPLOAD_CORS_ORIGINS", "https://example.com")

	distDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(distDir, "index.html"), []byte("<html></html>"), 0o600); err != nil {
		t.Fatalf("write dummy frontend asset: %v", err)
	}

	app := awscdk.NewApp(nil)
	stack := NewInfraStack(app, "TestStack", &InfraStackProps{
		FrontendDistPath: distDir,
	})
	return assertions.Template_FromStack(stack, nil)
}

func TestObservabilityResources(t *testing.T) {
	t.Setenv("ALERT_EMAIL", "alerts@example.com")
	t.Setenv("MONTHLY_BUDGET_USD", "")

	template := synthTestTemplate(t)

	// Log retention policies
	template.ResourceCountIs(jsii.String("AWS::Logs::LogGroup"), jsii.Number(2))
	template.HasResourceProperties(jsii.String("AWS::Logs::LogGroup"), map[string]interface{}{
		"RetentionInDays": 30,
	})
	template.HasResourceProperties(jsii.String("AWS::Logs::LogGroup"), map[string]interface{}{
		"RetentionInDays": 14,
	})
	template.HasResourceProperties(jsii.String("AWS::Lambda::Function"), map[string]interface{}{
		"Runtime": "provided.al2023",
		"LoggingConfig": map[string]interface{}{
			"LogGroup": assertions.Match_AnyValue(),
		},
	})

	// SNS alerts topic, email subscription, and Budgets publish policy
	template.ResourceCountIs(jsii.String("AWS::SNS::Topic"), jsii.Number(1))
	template.HasResourceProperties(jsii.String("AWS::SNS::Subscription"), map[string]interface{}{
		"Protocol": "email",
		"Endpoint": "alerts@example.com",
	})
	template.HasResourceProperties(jsii.String("AWS::SNS::TopicPolicy"), map[string]interface{}{
		"PolicyDocument": map[string]interface{}{
			"Statement": assertions.Match_ArrayWith(&[]interface{}{
				assertions.Match_ObjectLike(&map[string]interface{}{
					"Sid":    "AWSBudgetsSNSPublishingPermissions",
					"Effect": "Allow",
					"Action": "sns:Publish",
					"Principal": map[string]interface{}{
						"Service": "budgets.amazonaws.com",
					},
				}),
			}),
		},
	})

	// CloudWatch alarms (Lambda errors, API 5xx, SES bounce & complaint rates)
	template.ResourceCountIs(jsii.String("AWS::CloudWatch::Alarm"), jsii.Number(4))
	template.HasResourceProperties(jsii.String("AWS::CloudWatch::Alarm"), map[string]interface{}{
		"Namespace":        "AWS/Lambda",
		"MetricName":       "Errors",
		"Threshold":        1,
		"TreatMissingData": "notBreaching",
	})
	template.HasResourceProperties(jsii.String("AWS::CloudWatch::Alarm"), map[string]interface{}{
		"Namespace":        "AWS/ApiGateway",
		"MetricName":       "5xx",
		"Threshold":        1,
		"TreatMissingData": "notBreaching",
	})
	template.HasResourceProperties(jsii.String("AWS::CloudWatch::Alarm"), map[string]interface{}{
		"Namespace":        "AWS/SES",
		"MetricName":       "Reputation.BounceRate",
		"Threshold":        0.05,
		"TreatMissingData": "notBreaching",
	})
	template.HasResourceProperties(jsii.String("AWS::CloudWatch::Alarm"), map[string]interface{}{
		"Namespace":        "AWS/SES",
		"MetricName":       "Reputation.ComplaintRate",
		"Threshold":        0.001,
		"TreatMissingData": "notBreaching",
	})

	// Monthly cost budget ($5 default, 80% actual, 100% actual, 100% forecasted)
	template.ResourceCountIs(jsii.String("AWS::Budgets::Budget"), jsii.Number(1))
	template.HasResourceProperties(jsii.String("AWS::Budgets::Budget"), map[string]interface{}{
		"Budget": map[string]interface{}{
			"BudgetName": "pyeonhee-monthly-cost",
			"BudgetType": "COST",
			"TimeUnit":   "MONTHLY",
			"BudgetLimit": map[string]interface{}{
				"Amount": 5,
				"Unit":   "USD",
			},
		},
		"NotificationsWithSubscribers": assertions.Match_ArrayWith(&[]interface{}{
			assertions.Match_ObjectLike(&map[string]interface{}{
				"Notification": map[string]interface{}{
					"NotificationType": "ACTUAL",
					"Threshold":        80,
				},
			}),
			assertions.Match_ObjectLike(&map[string]interface{}{
				"Notification": map[string]interface{}{
					"NotificationType": "ACTUAL",
					"Threshold":        100,
				},
			}),
			assertions.Match_ObjectLike(&map[string]interface{}{
				"Notification": map[string]interface{}{
					"NotificationType": "FORECASTED",
					"Threshold":        100,
				},
			}),
		}),
	})
}

func TestBudgetCustomLimit(t *testing.T) {
	t.Setenv("MONTHLY_BUDGET_USD", "15")

	template := synthTestTemplate(t)

	template.HasResourceProperties(jsii.String("AWS::Budgets::Budget"), map[string]interface{}{
		"Budget": map[string]interface{}{
			"BudgetLimit": map[string]interface{}{
				"Amount": 15,
				"Unit":   "USD",
			},
		},
	})
}

func TestCustomDomainAndRedirect(t *testing.T) {
	certArn := "arn:aws:acm:us-east-1:123456789012:certificate/test-cert"
	t.Setenv("SITE_DOMAIN", "example.com")
	t.Setenv("SITE_CERTIFICATE_ARN", certArn)

	template := synthTestTemplate(t)

	template.HasResourceProperties(jsii.String("AWS::CloudFront::Distribution"), map[string]interface{}{
		"DistributionConfig": map[string]interface{}{
			"Aliases": []interface{}{"example.com", "www.example.com"},
			"ViewerCertificate": map[string]interface{}{
				"AcmCertificateArn": certArn,
			},
		},
	})

	template.HasResourceProperties(jsii.String("AWS::Lambda::Function"), map[string]interface{}{
		"Environment": map[string]interface{}{
			"Variables": map[string]interface{}{
				"MEDIA_BASE_URL": "https://example.com",
			},
		},
	})

	template.HasOutput(jsii.String("SiteUrl"), map[string]interface{}{
		"Value": "https://example.com",
	})

	fns := template.FindResources(jsii.String("AWS::CloudFront::Function"), nil)
	if len(*fns) != 1 {
		t.Fatalf("expected 1 CloudFront Function, got %d", len(*fns))
	}
	for _, raw := range *fns {
		props := (*raw)["Properties"].(map[string]interface{})
		code := props["FunctionCode"].(string)
		if !strings.Contains(code, `var canonical = "example.com";`) || !strings.Contains(code, "statusCode: 301") {
			t.Fatalf("expected canonical redirect in FunctionCode, got:\n%s", code)
		}
	}
}

func TestSesDomainIdentityPolicy(t *testing.T) {
	t.Setenv("SES_FROM_EMAIL", "noreply@example.com")

	template := synthTestTemplate(t)

	template.HasResourceProperties(jsii.String("AWS::IAM::Policy"), map[string]interface{}{
		"PolicyDocument": map[string]interface{}{
			"Statement": assertions.Match_ArrayWith(&[]interface{}{
				assertions.Match_ObjectLike(&map[string]interface{}{
					"Effect": "Allow",
					"Action": []interface{}{"ses:SendEmail", "ses:SendRawEmail"},
					"Resource": []interface{}{
						map[string]interface{}{
							"Fn::Join": []interface{}{
								"",
								assertions.Match_ArrayWith(&[]interface{}{":identity/noreply@example.com"}),
							},
						},
						map[string]interface{}{
							"Fn::Join": []interface{}{
								"",
								assertions.Match_ArrayWith(&[]interface{}{":identity/example.com"}),
							},
						},
					},
					"Condition": map[string]interface{}{
						"StringEquals": map[string]interface{}{
							"ses:FromAddress": "noreply@example.com",
						},
					},
				}),
			}),
		},
	})
}

func TestPublishListingRouteAndThrottle(t *testing.T) {
	template := synthTestTemplate(t)

	template.HasResourceProperties(jsii.String("AWS::ApiGatewayV2::Route"), map[string]interface{}{
		"RouteKey": "POST /api/listings/publish",
	})

	template.HasResourceProperties(jsii.String("AWS::ApiGatewayV2::Stage"), map[string]interface{}{
		"RouteSettings": map[string]interface{}{
			"POST /api/listings/publish": map[string]interface{}{
				"ThrottlingRateLimit":  5,
				"ThrottlingBurstLimit": 10,
			},
		},
	})
}

func TestManageAndTakedownRoutesAndThrottle(t *testing.T) {
	template := synthTestTemplate(t)

	for _, routeKey := range []string{"POST /api/listings/manage", "POST /api/listings/takedown"} {
		template.HasResourceProperties(jsii.String("AWS::ApiGatewayV2::Route"), map[string]interface{}{
			"RouteKey": routeKey,
		})
		template.HasResourceProperties(jsii.String("AWS::ApiGatewayV2::Stage"), map[string]interface{}{
			"RouteSettings": map[string]interface{}{
				routeKey: map[string]interface{}{
					"ThrottlingRateLimit":  5,
					"ThrottlingBurstLimit": 10,
				},
			},
		})
	}
}

func TestStageRouteSettingsDependOnRoutes(t *testing.T) {
	template := synthTestTemplate(t)

	routeLogicalIDs := map[string]string{}
	routes := template.FindResources(jsii.String("AWS::ApiGatewayV2::Route"), nil)
	for logicalID, raw := range *routes {
		props := (*raw)["Properties"].(map[string]interface{})
		routeKey := props["RouteKey"].(string)
		routeLogicalIDs[routeKey] = logicalID
	}

	stages := template.FindResources(jsii.String("AWS::ApiGatewayV2::Stage"), nil)
	if len(*stages) != 1 {
		t.Fatalf("expected 1 API Gateway Stage, got %d", len(*stages))
	}

	for _, raw := range *stages {
		res := *raw
		props := res["Properties"].(map[string]interface{})
		routeSettings, ok := props["RouteSettings"].(map[string]interface{})
		if !ok || len(routeSettings) == 0 {
			t.Fatalf("expected non-empty RouteSettings on stage, got %v", props["RouteSettings"])
		}

		dependsOn := map[string]bool{}
		switch deps := res["DependsOn"].(type) {
		case string:
			dependsOn[deps] = true
		case []interface{}:
			for _, d := range deps {
				if id, ok := d.(string); ok {
					dependsOn[id] = true
				}
			}
		}

		for routeKey := range routeSettings {
			logicalID, exists := routeLogicalIDs[routeKey]
			if !exists {
				t.Fatalf("RouteSettings references unknown route %q", routeKey)
			}
			if !dependsOn[logicalID] {
				t.Errorf("Stage DependsOn missing route %q (%s); got %v", routeKey, logicalID, res["DependsOn"])
			}
		}
	}
}

func TestFeatureGateLambdaEnvVars(t *testing.T) {
	t.Run("defaults", func(t *testing.T) {
		t.Setenv("PINS_ENABLED", "")
		t.Setenv("POSTING_ENABLED", "")

		template := synthTestTemplate(t)
		template.HasResourceProperties(jsii.String("AWS::Lambda::Function"), map[string]interface{}{
			"Environment": map[string]interface{}{
				"Variables": map[string]interface{}{
					"PINS_ENABLED":    "false",
					"POSTING_ENABLED": "true",
				},
			},
		})
	})

	t.Run("overrides", func(t *testing.T) {
		t.Setenv("PINS_ENABLED", "true")
		t.Setenv("POSTING_ENABLED", "false")

		template := synthTestTemplate(t)
		template.HasResourceProperties(jsii.String("AWS::Lambda::Function"), map[string]interface{}{
			"Environment": map[string]interface{}{
				"Variables": map[string]interface{}{
					"PINS_ENABLED":    "true",
					"POSTING_ENABLED": "false",
				},
			},
		})
	})
}
