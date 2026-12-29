package main

import (
	"fmt"
	"os"

	"github.com/aws/aws-cdk-go/awscdk/v2"
	"github.com/aws/constructs-go/constructs/v10"
	"github.com/aws/jsii-runtime-go"
)

// InfraStackProps configures InfraStack synthesis.
// Config must pass Validate before calling NewInfraStack (main validates via LoadConfigFromEnv).
type InfraStackProps struct {
	awscdk.StackProps
	Config StackConfig
}

// NewInfraStack defines all AWS resources for the Pyeonhee stack using props.Config.
func NewInfraStack(scope constructs.Construct, id string, props *InfraStackProps) awscdk.Stack {
	if props == nil {
		panic("InfraStackProps is required")
	}
	if err := props.Config.Validate(); err != nil {
		panic(err)
	}

	cfg := props.Config
	sprops := props.StackProps
	stack := awscdk.NewStack(scope, &id, &sprops)

	storage := newStorageResources(stack, cfg.UploadCORSOrigins)
	api := newAPIResources(stack, storage, apiConfig{
		botCheckProvider:     cfg.BotCheckProvider,
		mockBotCheckPassword: cfg.MockBotCheckPassword,
		spamCheckProvider:    cfg.SpamCheckProvider,
		spamCheckModelID:     cfg.SpamCheckModelID,
		spamCheckTimeoutMS:   cfg.SpamCheckTimeoutMS,
		paymentProvider:      cfg.PaymentProvider,
		sesFromEmail:         cfg.SESFromEmail,
		mailOverrideTo:       cfg.MailOverrideTo,
		mailRelayDomain:      cfg.MailRelayDomain,
		pinsEnabled:          cfg.PinsEnabled,
		postingEnabled:       cfg.PostingEnabled,
	})
	siteURL := newSiteResources(stack, storage, api.httpApi, siteConfig{
		frontendDistPath: cfg.FrontendDistPath,
		domain:           cfg.SiteDomain,
		certificateARN:   cfg.SiteCertificateARN,
	})
	api.fn.AddEnvironment(jsii.String("SITE_URL"), jsii.String(siteURL), nil)
	alertsTopic := newObservabilityResources(stack, api.fn, api.httpApi, observabilityConfig{
		alertEmail:       cfg.AlertEmail,
		monthlyBudgetUSD: cfg.MonthlyBudgetUSD,
	})
	api.fn.AddEnvironment(jsii.String("ALERTS_TOPIC_ARN"), alertsTopic.TopicArn(), nil)
	alertsTopic.GrantPublish(api.fn)

	mailConfigSet := newMailConfigSet(stack, alertsTopic)
	api.fn.AddEnvironment(jsii.String("SES_CONFIGURATION_SET"), mailConfigSet.ConfigurationSetName(), nil)
	grantSESPolicy(stack, api.fn, cfg.SESFromEmail, mailConfigSet.ConfigurationSetName())
	grantBedrockPolicy(stack, api.fn, cfg.SpamCheckProvider, cfg.SpamCheckModelID)

	if ruleSet := newMailRelayResources(
		stack,
		storage,
		alertsTopic,
		mailRelayConfig{
			sesFromEmail:     cfg.SESFromEmail,
			sesConfigSetName: mailConfigSet.ConfigurationSetName(),
			relayDomain:      cfg.MailRelayDomain,
			mailOverrideTo:   cfg.MailOverrideTo,
		},
	); ruleSet != nil {
		awscdk.NewCfnOutput(stack, jsii.String("MailRelayRuleSetName"), &awscdk.CfnOutputProps{
			Value: ruleSet.ReceiptRuleSetName(),
		})
	}

	awscdk.NewCfnOutput(stack, jsii.String("SiteBucketName"), &awscdk.CfnOutputProps{
		Value: storage.siteBucket.BucketName(),
	})
	awscdk.NewCfnOutput(stack, jsii.String("TableName"), &awscdk.CfnOutputProps{
		Value: storage.table.TableName(),
	})
	awscdk.NewCfnOutput(stack, jsii.String("ApiUrl"), &awscdk.CfnOutputProps{
		Value: api.httpApi.ApiEndpoint(),
	})
	awscdk.NewCfnOutput(stack, jsii.String("SiteUrl"), &awscdk.CfnOutputProps{
		Value: jsii.String(siteURL),
	})
	awscdk.NewCfnOutput(stack, jsii.String("UploadsBucketName"), &awscdk.CfnOutputProps{
		Value: storage.uploadsBucket.BucketName(),
	})
	awscdk.NewCfnOutput(stack, jsii.String("AlertsTopicArn"), &awscdk.CfnOutputProps{
		Value: alertsTopic.TopicArn(),
	})
	awscdk.NewCfnOutput(stack, jsii.String("MailConfigurationSetName"), &awscdk.CfnOutputProps{
		Value: mailConfigSet.ConfigurationSetName(),
	})

	return stack
}

func main() {
	if err := run(); err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}
}

func run() error {
	cfg, err := LoadConfigFromEnv()
	if err != nil {
		return err
	}

	defer jsii.Close()

	app := awscdk.NewApp(nil)

	NewInfraStack(app, "InfraStack", &InfraStackProps{
		StackProps: awscdk.StackProps{
			Env: env(),
		},
		Config: cfg,
	})

	app.Synth(nil)
	return nil
}

func env() *awscdk.Environment {
	account := os.Getenv("CDK_DEFAULT_ACCOUNT")
	region := os.Getenv("CDK_DEFAULT_REGION")

	if account == "" || region == "" {
		return nil
	}
	return &awscdk.Environment{
		Account: jsii.String(account),
		Region:  jsii.String(region),
	}
}
