package main

import (
	"github.com/aws/aws-cdk-go/awscdk/v2"
	"github.com/aws/aws-cdk-go/awscdk/v2/awsapigatewayv2"
	"github.com/aws/aws-cdk-go/awscdk/v2/awsbudgets"
	"github.com/aws/aws-cdk-go/awscdk/v2/awscloudwatch"
	"github.com/aws/aws-cdk-go/awscdk/v2/awscloudwatchactions"
	"github.com/aws/aws-cdk-go/awscdk/v2/awsiam"
	"github.com/aws/aws-cdk-go/awscdk/v2/awslambda"
	"github.com/aws/aws-cdk-go/awscdk/v2/awsses"
	"github.com/aws/aws-cdk-go/awscdk/v2/awssns"
	"github.com/aws/aws-cdk-go/awscdk/v2/awssnssubscriptions"
	"github.com/aws/jsii-runtime-go"
)

type observabilityConfig struct {
	alertEmail       string
	monthlyBudgetUSD float64
}

func newObservabilityResources(stack awscdk.Stack, fn awslambda.IFunction, httpApi awsapigatewayv2.HttpApi, cfg observabilityConfig) awssns.Topic {
	alertsTopic := awssns.NewTopic(stack, jsii.String("AlertsTopic"), &awssns.TopicProps{
		DisplayName: jsii.String("Pyeonhee Alerts"),
		EnforceSSL:  jsii.Bool(true),
	})
	if cfg.alertEmail != "" {
		alertsTopic.AddSubscription(awssnssubscriptions.NewEmailSubscription(jsii.String(cfg.alertEmail), nil))
	}

	alarmAction := awscloudwatchactions.NewSnsAction(alertsTopic)

	alarms := []awscloudwatch.Alarm{
		awscloudwatch.NewAlarm(stack, jsii.String("JobsFunctionErrorsAlarm"), &awscloudwatch.AlarmProps{
			AlarmDescription:   jsii.String("JobsFunction recorded Lambda invocation errors"),
			Metric:             fn.MetricErrors(&awscloudwatch.MetricOptions{Period: awscdk.Duration_Minutes(jsii.Number(5)), Statistic: awscloudwatch.Stats_SUM()}),
			Threshold:          jsii.Number(1),
			EvaluationPeriods:  jsii.Number(1),
			ComparisonOperator: awscloudwatch.ComparisonOperator_GREATER_THAN_OR_EQUAL_TO_THRESHOLD,
			TreatMissingData:   awscloudwatch.TreatMissingData_NOT_BREACHING,
		}),
		awscloudwatch.NewAlarm(stack, jsii.String("JobsApi5xxAlarm"), &awscloudwatch.AlarmProps{
			AlarmDescription:   jsii.String("JobsApi returned HTTP 5xx server errors"),
			Metric:             httpApi.MetricServerError(&awscloudwatch.MetricOptions{Period: awscdk.Duration_Minutes(jsii.Number(5)), Statistic: awscloudwatch.Stats_SUM()}),
			Threshold:          jsii.Number(1),
			EvaluationPeriods:  jsii.Number(1),
			ComparisonOperator: awscloudwatch.ComparisonOperator_GREATER_THAN_OR_EQUAL_TO_THRESHOLD,
			TreatMissingData:   awscloudwatch.TreatMissingData_NOT_BREACHING,
		}),
		awscloudwatch.NewAlarm(stack, jsii.String("SesBounceRateAlarm"), &awscloudwatch.AlarmProps{
			AlarmDescription: jsii.String("AWS SES bounce rate reached 5% warning threshold"),
			Metric: awscloudwatch.NewMetric(&awscloudwatch.MetricProps{
				Namespace:  jsii.String("AWS/SES"),
				MetricName: jsii.String("Reputation.BounceRate"),
				Statistic:  awscloudwatch.Stats_AVERAGE(),
				Period:     awscdk.Duration_Minutes(jsii.Number(5)),
			}),
			Threshold:          jsii.Number(0.05),
			EvaluationPeriods:  jsii.Number(1),
			ComparisonOperator: awscloudwatch.ComparisonOperator_GREATER_THAN_OR_EQUAL_TO_THRESHOLD,
			TreatMissingData:   awscloudwatch.TreatMissingData_NOT_BREACHING,
		}),
		awscloudwatch.NewAlarm(stack, jsii.String("SesComplaintRateAlarm"), &awscloudwatch.AlarmProps{
			AlarmDescription: jsii.String("AWS SES complaint rate reached 0.1% warning threshold"),
			Metric: awscloudwatch.NewMetric(&awscloudwatch.MetricProps{
				Namespace:  jsii.String("AWS/SES"),
				MetricName: jsii.String("Reputation.ComplaintRate"),
				Statistic:  awscloudwatch.Stats_AVERAGE(),
				Period:     awscdk.Duration_Minutes(jsii.Number(5)),
			}),
			Threshold:          jsii.Number(0.001),
			EvaluationPeriods:  jsii.Number(1),
			ComparisonOperator: awscloudwatch.ComparisonOperator_GREATER_THAN_OR_EQUAL_TO_THRESHOLD,
			TreatMissingData:   awscloudwatch.TreatMissingData_NOT_BREACHING,
		}),
	}
	for _, alarm := range alarms {
		alarm.AddAlarmAction(alarmAction)
	}

	budgetPolicy := alertsTopic.AddToResourcePolicy(awsiam.NewPolicyStatement(&awsiam.PolicyStatementProps{
		Sid:        jsii.String("AWSBudgetsSNSPublishingPermissions"),
		Effect:     awsiam.Effect_ALLOW,
		Principals: &[]awsiam.IPrincipal{awsiam.NewServicePrincipal(jsii.String("budgets.amazonaws.com"), nil)},
		Actions:    jsii.Strings("sns:Publish"),
		Resources:  &[]*string{alertsTopic.TopicArn()},
		Conditions: &map[string]any{
			"StringEquals": map[string]any{
				"aws:SourceAccount": stack.Account(),
			},
			"ArnLike": map[string]any{
				"aws:SourceArn": stack.FormatArn(&awscdk.ArnComponents{
					Service:  jsii.String("budgets"),
					Region:   jsii.String(""),
					Resource: jsii.String("*"),
				}),
			},
		},
	}))

	budgetSubscribers := []any{
		&awsbudgets.CfnBudget_SubscriberProperty{
			SubscriptionType: jsii.String("SNS"),
			Address:          alertsTopic.TopicArn(),
		},
	}

	budget := awsbudgets.NewCfnBudget(stack, jsii.String("MonthlyCostBudget"), &awsbudgets.CfnBudgetProps{
		Budget: &awsbudgets.CfnBudget_BudgetDataProperty{
			BudgetName: jsii.String("pyeonhee-monthly-cost"),
			BudgetType: jsii.String("COST"),
			TimeUnit:   jsii.String("MONTHLY"),
			BudgetLimit: &awsbudgets.CfnBudget_SpendProperty{
				Amount: jsii.Number(cfg.monthlyBudgetUSD),
				Unit:   jsii.String("USD"),
			},
		},
		NotificationsWithSubscribers: []any{
			&awsbudgets.CfnBudget_NotificationWithSubscribersProperty{
				Notification: &awsbudgets.CfnBudget_NotificationProperty{
					NotificationType:   jsii.String("ACTUAL"),
					ComparisonOperator: jsii.String("GREATER_THAN"),
					Threshold:          jsii.Number(80),
					ThresholdType:      jsii.String("PERCENTAGE"),
				},
				Subscribers: budgetSubscribers,
			},
			&awsbudgets.CfnBudget_NotificationWithSubscribersProperty{
				Notification: &awsbudgets.CfnBudget_NotificationProperty{
					NotificationType:   jsii.String("ACTUAL"),
					ComparisonOperator: jsii.String("GREATER_THAN"),
					Threshold:          jsii.Number(100),
					ThresholdType:      jsii.String("PERCENTAGE"),
				},
				Subscribers: budgetSubscribers,
			},
			&awsbudgets.CfnBudget_NotificationWithSubscribersProperty{
				Notification: &awsbudgets.CfnBudget_NotificationProperty{
					NotificationType:   jsii.String("FORECASTED"),
					ComparisonOperator: jsii.String("GREATER_THAN"),
					Threshold:          jsii.Number(100),
					ThresholdType:      jsii.String("PERCENTAGE"),
				},
				Subscribers: budgetSubscribers,
			},
		},
	})
	// AWS Budgets validates SNS publish permissions at creation time, so the topic policy must exist first.
	if budgetPolicy.PolicyDependable != nil {
		budget.Node().AddDependency(budgetPolicy.PolicyDependable)
	}

	return alertsTopic
}

