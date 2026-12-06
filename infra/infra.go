package main

import (
	"os"

	"github.com/aws/aws-cdk-go/awscdk/v2"
	"github.com/aws/constructs-go/constructs/v10"
	"github.com/aws/jsii-runtime-go"
)

// InfraStackProps configures [NewInfraStack].
type InfraStackProps struct {
	awscdk.StackProps

	// Optional: path to the built frontend dist directory. Defaults to
	// "../frontend/dist".
	FrontendDistPath string
}

// NewInfraStack defines the Pyeonhee AWS CDK stack (DynamoDB, S3, Go Lambda,
// HTTP API Gateway, CloudFront, SNS alerts, CloudWatch alarms, and AWS Budget).
//
// All resources attach directly to the returned stack scope so CloudFormation
// logical IDs remain stable across file refactors. Runtime configuration is
// read from environment variables (UPLOAD_CORS_ORIGINS is required;
// SITE_DOMAIN and SITE_CERTIFICATE_ARN must be set or omitted together).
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
	site := newSiteResources(stack, storage, api.httpApi, frontendDistPath)
	api.fn.AddEnvironment(jsii.String("MEDIA_BASE_URL"), jsii.String(site.siteURL), nil)
	alertsTopic := newObservabilityResources(stack, api.fn, api.httpApi)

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
		Value: jsii.String(site.siteURL),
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
