package main

import (
	"github.com/aws/aws-cdk-go/awscdk/v2"
	"github.com/aws/aws-cdk-go/awscdk/v2/awscloudwatch"
	"github.com/aws/aws-cdk-go/awscdk/v2/awscloudwatchactions"
	"github.com/aws/aws-cdk-go/awscdk/v2/awslambda"
	"github.com/aws/aws-cdk-go/awscdk/v2/awslogs"
	"github.com/aws/aws-cdk-go/awscdk/v2/awss3"
	"github.com/aws/aws-cdk-go/awscdk/v2/awsses"
	"github.com/aws/aws-cdk-go/awscdk/v2/awssesactions"
	"github.com/aws/aws-cdk-go/awscdk/v2/awssns"
	"github.com/aws/aws-cdk-go/awscdklambdagoalpha/v2"
	"github.com/aws/jsii-runtime-go"
)

const (
	inboundMailPrefix    = "inbound/"
	mailRelayRuleSetName = "pyeonhee-mail-relay"
)

type mailRelayConfig struct {
	sesFromEmail     string
	sesConfigSetName *string
	relayDomain      string
	mailOverrideTo   string
}

func newMailRelayResources(
	stack awscdk.Stack,
	storage storageResources,
	alertsTopic awssns.Topic,
	cfg mailRelayConfig,
) awsses.ReceiptRuleSet {
	if cfg.relayDomain == "" {
		return nil
	}

	inboundBucket := awss3.NewBucket(stack, jsii.String("InboundMailBucket"), &awss3.BucketProps{
		BlockPublicAccess: awss3.BlockPublicAccess_BLOCK_ALL(),
		Encryption:        awss3.BucketEncryption_S3_MANAGED,
		EnforceSSL:        jsii.Bool(true),
		RemovalPolicy:     awscdk.RemovalPolicy_DESTROY,
		AutoDeleteObjects: jsii.Bool(true),
		LifecycleRules: &[]*awss3.LifecycleRule{
			{
				Id:         jsii.String("ExpireInboundMail"),
				Prefix:     jsii.String(inboundMailPrefix),
				Expiration: awscdk.Duration_Days(jsii.Number(1)),
			},
		},
	})

	logGroup := awslogs.NewLogGroup(stack, jsii.String("MailRelayFunctionLogGroup"), &awslogs.LogGroupProps{
		Retention:     awslogs.RetentionDays_ONE_MONTH,
		RemovalPolicy: awscdk.RemovalPolicy_DESTROY,
	})

	relayFn := awscdklambdagoalpha.NewGoFunction(stack, jsii.String("MailRelayFunction"), &awscdklambdagoalpha.GoFunctionProps{
		Entry:        jsii.String("../backend/cmd/mailrelay"),
		Runtime:      awslambda.Runtime_PROVIDED_AL2023(),
		Architecture: awslambda.Architecture_ARM_64(),
		Timeout:      awscdk.Duration_Seconds(jsii.Number(15)),
		LogGroup:     logGroup,
		Environment: &map[string]*string{
			"TABLE_NAME":            storage.table.TableName(),
			"INBOUND_MAIL_BUCKET":   inboundBucket.BucketName(),
			"INBOUND_MAIL_PREFIX":   jsii.String(inboundMailPrefix),
			"SES_FROM_EMAIL":        jsii.String(cfg.sesFromEmail),
			"SES_CONFIGURATION_SET": cfg.sesConfigSetName,
			"MAIL_RELAY_DOMAIN":     jsii.String(cfg.relayDomain),
			"MAIL_OVERRIDE_TO":      jsii.String(cfg.mailOverrideTo),
		},
	})

	storage.table.GrantReadWriteData(relayFn)
	inboundBucket.GrantRead(relayFn, jsii.String(inboundMailPrefix+"*"))
	inboundBucket.GrantDelete(relayFn, jsii.String(inboundMailPrefix+"*"))
	grantSESPolicy(stack, relayFn, cfg.sesFromEmail, cfg.sesConfigSetName)

	alarm := awscloudwatch.NewAlarm(stack, jsii.String("MailRelayFunctionErrorsAlarm"), &awscloudwatch.AlarmProps{
		AlarmDescription:   jsii.String("MailRelayFunction recorded Lambda invocation errors"),
		Metric:             relayFn.MetricErrors(&awscloudwatch.MetricOptions{Period: awscdk.Duration_Minutes(jsii.Number(5)), Statistic: awscloudwatch.Stats_SUM()}),
		Threshold:          jsii.Number(1),
		EvaluationPeriods:  jsii.Number(1),
		ComparisonOperator: awscloudwatch.ComparisonOperator_GREATER_THAN_OR_EQUAL_TO_THRESHOLD,
		TreatMissingData:   awscloudwatch.TreatMissingData_NOT_BREACHING,
	})
	alarm.AddAlarmAction(awscloudwatchactions.NewSnsAction(alertsTopic))

	ruleSet := awsses.NewReceiptRuleSet(stack, jsii.String("MailRelayRuleSet"), &awsses.ReceiptRuleSetProps{
		ReceiptRuleSetName: jsii.String(mailRelayRuleSetName),
		Rules: &[]*awsses.ReceiptRuleOptions{
			{
				ReceiptRuleName: jsii.String("pyeonhee-reply-relay"),
				Enabled:         jsii.Bool(true),
				ScanEnabled:     jsii.Bool(true),
				Recipients:      jsii.Strings(cfg.relayDomain),
				Actions: &[]awsses.IReceiptRuleAction{
					awssesactions.NewS3(&awssesactions.S3Props{
						Bucket:          inboundBucket,
						ObjectKeyPrefix: jsii.String(inboundMailPrefix),
					}),
					awssesactions.NewLambda(&awssesactions.LambdaProps{
						Function:       relayFn,
						InvocationType: awssesactions.LambdaInvocationType_EVENT,
					}),
				},
			},
		},
	})

	return ruleSet
}
