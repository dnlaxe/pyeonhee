package main

import (
	"strconv"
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

type apiConfig struct {
	botCheckProvider     string
	mockBotCheckPassword string
	spamCheckProvider    string
	spamCheckModelID     string
	spamCheckTimeoutMS   int
	paymentProvider      string
	sesFromEmail         string
	mailOverrideTo       string
	mailRelayDomain      string
	pinsEnabled          bool
	postingEnabled       bool
}

type apiResources struct {
	fn      awscdklambdagoalpha.GoFunction
	httpApi awsapigatewayv2.HttpApi
}

func newAPIResources(stack awscdk.Stack, storage storageResources, cfg apiConfig) apiResources {
	fnLogGroup := awslogs.NewLogGroup(stack, jsii.String("ApiFunctionLogGroup"), &awslogs.LogGroupProps{
		Retention:     awslogs.RetentionDays_ONE_MONTH,
		RemovalPolicy: awscdk.RemovalPolicy_DESTROY,
	})

	fn := awscdklambdagoalpha.NewGoFunction(stack, jsii.String("ApiFunction"), &awscdklambdagoalpha.GoFunctionProps{
		Entry:        jsii.String("../backend/cmd/api"),
		Runtime:      awslambda.Runtime_PROVIDED_AL2023(),
		Architecture: awslambda.Architecture_ARM_64(),
		MemorySize:   jsii.Number(512),
		Timeout:      awscdk.Duration_Seconds(jsii.Number(15)),
		LogGroup:     fnLogGroup,
		Environment: &map[string]*string{
			"TABLE_NAME":              storage.table.TableName(),
			"MOCK_BOT_CHECK_PASSWORD": jsii.String(cfg.mockBotCheckPassword),
			"BOT_CHECK_PROVIDER":      jsii.String(cfg.botCheckProvider),
			"SPAM_CHECK_PROVIDER":     jsii.String(cfg.spamCheckProvider),
			"SPAM_CHECK_MODEL_ID":     jsii.String(cfg.spamCheckModelID),
			"SPAM_CHECK_TIMEOUT_MS":   jsii.String(strconv.Itoa(cfg.spamCheckTimeoutMS)),
			"PAYMENT_PROVIDER":        jsii.String(cfg.paymentProvider),
			"SES_FROM_EMAIL":          jsii.String(cfg.sesFromEmail),
			"MAIL_OVERRIDE_TO":        jsii.String(cfg.mailOverrideTo),
			"MAIL_RELAY_DOMAIN":       jsii.String(cfg.mailRelayDomain),
			"PINS_ENABLED":            jsii.String(strconv.FormatBool(cfg.pinsEnabled)),
			"POSTING_ENABLED":         jsii.String(strconv.FormatBool(cfg.postingEnabled)),
		},
	})

	storage.table.GrantReadWriteData(fn)
	storage.uploadsBucket.GrantPut(fn, jsii.String("tmp/*"))
	storage.uploadsBucket.GrantRead(fn, jsii.String("tmp/*"))
	storage.uploadsBucket.GrantPut(fn, jsii.String("media/*"))
	storage.uploadsBucket.GrantDelete(fn, jsii.String("media/*"))
	fn.AddEnvironment(jsii.String("UPLOADS_BUCKET"), storage.uploadsBucket.BucketName(), nil)

	httpApi := awsapigatewayv2.NewHttpApi(stack, jsii.String("HttpApi"), &awsapigatewayv2.HttpApiProps{
		ApiName: jsii.String("pyeonhee-api"),
	})

	integration := awsapigatewayv2integrations.NewHttpLambdaIntegration(
		jsii.String("ApiIntegration"),
		fn,
		nil,
	)

	readPaths := []string{
		"/sitemap.xml",
		"/api/listings",
		"/api/work/{id}",
		"/api/services/{id}",
		"/api/for-sale/{id}",
	}
	for _, path := range readPaths {
		httpApi.AddRoutes(&awsapigatewayv2.AddRoutesOptions{
			Path:        jsii.String(path),
			Methods:     &[]awsapigatewayv2.HttpMethod{awsapigatewayv2.HttpMethod_GET},
			Integration: integration,
		})
	}

	writePaths := []string{
		"/api/work",
		"/api/for-sale",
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
	configureAPIAccessLogging(stack, httpApi)

	return apiResources{fn: fn, httpApi: httpApi}
}

func grantSESPolicy(stack awscdk.Stack, fn awslambda.IFunction, sesFrom string, configSetName *string) {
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
	if configSetName != nil {
		sesResources = append(sesResources, stack.FormatArn(&awscdk.ArnComponents{
			Service:      jsii.String("ses"),
			Resource:     jsii.String("configuration-set"),
			ResourceName: configSetName,
			ArnFormat:    awscdk.ArnFormat_SLASH_RESOURCE_NAME,
		}))
	}
	fn.AddToRolePolicy(awsiam.NewPolicyStatement(&awsiam.PolicyStatementProps{
		Effect:    awsiam.Effect_ALLOW,
		Actions:   jsii.Strings("ses:SendEmail"),
		Resources: &sesResources,
		Conditions: &map[string]any{
			"StringEquals": map[string]any{
				"ses:FromAddress": sesFrom,
			},
		},
	}))
}

func grantBedrockPolicy(stack awscdk.Stack, fn awslambda.IFunction, provider, modelID string) {
	if provider != "bedrock" || modelID == "" {
		return
	}

	prefix, baseModel, hasPrefix := strings.Cut(modelID, ".")
	switch prefix {
	case "global":
		if !hasPrefix || baseModel == "" {
			return
		}
		profileARN := stack.FormatArn(&awscdk.ArnComponents{
			Service:      jsii.String("bedrock"),
			Resource:     jsii.String("inference-profile"),
			ResourceName: jsii.String(modelID),
			ArnFormat:    awscdk.ArnFormat_SLASH_RESOURCE_NAME,
		})
		regionalModelARN := stack.FormatArn(&awscdk.ArnComponents{
			Service:      jsii.String("bedrock"),
			Account:      jsii.String(""),
			Resource:     jsii.String("foundation-model"),
			ResourceName: jsii.String(baseModel),
			ArnFormat:    awscdk.ArnFormat_SLASH_RESOURCE_NAME,
		})
		globalModelARN := stack.FormatArn(&awscdk.ArnComponents{
			Service:      jsii.String("bedrock"),
			Region:       jsii.String(""),
			Account:      jsii.String(""),
			Resource:     jsii.String("foundation-model"),
			ResourceName: jsii.String(baseModel),
			ArnFormat:    awscdk.ArnFormat_SLASH_RESOURCE_NAME,
		})
		fn.AddToRolePolicy(awsiam.NewPolicyStatement(&awsiam.PolicyStatementProps{
			Effect:    awsiam.Effect_ALLOW,
			Actions:   jsii.Strings("bedrock:InvokeModel"),
			Resources: &[]*string{profileARN},
			Conditions: &map[string]any{
				"StringEquals": map[string]any{
					"aws:RequestedRegion": stack.Region(),
				},
			},
		}))
		fn.AddToRolePolicy(awsiam.NewPolicyStatement(&awsiam.PolicyStatementProps{
			Effect:    awsiam.Effect_ALLOW,
			Actions:   jsii.Strings("bedrock:InvokeModel"),
			Resources: &[]*string{regionalModelARN},
			Conditions: &map[string]any{
				"StringEquals": map[string]any{
					"aws:RequestedRegion":         stack.Region(),
					"bedrock:InferenceProfileArn": profileARN,
				},
			},
		}))
		fn.AddToRolePolicy(awsiam.NewPolicyStatement(&awsiam.PolicyStatementProps{
			Effect:    awsiam.Effect_ALLOW,
			Actions:   jsii.Strings("bedrock:InvokeModel"),
			Resources: &[]*string{globalModelARN},
			Conditions: &map[string]any{
				"StringEquals": map[string]any{
					"aws:RequestedRegion":         "unspecified",
					"bedrock:InferenceProfileArn": profileARN,
				},
			},
		}))
	case "us", "eu", "jp", "apac", "au":
		if !hasPrefix || baseModel == "" {
			return
		}
		profileARN := stack.FormatArn(&awscdk.ArnComponents{
			Service:      jsii.String("bedrock"),
			Resource:     jsii.String("inference-profile"),
			ResourceName: jsii.String(modelID),
			ArnFormat:    awscdk.ArnFormat_SLASH_RESOURCE_NAME,
		})
		crossRegionModelARN := stack.FormatArn(&awscdk.ArnComponents{
			Service:      jsii.String("bedrock"),
			Region:       jsii.String("*"),
			Account:      jsii.String(""),
			Resource:     jsii.String("foundation-model"),
			ResourceName: jsii.String(baseModel),
			ArnFormat:    awscdk.ArnFormat_SLASH_RESOURCE_NAME,
		})
		fn.AddToRolePolicy(awsiam.NewPolicyStatement(&awsiam.PolicyStatementProps{
			Effect:    awsiam.Effect_ALLOW,
			Actions:   jsii.Strings("bedrock:InvokeModel"),
			Resources: &[]*string{profileARN},
		}))
		fn.AddToRolePolicy(awsiam.NewPolicyStatement(&awsiam.PolicyStatementProps{
			Effect:    awsiam.Effect_ALLOW,
			Actions:   jsii.Strings("bedrock:InvokeModel"),
			Resources: &[]*string{crossRegionModelARN},
			Conditions: &map[string]any{
				"StringEquals": map[string]any{
					"bedrock:InferenceProfileArn": profileARN,
				},
			},
		}))
	default:
		modelARN := stack.FormatArn(&awscdk.ArnComponents{
			Service:      jsii.String("bedrock"),
			Account:      jsii.String(""),
			Resource:     jsii.String("foundation-model"),
			ResourceName: jsii.String(modelID),
			ArnFormat:    awscdk.ArnFormat_SLASH_RESOURCE_NAME,
		})
		fn.AddToRolePolicy(awsiam.NewPolicyStatement(&awsiam.PolicyStatementProps{
			Effect:    awsiam.Effect_ALLOW,
			Actions:   jsii.Strings("bedrock:InvokeModel"),
			Resources: &[]*string{modelARN},
		}))
	}
}

// configureAPIThrottling sets per-route write throttles on the default stage and
// adds explicit route dependencies so CloudFormation creates routes before applying RouteSettings.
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

const apiAccessLogFormat = `{"requestId":"$context.requestId","ip":"$context.identity.sourceIp","requestTime":"$context.requestTime","httpMethod":"$context.httpMethod","routeKey":"$context.routeKey","path":"$context.path","status":"$context.status","protocol":"$context.protocol","responseLength":"$context.responseLength","responseLatency":"$context.responseLatency","integrationLatency":"$context.integrationLatency","integrationError":"$context.integrationErrorMessage","errorMessage":"$context.error.message"}`

// configureAPIAccessLogging attaches a 14-day CloudWatch log group to the default stage
// in place so CloudFormation updates the existing $default stage without replacing it.
func configureAPIAccessLogging(stack awscdk.Stack, httpApi awsapigatewayv2.HttpApi) {
	cfnStage, ok := httpApi.DefaultStage().Node().DefaultChild().(awsapigatewayv2.CfnStage)
	if !ok {
		return
	}
	accessLogGroup := awslogs.NewLogGroup(stack, jsii.String("ApiAccessLogGroup"), &awslogs.LogGroupProps{
		Retention:     awslogs.RetentionDays_TWO_WEEKS,
		RemovalPolicy: awscdk.RemovalPolicy_DESTROY,
	})
	cfnStage.SetAccessLogSettings(&awsapigatewayv2.CfnStage_AccessLogSettingsProperty{
		DestinationArn: accessLogGroup.LogGroupArn(),
		Format:         jsii.String(apiAccessLogFormat),
	})
}
