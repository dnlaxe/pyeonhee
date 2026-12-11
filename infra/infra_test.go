package main

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/aws/aws-cdk-go/awscdk/v2"
	"github.com/aws/aws-cdk-go/awscdk/v2/assertions"
	"github.com/aws/jsii-runtime-go"
	"github.com/cdklabs/cdk-nag-go/cdknag/v3"
)

func defaultTestConfig(t *testing.T) StackConfig {
	t.Helper()

	distDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(distDir, "index.html"), []byte("<html></html>"), 0o600); err != nil {
		t.Fatalf("write dummy frontend asset: %v", err)
	}

	cfg := DefaultStackConfig()
	cfg.UploadCORSOrigins = []string{"https://example.com"}
	cfg.FrontendDistPath = distDir
	return cfg
}

// synthTestTemplate synthesizes InfraStack directly from cfg without touching os.Getenv.
// Tests calling this helper must not use t.Parallel(): jsii-runtime-go's singleton
// kernel process is not safe for concurrent use.
func synthTestTemplate(t *testing.T, cfg StackConfig) assertions.Template {
	t.Helper()

	app := awscdk.NewApp(nil)
	stack := NewInfraStack(app, "TestStack", &InfraStackProps{
		Config: cfg,
	})
	return assertions.Template_FromStack(stack, nil)
}

func TestObservabilityResources(t *testing.T) {
	cfg := defaultTestConfig(t)
	cfg.AlertEmail = "alerts@example.com"

	template := synthTestTemplate(t, cfg)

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
	cfg := defaultTestConfig(t)
	cfg.MonthlyBudgetUSD = 15

	template := synthTestTemplate(t, cfg)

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
	cfg := defaultTestConfig(t)
	cfg.SiteDomain = "example.com"
	cfg.SiteCertificateARN = certArn

	template := synthTestTemplate(t, cfg)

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
		props, ok := (*raw)["Properties"].(map[string]any)
		if !ok {
			t.Fatalf("expected Properties map, got %T", (*raw)["Properties"])
		}
		code, ok := props["FunctionCode"].(string)
		if !ok {
			t.Fatalf("expected FunctionCode string, got %T", props["FunctionCode"])
		}
		if !strings.Contains(code, `var canonical = "example.com";`) || !strings.Contains(code, "statusCode: 301") {
			t.Fatalf("expected canonical redirect in FunctionCode, got:\n%s", code)
		}
	}
}

