package main

import (
	"os"
	"strconv"
	"strings"

	"github.com/aws/aws-cdk-go/awscdk/v2"
	"github.com/aws/aws-cdk-go/awscdk/v2/awsapigatewayv2"
	"github.com/aws/aws-cdk-go/awscdk/v2/awsapigatewayv2integrations"
	"github.com/aws/aws-cdk-go/awscdk/v2/awsbudgets"
	"github.com/aws/aws-cdk-go/awscdk/v2/awscertificatemanager"
	"github.com/aws/aws-cdk-go/awscdk/v2/awscloudwatch"
	"github.com/aws/aws-cdk-go/awscdk/v2/awscloudwatchactions"
	"github.com/aws/aws-cdk-go/awscdk/v2/awsdynamodb"
	"github.com/aws/aws-cdk-go/awscdk/v2/awsiam"

	"github.com/aws/aws-cdk-go/awscdk/v2/awslambda"
	"github.com/aws/aws-cdk-go/awscdk/v2/awslogs"
	"github.com/aws/aws-cdk-go/awscdk/v2/awssns"
	"github.com/aws/aws-cdk-go/awscdk/v2/awssnssubscriptions"
	"github.com/aws/aws-cdk-go/awscdklambdagoalpha/v2"
	"github.com/aws/constructs-go/constructs/v10"
	"github.com/aws/jsii-runtime-go"

	"github.com/aws/aws-cdk-go/awscdk/v2/awscloudfront"
	"github.com/aws/aws-cdk-go/awscdk/v2/awscloudfrontorigins"
	"github.com/aws/aws-cdk-go/awscdk/v2/awss3"

	"github.com/aws/aws-cdk-go/awscdk/v2/awss3deployment"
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

	table := awsdynamodb.NewTable(stack, jsii.String("JobsTable"), &awsdynamodb.TableProps{
		PartitionKey: &awsdynamodb.Attribute{
			Name: jsii.String("PK"),
			Type: awsdynamodb.AttributeType_STRING,
		},
		SortKey: &awsdynamodb.Attribute{
			Name: jsii.String("SK"),
			Type: awsdynamodb.AttributeType_STRING,
		},
		BillingMode:         awsdynamodb.BillingMode_PAY_PER_REQUEST,
		TimeToLiveAttribute: jsii.String("ttl"),
		RemovalPolicy:       awscdk.RemovalPolicy_DESTROY,
	})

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
			"TABLE_NAME":              table.TableName(),
			"MOCK_BOT_CHECK_PASSWORD": jsii.String(os.Getenv("MOCK_BOT_CHECK_PASSWORD")),
			"BOT_CHECK_PROVIDER":      jsii.String(envOr("BOT_CHECK_PROVIDER", "mock")),
			"PAYMENT_PROVIDER":        jsii.String(envOr("PAYMENT_PROVIDER", "mock")),
			"SES_FROM_EMAIL":          jsii.String(os.Getenv("SES_FROM_EMAIL")),
		},
	})

	table.GrantReadWriteData(fn)

	sesFrom := strings.TrimSpace(os.Getenv("SES_FROM_EMAIL"))
	if sesFrom != "" {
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
			Conditions: &map[string]interface{}{
				"StringEquals": map[string]interface{}{
					"ses:FromAddress": sesFrom,
				},
			},
		}))
	}

	httpApi := awsapigatewayv2.NewHttpApi(stack, jsii.String("JobsApi"), &awsapigatewayv2.HttpApiProps{
		ApiName: jsii.String("pyeonhee-jobs"),
	})

	integration := awsapigatewayv2integrations.NewHttpLambdaIntegration(
		jsii.String("JobsIntegration"),
		fn,
		nil,
	)

	httpApi.AddRoutes(&awsapigatewayv2.AddRoutesOptions{
		Path:        jsii.String("/api/listings"),
		Methods:     &[]awsapigatewayv2.HttpMethod{awsapigatewayv2.HttpMethod_GET},
		Integration: integration,
	})

	httpApi.AddRoutes(&awsapigatewayv2.AddRoutesOptions{
		Path:        jsii.String("/api/jobs"),
		Methods:     &[]awsapigatewayv2.HttpMethod{awsapigatewayv2.HttpMethod_POST},
		Integration: integration,
	})

	httpApi.AddRoutes(&awsapigatewayv2.AddRoutesOptions{
		Path:        jsii.String("/api/jobs/{id}"),
		Methods:     &[]awsapigatewayv2.HttpMethod{awsapigatewayv2.HttpMethod_GET},
		Integration: integration,
	})

	httpApi.AddRoutes(&awsapigatewayv2.AddRoutesOptions{
		Path:        jsii.String("/api/market"),
		Methods:     &[]awsapigatewayv2.HttpMethod{awsapigatewayv2.HttpMethod_POST},
		Integration: integration,
	})

	httpApi.AddRoutes(&awsapigatewayv2.AddRoutesOptions{
		Path:        jsii.String("/api/services"),
		Methods:     &[]awsapigatewayv2.HttpMethod{awsapigatewayv2.HttpMethod_POST},
		Integration: integration,
	})

	httpApi.AddRoutes(&awsapigatewayv2.AddRoutesOptions{
		Path:        jsii.String("/api/listings/publish"),
		Methods:     &[]awsapigatewayv2.HttpMethod{awsapigatewayv2.HttpMethod_POST},
		Integration: integration,
	})

	httpApi.AddRoutes(&awsapigatewayv2.AddRoutesOptions{
		Path:        jsii.String("/api/services/{id}"),
		Methods:     &[]awsapigatewayv2.HttpMethod{awsapigatewayv2.HttpMethod_GET},
		Integration: integration,
	})

	httpApi.AddRoutes(&awsapigatewayv2.AddRoutesOptions{
		Path:        jsii.String("/api/market/{id}"),
		Methods:     &[]awsapigatewayv2.HttpMethod{awsapigatewayv2.HttpMethod_GET},
		Integration: integration,
	})

	httpApi.AddRoutes(&awsapigatewayv2.AddRoutesOptions{
		Path:        jsii.String("/api/payments/checkout"),
		Methods:     &[]awsapigatewayv2.HttpMethod{awsapigatewayv2.HttpMethod_POST},
		Integration: integration,
	})

	httpApi.AddRoutes(&awsapigatewayv2.AddRoutesOptions{
		Path:        jsii.String("/api/payments/confirm"),
		Methods:     &[]awsapigatewayv2.HttpMethod{awsapigatewayv2.HttpMethod_POST},
		Integration: integration,
	})

	httpApi.AddRoutes(&awsapigatewayv2.AddRoutesOptions{
		Path:        jsii.String("/api/contact"),
		Methods:     &[]awsapigatewayv2.HttpMethod{awsapigatewayv2.HttpMethod_POST},
		Integration: integration,
	})

	httpApi.AddRoutes(&awsapigatewayv2.AddRoutesOptions{
		Path:        jsii.String("/api/report"),
		Methods:     &[]awsapigatewayv2.HttpMethod{awsapigatewayv2.HttpMethod_POST},
		Integration: integration,
	})

	if cfnStage, ok := httpApi.DefaultStage().Node().DefaultChild().(awsapigatewayv2.CfnStage); ok {
		cfnStage.SetDefaultRouteSettings(&awsapigatewayv2.CfnStage_RouteSettingsProperty{
			ThrottlingRateLimit:  jsii.Number(20),
			ThrottlingBurstLimit: jsii.Number(40),
		})
		writeThrottle := map[string]interface{}{
			"ThrottlingRateLimit":  5,
			"ThrottlingBurstLimit": 10,
		}
		cfnStage.SetRouteSettings(map[string]interface{}{
			"POST /api/jobs":              writeThrottle,
			"POST /api/market":            writeThrottle,
			"POST /api/services":          writeThrottle,
			"POST /api/listings/publish":  writeThrottle,
			"POST /api/payments/checkout": writeThrottle,
			"POST /api/payments/confirm":  writeThrottle,
			"POST /api/contact":           writeThrottle,
			"POST /api/report":            writeThrottle,
		})
	}

	siteBucket := awss3.NewBucket(stack, jsii.String("SiteBucket"), &awss3.BucketProps{
		BlockPublicAccess: awss3.BlockPublicAccess_BLOCK_ALL(),
		Encryption:        awss3.BucketEncryption_S3_MANAGED,
		EnforceSSL:        jsii.Bool(true),
		RemovalPolicy:     awscdk.RemovalPolicy_DESTROY,
		AutoDeleteObjects: jsii.Bool(true),
	})

	uploadCorsOrigins := parseOrigins(os.Getenv("UPLOAD_CORS_ORIGINS"))

	uploadsBucket := awss3.NewBucket(stack, jsii.String("UploadsBucket"), &awss3.BucketProps{
		BlockPublicAccess: awss3.BlockPublicAccess_BLOCK_ALL(),
		Encryption:        awss3.BucketEncryption_S3_MANAGED,
		EnforceSSL:        jsii.Bool(true),
		RemovalPolicy:     awscdk.RemovalPolicy_RETAIN,
		LifecycleRules: &[]*awss3.LifecycleRule{
			{
				Id:                                  jsii.String("ExpireTmpUploads"),
				Prefix:                              jsii.String("tmp/"),
				Expiration:                          awscdk.Duration_Days(jsii.Number(1)),
				AbortIncompleteMultipartUploadAfter: awscdk.Duration_Days(jsii.Number(1)),
			},
		},
		Cors: &[]*awss3.CorsRule{
			{
				AllowedMethods: &[]awss3.HttpMethods{awss3.HttpMethods_PUT},
				AllowedOrigins: &uploadCorsOrigins,
				AllowedHeaders: jsii.Strings("Content-Type"),
				MaxAge:         jsii.Number(3000),
			},
		},
	})

	uploadsBucket.GrantPut(fn, jsii.String("tmp/*"))
	uploadsBucket.GrantRead(fn, jsii.String("tmp/*"))
	uploadsBucket.GrantPut(fn, jsii.String("media/*"))
	uploadsBucket.GrantRead(fn, jsii.String("media/*"))
	fn.AddEnvironment(jsii.String("UPLOADS_BUCKET"), uploadsBucket.BucketName(), nil)

	siteDomain := strings.TrimSpace(os.Getenv("SITE_DOMAIN"))
	siteCertArn := strings.TrimSpace(os.Getenv("SITE_CERTIFICATE_ARN"))
	if (siteDomain == "") != (siteCertArn == "") {
		panic("SITE_DOMAIN and SITE_CERTIFICATE_ARN must both be set or both be empty")
	}

	spaRewriteFn := awscloudfront.NewFunction(stack, jsii.String("SpaRewriteFunction"), &awscloudfront.FunctionProps{
		Runtime: awscloudfront.FunctionRuntime_JS_2_0(),
		Code:    awscloudfront.FunctionCode_FromInline(jsii.String(spaRewriteCode(siteDomain))),
	})

	distProps := &awscloudfront.DistributionProps{
		DefaultRootObject: jsii.String("index.html"),
		DefaultBehavior: &awscloudfront.BehaviorOptions{
			Origin: awscloudfrontorigins.S3BucketOrigin_WithOriginAccessControl(
				siteBucket,
				nil,
			),
			ViewerProtocolPolicy: awscloudfront.ViewerProtocolPolicy_REDIRECT_TO_HTTPS,
			FunctionAssociations: &[]*awscloudfront.FunctionAssociation{
				{
					EventType: awscloudfront.FunctionEventType_VIEWER_REQUEST,
					Function:  spaRewriteFn,
				},
			},
		},
	}
	if siteDomain != "" {
		distProps.DomainNames = jsii.Strings(siteDomain, "www."+siteDomain)
		distProps.Certificate = awscertificatemanager.Certificate_FromCertificateArn(
			stack,
			jsii.String("SiteCertificate"),
			jsii.String(siteCertArn),
		)
	}

	distribution := awscloudfront.NewDistribution(stack, jsii.String("SiteDistribution"), distProps)

	uploadsOrigin := awscloudfrontorigins.S3BucketOrigin_WithOriginAccessControl(
		uploadsBucket,
		nil,
	)

	distribution.AddBehavior(
		jsii.String("/media/*"),
		uploadsOrigin,
		&awscloudfront.AddBehaviorOptions{
			ViewerProtocolPolicy: awscloudfront.ViewerProtocolPolicy_REDIRECT_TO_HTTPS,
		},
	)

	apiDomain := awscdk.Fn_Select(jsii.Number(2), awscdk.Fn_Split(jsii.String("/"), httpApi.ApiEndpoint(), nil))
	apiOrigin := awscloudfrontorigins.NewHttpOrigin(apiDomain, &awscloudfrontorigins.HttpOriginProps{
		ProtocolPolicy: awscloudfront.OriginProtocolPolicy_HTTPS_ONLY,
		OriginSslProtocols: &[]awscloudfront.OriginSslPolicy{
			awscloudfront.OriginSslPolicy_TLS_V1_2,
		},
	})

	distribution.AddBehavior(
		jsii.String("/api/*"),
		apiOrigin,
		&awscloudfront.AddBehaviorOptions{
			AllowedMethods:       awscloudfront.AllowedMethods_ALLOW_ALL(),
			CachePolicy:          awscloudfront.CachePolicy_CACHING_DISABLED(),
			OriginRequestPolicy:  awscloudfront.OriginRequestPolicy_ALL_VIEWER_EXCEPT_HOST_HEADER(),
			ViewerProtocolPolicy: awscloudfront.ViewerProtocolPolicy_REDIRECT_TO_HTTPS,
		},
	)

	siteURL := "https://" + *distribution.DistributionDomainName()
	if siteDomain != "" {
		siteURL = "https://" + siteDomain
	}

	fn.AddEnvironment(
		jsii.String("MEDIA_BASE_URL"),
		jsii.String(siteURL),
		nil,
	)

	deployLogGroup := awslogs.NewLogGroup(stack, jsii.String("DeployWebsiteLogGroup"), &awslogs.LogGroupProps{
		Retention:     awslogs.RetentionDays_TWO_WEEKS,
		RemovalPolicy: awscdk.RemovalPolicy_DESTROY,
	})

	awss3deployment.NewBucketDeployment(stack, jsii.String("DeployWebsite"), &awss3deployment.BucketDeploymentProps{
		Sources: &[]awss3deployment.ISource{
			awss3deployment.Source_Asset(jsii.String(frontendDistPath), nil),
		},
		DestinationBucket: siteBucket,
		Distribution:      distribution,
		DistributionPaths: jsii.Strings("/*"),
		LogGroup:          deployLogGroup,
	})

	alertsTopic := awssns.NewTopic(stack, jsii.String("AlertsTopic"), &awssns.TopicProps{
		DisplayName: jsii.String("Pyeonhee Alerts"),
		EnforceSSL:  jsii.Bool(true),
	})
	if alertEmail := strings.TrimSpace(os.Getenv("ALERT_EMAIL")); alertEmail != "" {
		alertsTopic.AddSubscription(awssnssubscriptions.NewEmailSubscription(jsii.String(alertEmail), nil))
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
		Conditions: &map[string]interface{}{
			"StringEquals": map[string]interface{}{
				"aws:SourceAccount": stack.Account(),
			},
			"ArnLike": map[string]interface{}{
				"aws:SourceArn": stack.FormatArn(&awscdk.ArnComponents{
					Service:  jsii.String("budgets"),
					Region:   jsii.String(""),
					Resource: jsii.String("*"),
				}),
			},
		},
	}))

	monthlyBudgetUSD := parseBudgetUSD(os.Getenv("MONTHLY_BUDGET_USD"), 5)
	budgetSubscribers := []interface{}{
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
				Amount: jsii.Number(monthlyBudgetUSD),
				Unit:   jsii.String("USD"),
			},
		},
		NotificationsWithSubscribers: []interface{}{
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
	if budgetPolicy.PolicyDependable != nil {
		budget.Node().AddDependency(budgetPolicy.PolicyDependable)
	}

	awscdk.NewCfnOutput(stack, jsii.String("SiteBucketName"), &awscdk.CfnOutputProps{
		Value: siteBucket.BucketName(),
	})

	awscdk.NewCfnOutput(stack, jsii.String("TableName"), &awscdk.CfnOutputProps{
		Value: table.TableName(),
	})
	awscdk.NewCfnOutput(stack, jsii.String("ApiUrl"), &awscdk.CfnOutputProps{
		Value: httpApi.ApiEndpoint(),
	})
	awscdk.NewCfnOutput(stack, jsii.String("SiteUrl"), &awscdk.CfnOutputProps{
		Value: jsii.String(siteURL),
	})

	awscdk.NewCfnOutput(stack, jsii.String("UploadsBucketName"), &awscdk.CfnOutputProps{
		Value: uploadsBucket.BucketName(),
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

// env determines the AWS environment (account+region) in which our stack is to
// be deployed. For more information see: https://docs.aws.amazon.com/cdk/latest/guide/environments.html
func env() *awscdk.Environment {
	// If unspecified, this stack will be "environment-agnostic".
	// Account/Region-dependent features and context lookups will not work, but a
	// single synthesized template can be deployed anywhere.
	//---------------------------------------------------------------------------
	account := os.Getenv("CDK_DEFAULT_ACCOUNT")
	region := os.Getenv("CDK_DEFAULT_REGION")

	if account == "" || region == "" {
		return nil
	}
	return &awscdk.Environment{
		Account: jsii.String(account),
		Region:  jsii.String(region),
	}

	// Uncomment if you know exactly what account and region you want to deploy
	// the stack to. This is the recommendation for production stacks.
	//---------------------------------------------------------------------------
	// return &awscdk.Environment{
	//  Account: jsii.String("123456789012"),
	//  Region:  jsii.String("us-east-1"),
	// }

	// Uncomment to specialize this stack for the AWS Account and Region that are
	// implied by the current CLI configuration. This is recommended for dev
	// stacks.
	//---------------------------------------------------------------------------
	// return &awscdk.Environment{
	//  Account: jsii.String(os.Getenv("CDK_DEFAULT_ACCOUNT")),
	//  Region:  jsii.String(os.Getenv("CDK_DEFAULT_REGION")),
	// }
}

func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func parseOrigins(raw string) []*string {
	var origins []*string
	for _, part := range strings.Split(raw, ",") {
		o := strings.TrimRight(strings.TrimSpace(part), "/")
		if o != "" {
			origins = append(origins, jsii.String(o))
		}
	}
	if len(origins) == 0 {
		panic("UPLOAD_CORS_ORIGINS must be set (e.g. https://yourdomain.com)")
	}
	return origins
}

func parseBudgetUSD(raw string, fallback float64) float64 {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return fallback
	}
	v, err := strconv.ParseFloat(raw, 64)
	if err != nil || v <= 0 {
		panic("MONTHLY_BUDGET_USD must be a positive number (e.g. 5)")
	}
	return v
}

func spaRewriteCode(canonicalHost string) string {
	redirectBlock := ""
	if canonicalHost != "" {
		redirectBlock = `
  var canonical = ` + strconv.Quote(canonicalHost) + `;
  var host = request.headers.host && request.headers.host.value;
  if (host && host !== canonical) {
    var qs = request.querystring;
    var parts = [];
    for (var k in qs) {
      if (qs[k].multiValue) {
        for (var i = 0; i < qs[k].multiValue.length; i++) {
          parts.push(qs[k].multiValue[i].value ? k + '=' + qs[k].multiValue[i].value : k);
        }
      } else {
        parts.push(qs[k].value ? k + '=' + qs[k].value : k);
      }
    }
    var query = parts.length ? '?' + parts.join('&') : '';
    return {
      statusCode: 301,
      statusDescription: 'Moved Permanently',
      headers: {
        location: { value: 'https://' + canonical + uri + query }
      }
    };
  }`
	}
	return `
function handler(event) {
  var request = event.request;
  var uri = request.uri;` + redirectBlock + `
  if (uri.endsWith('/') || !uri.includes('.')) {
    request.uri = '/index.html';
  }
  return request;
}
`
}
