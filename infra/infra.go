package main

import (
	"os"

	"github.com/aws/aws-cdk-go/awscdk/v2"
	"github.com/aws/constructs-go/constructs/v10"
	"github.com/aws/jsii-runtime-go"
)

type InfraStackProps struct {
	awscdk.StackProps
	FrontendDistPath string
}

func NewInfraStack(scope constructs.Construct, id string, props *InfraStackProps) awscdk.Stack {
	var sprops awscdk.StackProps
	frontendDistPath := "../frontend/dist"
	if props != nil {
		sprops = props.StackProps
		if props.FrontendDistPath != "" {
			frontendDistPath = props.FrontendDistPath
		}
	}
	stack := awscdk.NewStack(scope, &id, &sprops)

	storage := newStorageResources(stack, parseOrigins(os.Getenv("UPLOAD_CORS_ORIGINS")))
	api := newAPIResources(stack, storage)
	siteURL := newSiteResources(stack, storage, api.httpApi, frontendDistPath)
	api.fn.AddEnvironment(jsii.String("MEDIA_BASE_URL"), jsii.String(siteURL), nil)
	alertsTopic := newObservabilityResources(stack, api.fn, api.httpApi)
	api.fn.AddEnvironment(jsii.String("ALERTS_TOPIC_ARN"), alertsTopic.TopicArn(), nil)
	alertsTopic.GrantPublish(api.fn)

	if ruleSet := newMailRelayResources(
		stack,
		storage,
		alertsTopic,
		os.Getenv("SES_FROM_EMAIL"),
		os.Getenv("MAIL_RELAY_DOMAIN"),
		os.Getenv("MAIL_OVERRIDE_TO"),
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

	return stack
}

func main() {
	defer jsii.Close()

	app := awscdk.NewApp(nil)

	NewInfraStack(app, "InfraStack", &InfraStackProps{
		StackProps: awscdk.StackProps{
			Env: env(),
		},
	})

	app.Synth(nil)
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
