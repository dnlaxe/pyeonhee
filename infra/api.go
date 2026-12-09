package main

import (
	"cmp"
	"os"
	"strings"

	"github.com/aws/aws-cdk-go/awscdk/v2"
	"github.com/aws/aws-cdk-go/awscdk/v2/awsapigatewayv2"
	"github.com/aws/aws-cdk-go/awscdk/v2/awsapigatewayv2integrations"
	"github.com/aws/aws-cdk-go/awscdk/v2/awsiam"
	"github.com/aws/aws-cdk-go/awscdk/v2/awslambda"
	"github.com/aws/aws-cdk-go/awscdk/v2/awslogs"
	"github.com/aws/aws-cdk-go/awscdklambdagoalpha/v2"
	"github.com/aws/jsii-runtime-go"
)

type apiResources struct {
	fn      awscdklambdagoalpha.GoFunction
	httpApi awsapigatewayv2.HttpApi
}

func newAPIResources(stack awscdk.Stack, storage storageResources) apiResources {
	fnLogGroup := awslogs.NewLogGroup(stack, jsii.String("JobsFunctionLogGroup"), &awslogs.LogGroupProps{
		Retention:     awslogs.RetentionDays_ONE_MONTH,
		RemovalPolicy: awscdk.RemovalPolicy_DESTROY,
	})

	fn := awscdklambdagoalpha.NewGoFunction(stack, jsii.String("JobsFunction"), &awscdklambdagoalpha.GoFunctionProps{
		Entry:        jsii.String("../backend/cmd/lambda"),
		Runtime:      awslambda.Runtime_PROVIDED_AL2023(),
		Architecture: awslambda.Architecture_ARM_64(),
		Timeout:      awscdk.Duration_Seconds(jsii.Number(15)),
		LogGroup:     fnLogGroup,
		Environment: &map[string]*string{
			"TABLE_NAME":              storage.table.TableName(),
			"MOCK_BOT_CHECK_PASSWORD": jsii.String(os.Getenv("MOCK_BOT_CHECK_PASSWORD")),
			"BOT_CHECK_PROVIDER":      jsii.String(cmp.Or(os.Getenv("BOT_CHECK_PROVIDER"), "mock")),
			"PAYMENT_PROVIDER":        jsii.String(cmp.Or(os.Getenv("PAYMENT_PROVIDER"), "mock")),
			"SES_FROM_EMAIL":          jsii.String(os.Getenv("SES_FROM_EMAIL")),
			"MAIL_OVERRIDE_TO":        jsii.String(strings.TrimSpace(os.Getenv("MAIL_OVERRIDE_TO"))),
			"MAIL_RELAY_DOMAIN":       jsii.String(strings.ToLower(strings.TrimSpace(os.Getenv("MAIL_RELAY_DOMAIN")))),
			"PINS_ENABLED":            jsii.String(cmp.Or(os.Getenv("PINS_ENABLED"), "false")),
			"POSTING_ENABLED":         jsii.String(cmp.Or(os.Getenv("POSTING_ENABLED"), "true")),
		},
	})

	storage.table.GrantReadWriteData(fn)
	storage.uploadsBucket.GrantPut(fn, jsii.String("tmp/*"))
	storage.uploadsBucket.GrantRead(fn, jsii.String("tmp/*"))
	storage.uploadsBucket.GrantPut(fn, jsii.String("media/*"))
	storage.uploadsBucket.GrantRead(fn, jsii.String("media/*"))
	fn.AddEnvironment(jsii.String("UPLOADS_BUCKET"), storage.uploadsBucket.BucketName(), nil)

	grantSESPolicy(stack, fn, strings.TrimSpace(os.Getenv("SES_FROM_EMAIL")))

	httpApi := awsapigatewayv2.NewHttpApi(stack, jsii.String("JobsApi"), &awsapigatewayv2.HttpApiProps{
		ApiName: jsii.String("pyeonhee-jobs"),
	})

	integration := awsapigatewayv2integrations.NewHttpLambdaIntegration(
		jsii.String("JobsIntegration"),
		fn,
		nil,
	)

	readPaths := []string{
		"/api/listings",
		"/api/jobs/{id}",
		"/api/services/{id}",
		"/api/market/{id}",
	}
	for _, path := range readPaths {
		httpApi.AddRoutes(&awsapigatewayv2.AddRoutesOptions{
			Path:        jsii.String(path),
			Methods:     &[]awsapigatewayv2.HttpMethod{awsapigatewayv2.HttpMethod_GET},
			Integration: integration,
		})
	}

	writePaths := []string{
		"/api/jobs",
		"/api/market",
		"/api/services",
		"/api/listings/publish",
		"/api/listings/manage",
		"/api/listings/takedown",
		"/api/payments/checkout",
		"/api/payments/confirm",
		"/api/contact",
		"/api/report",
	}
	var writeRoutes []awsapigatewayv2.HttpRoute
	for _, path := range writePaths {
		routes := httpApi.AddRoutes(&awsapigatewayv2.AddRoutesOptions{
			Path:        jsii.String(path),
			Methods:     &[]awsapigatewayv2.HttpMethod{awsapigatewayv2.HttpMethod_POST},
			Integration: integration,
		})
		if routes != nil {
			writeRoutes = append(writeRoutes, *routes...)
		}
	}

	configureAPIThrottling(httpApi, writePaths, writeRoutes)

	return apiResources{fn: fn, httpApi: httpApi}
}