func newMailConfigSet(stack awscdk.Stack, alertsTopic awssns.Topic) awsses.ConfigurationSet {
	configSet := awsses.NewConfigurationSet(stack, jsii.String("MailConfigurationSet"), &awsses.ConfigurationSetProps{
		ReputationMetrics:  jsii.Bool(true),
		SuppressionReasons: awsses.SuppressionReasons_BOUNCES_AND_COMPLAINTS,
	})

	configSetArn := stack.FormatArn(&awscdk.ArnComponents{
		Service:      jsii.String("ses"),
		Resource:     jsii.String("configuration-set"),
		ResourceName: configSet.ConfigurationSetName(),
		ArnFormat:    awscdk.ArnFormat_SLASH_RESOURCE_NAME,
	})

	sesPolicy := alertsTopic.AddToResourcePolicy(awsiam.NewPolicyStatement(&awsiam.PolicyStatementProps{
		Sid:        jsii.String("AWSSESSNSPublishingPermissions"),
		Effect:     awsiam.Effect_ALLOW,
		Principals: &[]awsiam.IPrincipal{awsiam.NewServicePrincipal(jsii.String("ses.amazonaws.com"), nil)},
		Actions:    jsii.Strings("sns:Publish"),
		Resources:  &[]*string{alertsTopic.TopicArn()},
		Conditions: &map[string]any{
			"StringEquals": map[string]any{
				"aws:SourceAccount": stack.Account(),
			},
			"ArnLike": map[string]any{
				"aws:SourceArn": configSetArn,
			},
		},
	}))

	eventDest := configSet.AddEventDestination(jsii.String("AlertsSnsDestination"), &awsses.ConfigurationSetEventDestinationOptions{
		Destination: awsses.EventDestination_SnsTopic(alertsTopic),
		Events: &[]awsses.EmailSendingEvent{
			awsses.EmailSendingEvent_BOUNCE,
			awsses.EmailSendingEvent_COMPLAINT,
			awsses.EmailSendingEvent_REJECT,
		},
	})
	// SES validates SNS publish permissions when creating the event destination, so the topic policy must exist first.
	if sesPolicy.PolicyDependable != nil {
		eventDest.Node().AddDependency(sesPolicy.PolicyDependable)
	}

	return configSet
}
