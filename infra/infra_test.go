package main

import (
	"os"
	"path/filepath"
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