func grantSESPolicy(stack awscdk.Stack, fn awslambda.IFunction, sesFrom string) {
	if sesFrom == "" {
		return
	}
	sesResources := []*string{
		stack.FormatArn(&awscdk.ArnComponents{
			Service:      jsii.String("ses"),
			Resource:     jsii.String("identity"),
			ResourceName: jsii.String(sesFrom),
			ArnFormat:    awscdk.ArnFormat_SLASH_RESOURCE_NAME,
		}),
	}
	if _, domain, ok := strings.Cut(sesFrom, "@"); ok && domain != "" {
		sesResources = append(sesResources, stack.FormatArn(&awscdk.ArnComponents{
			Service:      jsii.String("ses"),
			Resource:     jsii.String("identity"),
			ResourceName: jsii.String(domain),
			ArnFormat:    awscdk.ArnFormat_SLASH_RESOURCE_NAME,
		}))
	}
	fn.AddToRolePolicy(awsiam.NewPolicyStatement(&awsiam.PolicyStatementProps{
		Effect:    awsiam.Effect_ALLOW,
		Actions:   jsii.Strings("ses:SendEmail", "ses:SendRawEmail"),
		Resources: &sesResources,
		Conditions: &map[string]any{
			"StringEquals": map[string]any{
				"ses:FromAddress": sesFrom,
			},
		},
	}))
}

func configureAPIThrottling(httpApi awsapigatewayv2.HttpApi, writePaths []string, writeRoutes []awsapigatewayv2.HttpRoute) {
	cfnStage, ok := httpApi.DefaultStage().Node().DefaultChild().(awsapigatewayv2.CfnStage)
	if !ok {
		return
	}
	cfnStage.SetDefaultRouteSettings(&awsapigatewayv2.CfnStage_RouteSettingsProperty{
		ThrottlingRateLimit:  jsii.Number(20),
		ThrottlingBurstLimit: jsii.Number(40),
	})
	writeThrottle := map[string]any{
		"ThrottlingRateLimit":  5,
		"ThrottlingBurstLimit": 10,
	}
	routeSettings := make(map[string]any, len(writePaths))
	for _, path := range writePaths {
		routeSettings["POST "+path] = writeThrottle
	}
	cfnStage.SetRouteSettings(routeSettings)
	for _, route := range writeRoutes {
		if cfnRoute, ok := route.Node().DefaultChild().(awsapigatewayv2.CfnRoute); ok {
			cfnStage.AddDependency(cfnRoute)
		}
	}
}
