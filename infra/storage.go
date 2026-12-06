package main

import (
	"strings"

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

func newStorageResources(stack awscdk.Stack, uploadCorsOrigins []*string) storageResources {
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

	return storageResources{
		table:         table,
		siteBucket:    siteBucket,
		uploadsBucket: uploadsBucket,
	}
}

func parseOrigins(raw string) []*string {
	var origins []*string
	for part := range strings.SplitSeq(raw, ",") {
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
