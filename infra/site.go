package main

import (
	"os"
	"strconv"
	"strings"

	"github.com/aws/aws-cdk-go/awscdk/v2"
	"github.com/aws/aws-cdk-go/awscdk/v2/awsapigatewayv2"
	"github.com/aws/aws-cdk-go/awscdk/v2/awscertificatemanager"
	"github.com/aws/aws-cdk-go/awscdk/v2/awscloudfront"
	"github.com/aws/aws-cdk-go/awscdk/v2/awscloudfrontorigins"
	"github.com/aws/aws-cdk-go/awscdk/v2/awslogs"
	"github.com/aws/aws-cdk-go/awscdk/v2/awss3deployment"
	"github.com/aws/jsii-runtime-go"
)

type siteResources struct {
	distribution awscloudfront.Distribution
	siteURL      string
}

func newSiteResources(stack awscdk.Stack, storage storageResources, httpApi awsapigatewayv2.HttpApi, frontendDistPath string) siteResources {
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
				storage.siteBucket,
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
		storage.uploadsBucket,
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

	deployLogGroup := awslogs.NewLogGroup(stack, jsii.String("DeployWebsiteLogGroup"), &awslogs.LogGroupProps{
		Retention:     awslogs.RetentionDays_TWO_WEEKS,
		RemovalPolicy: awscdk.RemovalPolicy_DESTROY,
	})

	awss3deployment.NewBucketDeployment(stack, jsii.String("DeployWebsite"), &awss3deployment.BucketDeploymentProps{
		Sources: &[]awss3deployment.ISource{
			awss3deployment.Source_Asset(jsii.String(frontendDistPath), nil),
		},
		DestinationBucket: storage.siteBucket,
		Distribution:      distribution,
		DistributionPaths: jsii.Strings("/*"),
		LogGroup:          deployLogGroup,
	})

	return siteResources{
		distribution: distribution,
		siteURL:      siteURL,
	}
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
