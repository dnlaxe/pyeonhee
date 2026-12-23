package main

import (
	"github.com/aws/aws-cdk-go/awscdk/v2"
	"github.com/aws/aws-cdk-go/awscdk/v2/awsdynamodb"
	"github.com/aws/aws-cdk-go/awscdk/v2/awss3"
	"github.com/aws/jsii-runtime-go"
)

type storageResources struct {
	table         awsdynamodb.Table
	siteBucket    awss3.Bucket
	uploadsBucket awss3.Bucket
}

func newStorageResources(stack awscdk.Stack, uploadCORSOrigins []string) storageResources {
	table := awsdynamodb.NewTable(stack, jsii.String("AppTable"), &awsdynamodb.TableProps{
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
		PointInTimeRecoverySpecification: &awsdynamodb.PointInTimeRecoverySpecification{
			PointInTimeRecoveryEnabled: jsii.Bool(true),
		},
		RemovalPolicy: awscdk.RemovalPolicy_RETAIN,
	})

	siteBucket := awss3.NewBucket(stack, jsii.String("SiteBucket"), &awss3.BucketProps{
		BlockPublicAccess: awss3.BlockPublicAccess_BLOCK_ALL(),
		Encryption:        awss3.BucketEncryption_S3_MANAGED,
		EnforceSSL:        jsii.Bool(true),
		RemovalPolicy:     awscdk.RemovalPolicy_DESTROY,
		AutoDeleteObjects: jsii.Bool(true),
	})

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
			{
				Id:         jsii.String("ExpireMedia14d"),
				Prefix:     jsii.String("media/"),
				TagFilters: &map[string]any{"retention": "14d"},
				Expiration: awscdk.Duration_Days(jsii.Number(14)),
			},
			{
				Id:         jsii.String("ExpireMedia60d"),
				Prefix:     jsii.String("media/"),
				TagFilters: &map[string]any{"retention": "60d"},
				Expiration: awscdk.Duration_Days(jsii.Number(60)),
			},
			{
				Id:         jsii.String("ExpireMediaMax180d"),
				Prefix:     jsii.String("media/"),
				Expiration: awscdk.Duration_Days(jsii.Number(180)),
			},
		},
		Cors: &[]*awss3.CorsRule{
			{
				AllowedMethods: &[]awss3.HttpMethods{awss3.HttpMethods_PUT},
				AllowedOrigins: jsii.Strings(uploadCORSOrigins...),
				AllowedHeaders: jsii.Strings("Content-Type"),
				MaxAge:         jsii.Number(3000),
			},
		},
	})

	return storageResources{
		table:         table,
		siteBucket:    siteBucket,
		uploadsBucket: uploadsBucket,
	}
}
