package main

import (
	"errors"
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

	cfg, err := LoadConfigFromEnv()
	if err != nil {
		t.Fatalf("LoadConfigFromEnv() unexpected error: %v", err)
	}
	cfg.FrontendDistPath = distDir

	app := awscdk.NewApp(nil)
	stack := NewInfraStack(app, "TestStack", &InfraStackProps{
		Config: cfg,
	})
	return assertions.Template_FromStack(stack, nil)
}

func TestObservabilityResources(t *testing.T) {
	t.Setenv("ALERT_EMAIL", "alerts@example.com")
	t.Setenv("MONTHLY_BUDGET_USD", "")
	t.Setenv("MAIL_RELAY_DOMAIN", "")

	template := synthTestTemplate(t)

	// Log retention policies
	template.ResourceCountIs(jsii.String("AWS::Logs::LogGroup"), jsii.Number(2))
	template.HasResourceProperties(jsii.String("AWS::Logs::LogGroup"), map[string]any{
		"RetentionInDays": 30,
	})
	template.HasResourceProperties(jsii.String("AWS::Logs::LogGroup"), map[string]any{
		"RetentionInDays": 14,
	})
	template.HasResourceProperties(jsii.String("AWS::Lambda::Function"), map[string]any{
		"Runtime": "provided.al2023",
		"LoggingConfig": map[string]any{
			"LogGroup": assertions.Match_AnyValue(),
		},
	})

	// SNS alerts topic, email subscription, and Budgets publish policy
	template.ResourceCountIs(jsii.String("AWS::SNS::Topic"), jsii.Number(1))
	template.HasResourceProperties(jsii.String("AWS::SNS::Subscription"), map[string]any{
		"Protocol": "email",
		"Endpoint": "alerts@example.com",
	})
	template.HasResourceProperties(jsii.String("AWS::SNS::TopicPolicy"), map[string]any{
		"PolicyDocument": map[string]any{
			"Statement": assertions.Match_ArrayWith(&[]any{
				assertions.Match_ObjectLike(&map[string]any{
					"Sid":    "AWSBudgetsSNSPublishingPermissions",
					"Effect": "Allow",
					"Action": "sns:Publish",
					"Principal": map[string]any{
						"Service": "budgets.amazonaws.com",
					},
				}),
			}),
		},
	})

	// CloudWatch alarms (Lambda errors, API 5xx, SES bounce & complaint rates)
	template.ResourceCountIs(jsii.String("AWS::CloudWatch::Alarm"), jsii.Number(4))
	template.HasResourceProperties(jsii.String("AWS::CloudWatch::Alarm"), map[string]any{
		"Namespace":        "AWS/Lambda",
		"MetricName":       "Errors",
		"Threshold":        1,
		"TreatMissingData": "notBreaching",
	})
	template.HasResourceProperties(jsii.String("AWS::CloudWatch::Alarm"), map[string]any{
		"Namespace":        "AWS/ApiGateway",
		"MetricName":       "5xx",
		"Threshold":        1,
		"TreatMissingData": "notBreaching",
	})
	template.HasResourceProperties(jsii.String("AWS::CloudWatch::Alarm"), map[string]any{
		"Namespace":        "AWS/SES",
		"MetricName":       "Reputation.BounceRate",
		"Threshold":        0.05,
		"TreatMissingData": "notBreaching",
	})
	template.HasResourceProperties(jsii.String("AWS::CloudWatch::Alarm"), map[string]any{
		"Namespace":        "AWS/SES",
		"MetricName":       "Reputation.ComplaintRate",
		"Threshold":        0.001,
		"TreatMissingData": "notBreaching",
	})

	// Monthly cost budget ($5 default, 80% actual, 100% actual, 100% forecasted)
	template.ResourceCountIs(jsii.String("AWS::Budgets::Budget"), jsii.Number(1))
	template.HasResourceProperties(jsii.String("AWS::Budgets::Budget"), map[string]any{
		"Budget": map[string]any{
			"BudgetName": "pyeonhee-monthly-cost",
			"BudgetType": "COST",
			"TimeUnit":   "MONTHLY",
			"BudgetLimit": map[string]any{
				"Amount": 5,
				"Unit":   "USD",
			},
		},
		"NotificationsWithSubscribers": assertions.Match_ArrayWith(&[]any{
			assertions.Match_ObjectLike(&map[string]any{
				"Notification": map[string]any{
					"NotificationType": "ACTUAL",
					"Threshold":        80,
				},
			}),
			assertions.Match_ObjectLike(&map[string]any{
				"Notification": map[string]any{
					"NotificationType": "ACTUAL",
					"Threshold":        100,
				},
			}),
			assertions.Match_ObjectLike(&map[string]any{
				"Notification": map[string]any{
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

	template.HasResourceProperties(jsii.String("AWS::Budgets::Budget"), map[string]any{
		"Budget": map[string]any{
			"BudgetLimit": map[string]any{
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

	template.HasResourceProperties(jsii.String("AWS::CloudFront::Distribution"), map[string]any{
		"DistributionConfig": map[string]any{
			"Aliases": []any{"example.com", "www.example.com"},
			"ViewerCertificate": map[string]any{
				"AcmCertificateArn": certArn,
			},
		},
	})

	template.HasResourceProperties(jsii.String("AWS::Lambda::Function"), map[string]any{
		"Environment": map[string]any{
			"Variables": map[string]any{
				"MEDIA_BASE_URL": "https://example.com",
			},
		},
	})

	template.HasOutput(jsii.String("SiteUrl"), map[string]any{
		"Value": "https://example.com",
	})

	fns := template.FindResources(jsii.String("AWS::CloudFront::Function"), nil)
	if len(*fns) != 1 {
		t.Fatalf("expected 1 CloudFront Function, got %d", len(*fns))
	}
	for _, raw := range *fns {
		props := (*raw)["Properties"].(map[string]any)
		code := props["FunctionCode"].(string)
		if !strings.Contains(code, `var canonical = "example.com";`) || !strings.Contains(code, "statusCode: 301") {
			t.Fatalf("expected canonical redirect in FunctionCode, got:\n%s", code)
		}
	}
}

func TestSesDomainIdentityPolicy(t *testing.T) {
	t.Setenv("SES_FROM_EMAIL", " noreply@example.com ")

	template := synthTestTemplate(t)

	template.HasResourceProperties(jsii.String("AWS::Lambda::Function"), map[string]any{
		"Environment": map[string]any{
			"Variables": map[string]any{
				"SES_FROM_EMAIL": "noreply@example.com",
			},
		},
	})

	template.HasResourceProperties(jsii.String("AWS::IAM::Policy"), map[string]any{
		"PolicyDocument": map[string]any{
			"Statement": assertions.Match_ArrayWith(&[]any{
				assertions.Match_ObjectLike(&map[string]any{
					"Effect": "Allow",
					"Action": []any{"ses:SendEmail", "ses:SendRawEmail"},
					"Resource": []any{
						map[string]any{
							"Fn::Join": []any{
								"",
								assertions.Match_ArrayWith(&[]any{":identity/noreply@example.com"}),
							},
						},
						map[string]any{
							"Fn::Join": []any{
								"",
								assertions.Match_ArrayWith(&[]any{":identity/example.com"}),
							},
						},
					},
					"Condition": map[string]any{
						"StringEquals": map[string]any{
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

	template.HasResourceProperties(jsii.String("AWS::ApiGatewayV2::Route"), map[string]any{
		"RouteKey": "POST /api/listings/publish",
	})

	template.HasResourceProperties(jsii.String("AWS::ApiGatewayV2::Stage"), map[string]any{
		"RouteSettings": map[string]any{
			"POST /api/listings/publish": map[string]any{
				"ThrottlingRateLimit":  5,
				"ThrottlingBurstLimit": 10,
			},
		},
	})
}

func TestManageAndTakedownRoutesAndThrottle(t *testing.T) {
	template := synthTestTemplate(t)

	for _, routeKey := range []string{"POST /api/listings/manage", "POST /api/listings/takedown"} {
		template.HasResourceProperties(jsii.String("AWS::ApiGatewayV2::Route"), map[string]any{
			"RouteKey": routeKey,
		})
		template.HasResourceProperties(jsii.String("AWS::ApiGatewayV2::Stage"), map[string]any{
			"RouteSettings": map[string]any{
				routeKey: map[string]any{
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
		props := (*raw)["Properties"].(map[string]any)
		routeKey := props["RouteKey"].(string)
		routeLogicalIDs[routeKey] = logicalID
	}

	stages := template.FindResources(jsii.String("AWS::ApiGatewayV2::Stage"), nil)
	if len(*stages) != 1 {
		t.Fatalf("expected 1 API Gateway Stage, got %d", len(*stages))
	}

	for _, raw := range *stages {
		res := *raw
		props := res["Properties"].(map[string]any)
		routeSettings, ok := props["RouteSettings"].(map[string]any)
		if !ok || len(routeSettings) == 0 {
			t.Fatalf("expected non-empty RouteSettings on stage, got %v", props["RouteSettings"])
		}

		dependsOn := map[string]bool{}
		switch deps := res["DependsOn"].(type) {
		case string:
			dependsOn[deps] = true
		case []any:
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
		template.HasResourceProperties(jsii.String("AWS::Lambda::Function"), map[string]any{
			"Environment": map[string]any{
				"Variables": map[string]any{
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
		template.HasResourceProperties(jsii.String("AWS::Lambda::Function"), map[string]any{
			"Environment": map[string]any{
				"Variables": map[string]any{
					"PINS_ENABLED":    "true",
					"POSTING_ENABLED": "false",
				},
			},
		})
	})
}

func TestReportAlertWiring(t *testing.T) {
	t.Setenv("MAIL_RELAY_DOMAIN", "")
	template := synthTestTemplate(t)

	template.HasResourceProperties(jsii.String("AWS::Lambda::Function"), map[string]any{
		"Environment": map[string]any{
			"Variables": map[string]any{
				"ALERTS_TOPIC_ARN": assertions.Match_AnyValue(),
			},
		},
	})

	template.HasResourceProperties(jsii.String("AWS::IAM::Policy"), map[string]any{
		"PolicyDocument": map[string]any{
			"Statement": assertions.Match_ArrayWith(&[]any{
				assertions.Match_ObjectLike(&map[string]any{
					"Effect": "Allow",
					"Action": "sns:Publish",
				}),
			}),
		},
	})
}

func TestMailRelayResourcesOmittedWhenDomainUnset(t *testing.T) {
	t.Setenv("MAIL_RELAY_DOMAIN", "")
	template := synthTestTemplate(t)

	template.ResourceCountIs(jsii.String("AWS::SES::ReceiptRuleSet"), jsii.Number(0))
	template.ResourceCountIs(jsii.String("AWS::SES::ReceiptRule"), jsii.Number(0))
}

func TestMailRelayResourcesWhenDomainSet(t *testing.T) {
	t.Setenv("SES_FROM_EMAIL", "noreply@example.com")
	t.Setenv("MAIL_RELAY_DOMAIN", " Reply.Example.COM ")
	t.Setenv("MAIL_OVERRIDE_TO", " dev@example.com ")

	template := synthTestTemplate(t)

	// JobsFunction gets MAIL_RELAY_DOMAIN and MAIL_OVERRIDE_TO
	template.HasResourceProperties(jsii.String("AWS::Lambda::Function"), map[string]any{
		"Environment": map[string]any{
			"Variables": map[string]any{
				"MAIL_RELAY_DOMAIN": "reply.example.com",
				"MAIL_OVERRIDE_TO":  "dev@example.com",
				"ALERTS_TOPIC_ARN":  assertions.Match_AnyValue(),
			},
		},
	})

	// MailRelayFunction gets inbound bucket, prefix, SES, relay domain, and override
	template.HasResourceProperties(jsii.String("AWS::Lambda::Function"), map[string]any{
		"Environment": map[string]any{
			"Variables": map[string]any{
				"TABLE_NAME":          assertions.Match_AnyValue(),
				"INBOUND_MAIL_BUCKET": assertions.Match_AnyValue(),
				"INBOUND_MAIL_PREFIX": "inbound/",
				"SES_FROM_EMAIL":      "noreply@example.com",
				"MAIL_RELAY_DOMAIN":   "reply.example.com",
				"MAIL_OVERRIDE_TO":    "dev@example.com",
			},
		},
	})

	// InboundMailBucket has 1-day lifecycle rule on inbound/
	template.HasResourceProperties(jsii.String("AWS::S3::Bucket"), map[string]any{
		"LifecycleConfiguration": map[string]any{
			"Rules": assertions.Match_ArrayWith(&[]any{
				assertions.Match_ObjectLike(&map[string]any{
					"Prefix":           "inbound/",
					"ExpirationInDays": 1,
					"Status":           "Enabled",
				}),
			}),
		},
	})

	// SES ReceiptRuleSet + ReceiptRule (S3 -> Lambda)
	template.ResourceCountIs(jsii.String("AWS::SES::ReceiptRuleSet"), jsii.Number(1))
	template.HasResourceProperties(jsii.String("AWS::SES::ReceiptRuleSet"), map[string]any{
		"RuleSetName": "pyeonhee-mail-relay",
	})
	template.ResourceCountIs(jsii.String("AWS::SES::ReceiptRule"), jsii.Number(1))
	template.HasResourceProperties(jsii.String("AWS::SES::ReceiptRule"), map[string]any{
		"Rule": map[string]any{
			"Enabled":     true,
			"ScanEnabled": true,
			"Recipients":  []any{"reply.example.com"},
			"Actions": []any{
				map[string]any{
					"S3Action": map[string]any{
						"BucketName":      assertions.Match_AnyValue(),
						"ObjectKeyPrefix": "inbound/",
					},
				},
				map[string]any{
					"LambdaAction": map[string]any{
						"FunctionArn":    assertions.Match_AnyValue(),
						"InvocationType": "Event",
					},
				},
			},
		},
	})

	// Extra CloudWatch error alarm for MailRelayFunction (4 base + 1 relay = 5)
	template.ResourceCountIs(jsii.String("AWS::CloudWatch::Alarm"), jsii.Number(5))

	// Stack output for one-time rule set activation
	template.HasOutput(jsii.String("MailRelayRuleSetName"), map[string]any{
		"Value": assertions.Match_AnyValue(),
	})
}

func TestRunReturnsErrorOnInvalidConfig(t *testing.T) {
	t.Setenv("UPLOAD_CORS_ORIGINS", "")

	if err := run(); !errors.Is(err, ErrInvalidConfig) {
		t.Fatalf("run() err = %v, want %v", err, ErrInvalidConfig)
	}
}