func TestSesDomainIdentityPolicy(t *testing.T) {
	cfg := defaultTestConfig(t)
	cfg.SESFromEmail = "noreply@example.com"

	template := synthTestTemplate(t, cfg)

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
						map[string]any{
							"Fn::Join": []any{
								"",
								assertions.Match_ArrayWith(&[]any{":configuration-set/"}),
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
	template := synthTestTemplate(t, defaultTestConfig(t))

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
	template := synthTestTemplate(t, defaultTestConfig(t))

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
	template := synthTestTemplate(t, defaultTestConfig(t))

	routeLogicalIDs := map[string]string{}
	routes := template.FindResources(jsii.String("AWS::ApiGatewayV2::Route"), nil)
	for logicalID, raw := range *routes {
		props, ok := (*raw)["Properties"].(map[string]any)
		if !ok {
			t.Fatalf("route %s: expected Properties map, got %T", logicalID, (*raw)["Properties"])
		}
		routeKey, ok := props["RouteKey"].(string)
		if !ok {
			t.Fatalf("route %s: expected RouteKey string, got %T", logicalID, props["RouteKey"])
		}
		routeLogicalIDs[routeKey] = logicalID
	}

	stages := template.FindResources(jsii.String("AWS::ApiGatewayV2::Stage"), nil)
	if len(*stages) != 1 {
		t.Fatalf("expected 1 API Gateway Stage, got %d", len(*stages))
	}

	for _, raw := range *stages {
		res := *raw
		props, ok := res["Properties"].(map[string]any)
		if !ok {
			t.Fatalf("stage: expected Properties map, got %T", res["Properties"])
		}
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
		template := synthTestTemplate(t, defaultTestConfig(t))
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
		cfg := defaultTestConfig(t)
		cfg.PinsEnabled = true
		cfg.PostingEnabled = false

		template := synthTestTemplate(t, cfg)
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
	template := synthTestTemplate(t, defaultTestConfig(t))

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
	template := synthTestTemplate(t, defaultTestConfig(t))

	template.ResourceCountIs(jsii.String("AWS::SES::ReceiptRuleSet"), jsii.Number(0))
	template.ResourceCountIs(jsii.String("AWS::SES::ReceiptRule"), jsii.Number(0))
}

func TestMailRelayResourcesWhenDomainSet(t *testing.T) {
	cfg := defaultTestConfig(t)
	cfg.SESFromEmail = "noreply@example.com"
	cfg.MailRelayDomain = "reply.example.com"
	cfg.MailOverrideTo = "dev@example.com"

	template := synthTestTemplate(t, cfg)

	// JobsFunction gets MAIL_RELAY_DOMAIN and MAIL_OVERRIDE_TO
	template.HasResourceProperties(jsii.String("AWS::Lambda::Function"), map[string]any{
		"Environment": map[string]any{
			"Variables": map[string]any{
				"MAIL_RELAY_DOMAIN":     "reply.example.com",
				"MAIL_OVERRIDE_TO":      "dev@example.com",
				"ALERTS_TOPIC_ARN":      assertions.Match_AnyValue(),
				"SES_CONFIGURATION_SET": assertions.Match_AnyValue(),
			},
		},
	})

	// MailRelayFunction gets inbound bucket, prefix, SES, relay domain, and override
	template.HasResourceProperties(jsii.String("AWS::Lambda::Function"), map[string]any{
		"Environment": map[string]any{
			"Variables": map[string]any{
				"TABLE_NAME":            assertions.Match_AnyValue(),
				"INBOUND_MAIL_BUCKET":   assertions.Match_AnyValue(),
				"INBOUND_MAIL_PREFIX":   "inbound/",
				"SES_FROM_EMAIL":        "noreply@example.com",
				"SES_CONFIGURATION_SET": assertions.Match_AnyValue(),
				"MAIL_RELAY_DOMAIN":     "reply.example.com",
				"MAIL_OVERRIDE_TO":      "dev@example.com",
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

func TestMailConfigurationSetAndEventDestination(t *testing.T) {
	cfg := defaultTestConfig(t)
	template := synthTestTemplate(t, cfg)

	template.ResourceCountIs(jsii.String("AWS::SES::ConfigurationSet"), jsii.Number(1))
	template.HasResourceProperties(jsii.String("AWS::SES::ConfigurationSet"), map[string]any{
		"ReputationOptions": map[string]any{
			"ReputationMetricsEnabled": true,
		},
		"SuppressionOptions": map[string]any{
			"SuppressedReasons": []any{"BOUNCE", "COMPLAINT"},
		},
	})

	template.ResourceCountIs(jsii.String("AWS::SES::ConfigurationSetEventDestination"), jsii.Number(1))
	template.HasResourceProperties(jsii.String("AWS::SES::ConfigurationSetEventDestination"), map[string]any{
		"ConfigurationSetName": assertions.Match_AnyValue(),
		"EventDestination": map[string]any{
			"Enabled":            true,
			"MatchingEventTypes": []any{"bounce", "complaint", "reject"},
			"SnsDestination": map[string]any{
				"TopicARN": assertions.Match_AnyValue(),
			},
		},
	})

	template.HasResourceProperties(jsii.String("AWS::SNS::TopicPolicy"), map[string]any{
		"PolicyDocument": map[string]any{
			"Statement": assertions.Match_ArrayWith(&[]any{
				assertions.Match_ObjectLike(&map[string]any{
					"Sid":    "AWSSESSNSPublishingPermissions",
					"Effect": "Allow",
					"Action": "sns:Publish",
					"Principal": map[string]any{
						"Service": "ses.amazonaws.com",
					},
					"Condition": map[string]any{
						"StringEquals": map[string]any{
							"aws:SourceAccount": assertions.Match_AnyValue(),
						},
						"ArnLike": map[string]any{
							"aws:SourceArn": assertions.Match_AnyValue(),
						},
					},
				}),
			}),
		},
	})

	template.HasResourceProperties(jsii.String("AWS::Lambda::Function"), map[string]any{
		"Environment": map[string]any{
			"Variables": map[string]any{
				"SES_CONFIGURATION_SET": assertions.Match_AnyValue(),
			},
		},
	})

	template.HasOutput(jsii.String("MailConfigurationSetName"), map[string]any{
		"Value": assertions.Match_AnyValue(),
	})
}

func TestRunReturnsErrorOnInvalidConfig(t *testing.T) {
	t.Setenv("UPLOAD_CORS_ORIGINS", "")

	if err := run(); !errors.Is(err, ErrInvalidConfig) {
		t.Fatalf("run() err = %v, want %v", err, ErrInvalidConfig)
	}
}

func TestSpaRewriteCodeWithoutCanonicalHost(t *testing.T) {
	t.Parallel()
	code := spaRewriteCode("")
	if !strings.Contains(code, "request.uri = '/index.html';") {
		t.Errorf("expected SPA rewrite to /index.html, got:\n%s", code)
	}
	if strings.Contains(code, "statusCode: 301") || strings.Contains(code, "var canonical") {
		t.Errorf("expected no canonical redirect when host is empty, got:\n%s", code)
	}
}

func TestNewInfraStackPanicsOnInvalidProps(t *testing.T) {
	tests := []struct {
		name  string
		props *InfraStackProps
	}{
		{"nil props", nil},
		{"invalid config", &InfraStackProps{Config: StackConfig{}}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			defer func() {
				if rec := recover(); rec == nil {
					t.Fatalf("expected NewInfraStack to panic for %s", tt.name)
				}
			}()
			app := awscdk.NewApp(nil)
			NewInfraStack(app, "BadStack", tt.props)
		})
	}
}

func TestCDKNag(t *testing.T) {
	cfg := defaultTestConfig(t)
	cfg.AlertEmail = "alerts@example.com"
	cfg.SESFromEmail = "noreply@example.com"
	cfg.MailRelayDomain = "reply.example.com"

	app := awscdk.NewApp(nil)
	stack := NewInfraStack(app, "TestStack", &InfraStackProps{
		Config: cfg,
	})
	awscdk.Validations_Of(app).AddPlugins(cdknag.NewAwsSolutionsChecks(app, &cdknag.NagPackProps{
		Verbose: jsii.Bool(true),
	}))

	awscdk.Validations_Of(stack).Acknowledge(
		// Intentionally skipped for this public, low-traffic classifieds stack.
		&awscdk.Acknowledgment{
			Id:     jsii.String("AwsSolutions-S1"),
			Reason: jsii.String("S3 server access logging omitted for a small site; buckets are private behind CloudFront OAC or presigned URLs."),
		},
		&awscdk.Acknowledgment{
			Id:     jsii.String("AwsSolutions-IAM4"),
			Reason: jsii.String("Lambdas use standard AWSLambdaBasicExecutionRole for CloudWatch Logs."),
		},
		&awscdk.Acknowledgment{
			Id:     jsii.String("AwsSolutions-IAM5"),
			Reason: jsii.String("Wildcards come from CDK Grant* helpers on scoped prefixes (tmp/*, media/*, inbound/*) and CDK BucketDeployment."),
		},
		&awscdk.Acknowledgment{
			Id:     jsii.String("AwsSolutions-L1"),
			Reason: jsii.String("Custom::CDKBucketDeployment Lambda runtime is managed internally by aws-cdk-lib."),
		},
		&awscdk.Acknowledgment{
			Id:     jsii.String("AwsSolutions-APIG4"),
			Reason: jsii.String("Public classifieds API without user accounts; writes are protected by bot-check, manage tokens, and API throttling."),
		},
		&awscdk.Acknowledgment{
			Id:     jsii.String("AwsSolutions-CFR1"),
			Reason: jsii.String("Site is intentionally accessible worldwide."),
		},
		&awscdk.Acknowledgment{
			Id:     jsii.String("AwsSolutions-CFR2"),
			Reason: jsii.String("AWS WAF omitted to avoid fixed monthly cost; API Gateway per-route throttling is configured."),
		},
		&awscdk.Acknowledgment{
			Id:     jsii.String("AwsSolutions-CFR3"),
			Reason: jsii.String("CloudFront standard access logging omitted for a small site."),
		},

		// Deferred hardening items — remove each entry as it is implemented.
		&awscdk.Acknowledgment{
			Id:     jsii.String("AwsSolutions-DDB3"),
			Reason: jsii.String("Deferred: enable DynamoDB Point-in-Time Recovery on JobsTable."),
		},
		&awscdk.Acknowledgment{
			Id:     jsii.String("AwsSolutions-APIG1"),
			Reason: jsii.String("Deferred: add CloudWatch access logs to JobsApi DefaultStage."),
		},
		&awscdk.Acknowledgment{
			Id:     jsii.String("AwsSolutions-CFR4"),
			Reason: jsii.String("Deferred: enforce TLS_V1_2_2021 on SiteDistribution when custom domain is set."),
		},
	)

	app.Synth(nil)

	reportPath := filepath.Join(*app.Outdir(), "validation-report.json")
	data, err := os.ReadFile(reportPath)
	if errors.Is(err, os.ErrNotExist) {
		return
	}
	if err != nil {
		t.Fatalf("read cdk-nag validation report: %v", err)
	}

	var report struct {
		PluginReports []struct {
			PluginName string `json:"pluginName"`
			Conclusion string `json:"conclusion"`
			Violations []struct {
				RuleName            string `json:"ruleName"`
				Severity            string `json:"severity"`
				ViolatingConstructs []struct {
					ConstructPath string `json:"constructPath"`
				} `json:"violatingConstructs"`
			} `json:"violations"`
		} `json:"pluginReports"`
	}
	if err := json.Unmarshal(data, &report); err != nil {
		t.Fatalf("parse cdk-nag validation report: %v", err)
	}

	var failures []string
	for _, pr := range report.PluginReports {
		for _, v := range pr.Violations {
			for _, c := range v.ViolatingConstructs {
				failures = append(failures, pr.PluginName+": ["+v.Severity+"] "+v.RuleName+" at "+c.ConstructPath)
			}
		}
	}
	if len(failures) > 0 {
		t.Fatalf("unacknowledged cdk-nag violations:\n%s", strings.Join(failures, "\n"))
	}
}
