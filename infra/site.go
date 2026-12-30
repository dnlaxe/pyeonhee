package main

import (
	"strconv"

	"github.com/aws/aws-cdk-go/awscdk/v2"
	"github.com/aws/aws-cdk-go/awscdk/v2/awsapigatewayv2"
	"github.com/aws/aws-cdk-go/awscdk/v2/awscertificatemanager"
	"github.com/aws/aws-cdk-go/awscdk/v2/awscloudfront"
	"github.com/aws/aws-cdk-go/awscdk/v2/awscloudfrontorigins"
	"github.com/aws/aws-cdk-go/awscdk/v2/awslogs"
	"github.com/aws/aws-cdk-go/awscdk/v2/awss3deployment"
	"github.com/aws/jsii-runtime-go"
)

type siteConfig struct {
	frontendDistPath string
	domain           string
	certificateARN   string
}

func newSiteResources(stack awscdk.Stack, storage storageResources, httpApi awsapigatewayv2.HttpApi, cfg siteConfig) string {
	spaRewriteFn := awscloudfront.NewFunction(stack, jsii.String("SpaRewriteFunction"), &awscloudfront.FunctionProps{
		Runtime: awscloudfront.FunctionRuntime_JS_2_0(),
		Code:    awscloudfront.FunctionCode_FromInline(jsii.String(spaRewriteCode(cfg.domain))),
	})

	siteCSP := awscdk.Fn_Join(jsii.String(""), &[]*string{
		jsii.String("default-src 'self'; script-src 'self'; style-src 'self' https://fonts.googleapis.com; font-src 'self' https://fonts.gstatic.com; img-src 'self' blob:; connect-src 'self' https://"),
		storage.uploadsBucket.BucketRegionalDomainName(),
		jsii.String("; object-src 'none'; base-uri 'self'; frame-ancestors 'none'; form-action 'self'; upgrade-insecure-requests"),
	})
	siteHeadersPolicy := newSecurityHeadersPolicy(
		stack,
		"SiteResponseHeadersPolicy",
		"Security headers and strict CSP for the SPA origin",
		awscloudfront.HeadersReferrerPolicy_STRICT_ORIGIN_WHEN_CROSS_ORIGIN,
		siteCSP,
	)
	siteNoIndexHeadersPolicy := newSecurityHeadersPolicy(
		stack,
		"SiteNoIndexResponseHeadersPolicy",
		"Security headers, strict CSP, and X-Robots-Tag noindex for non-public SPA routes",
		awscloudfront.HeadersReferrerPolicy_STRICT_ORIGIN_WHEN_CROSS_ORIGIN,
		siteCSP,
		noIndexCustomHeader(),
	)
	mediaHeadersPolicy := newSecurityHeadersPolicy(
		stack,
		"MediaResponseHeadersPolicy",
		"Sandboxed security headers for user-uploaded media",
		awscloudfront.HeadersReferrerPolicy_NO_REFERRER,
		jsii.String("default-src 'none'; sandbox"),
	)
	apiHeadersPolicy := newSecurityHeadersPolicy(
		stack,
		"ApiResponseHeadersPolicy",
		"Security headers for API responses",
		awscloudfront.HeadersReferrerPolicy_NO_REFERRER,
		jsii.String("default-src 'none'; frame-ancestors 'none'"),
		noIndexCustomHeader(),
	)
	sitemapHeadersPolicy := newSecurityHeadersPolicy(
		stack,
		"SitemapResponseHeadersPolicy",
		"Security headers for sitemap.xml responses",
		awscloudfront.HeadersReferrerPolicy_NO_REFERRER,
		jsii.String("default-src 'none'; frame-ancestors 'none'"),
	)

	siteOrigin := awscloudfrontorigins.S3BucketOrigin_WithOriginAccessControl(
		storage.siteBucket,
		nil,
	)
	spaRewriteAssociations := &[]*awscloudfront.FunctionAssociation{
		{
			EventType: awscloudfront.FunctionEventType_VIEWER_REQUEST,
			Function:  spaRewriteFn,
		},
	}

	distProps := &awscloudfront.DistributionProps{
		DefaultRootObject: jsii.String("index.html"),
		DefaultBehavior: &awscloudfront.BehaviorOptions{
			Origin:                siteOrigin,
			ViewerProtocolPolicy:  awscloudfront.ViewerProtocolPolicy_REDIRECT_TO_HTTPS,
			ResponseHeadersPolicy: siteHeadersPolicy,
			FunctionAssociations:  spaRewriteAssociations,
		},
	}
	if cfg.domain != "" {
		distProps.DomainNames = jsii.Strings(cfg.domain, "www."+cfg.domain)
		distProps.Certificate = awscertificatemanager.Certificate_FromCertificateArn(
			stack,
			jsii.String("SiteCertificate"),
			jsii.String(cfg.certificateARN),
		)
		distProps.MinimumProtocolVersion = awscloudfront.SecurityPolicyProtocol_TLS_V1_2_2021
	}

	distribution := awscloudfront.NewDistribution(stack, jsii.String("SiteDistribution"), distProps)

	for _, path := range []string{"/report/*", "/manage/*", "/pay", "/pay/*", "/post", "/post/*"} {
		distribution.AddBehavior(
			jsii.String(path),
			siteOrigin,
			&awscloudfront.AddBehaviorOptions{
				ViewerProtocolPolicy:  awscloudfront.ViewerProtocolPolicy_REDIRECT_TO_HTTPS,
				ResponseHeadersPolicy: siteNoIndexHeadersPolicy,
				FunctionAssociations:  spaRewriteAssociations,
			},
		)
	}

	uploadsOrigin := awscloudfrontorigins.S3BucketOrigin_WithOriginAccessControl(
		storage.uploadsBucket,
		nil,
	)
	distribution.AddBehavior(
		jsii.String("/media/*"),
		uploadsOrigin,
		&awscloudfront.AddBehaviorOptions{
			ViewerProtocolPolicy:  awscloudfront.ViewerProtocolPolicy_REDIRECT_TO_HTTPS,
			ResponseHeadersPolicy: mediaHeadersPolicy,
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
			AllowedMethods:        awscloudfront.AllowedMethods_ALLOW_ALL(),
			CachePolicy:           awscloudfront.CachePolicy_CACHING_DISABLED(),
			OriginRequestPolicy:   awscloudfront.OriginRequestPolicy_ALL_VIEWER_EXCEPT_HOST_HEADER(),
			ViewerProtocolPolicy:  awscloudfront.ViewerProtocolPolicy_REDIRECT_TO_HTTPS,
			ResponseHeadersPolicy: apiHeadersPolicy,
		},
	)

	sitemapCachePolicy := awscloudfront.NewCachePolicy(stack, jsii.String("SitemapCachePolicy"), &awscloudfront.CachePolicyProps{
		Comment:                    jsii.String("Short-lived cache for dynamic sitemap.xml"),
		MinTtl:                     awscdk.Duration_Seconds(jsii.Number(0)),
		DefaultTtl:                 awscdk.Duration_Minutes(jsii.Number(15)),
		MaxTtl:                     awscdk.Duration_Hours(jsii.Number(1)),
		CookieBehavior:             awscloudfront.CacheCookieBehavior_None(),
		HeaderBehavior:             awscloudfront.CacheHeaderBehavior_None(),
		QueryStringBehavior:        awscloudfront.CacheQueryStringBehavior_None(),
		EnableAcceptEncodingGzip:   jsii.Bool(true),
		EnableAcceptEncodingBrotli: jsii.Bool(true),
	})
	distribution.AddBehavior(
		jsii.String("/sitemap.xml"),
		apiOrigin,
		&awscloudfront.AddBehaviorOptions{
			AllowedMethods:        awscloudfront.AllowedMethods_ALLOW_GET_HEAD(),
			CachePolicy:           sitemapCachePolicy,
			ViewerProtocolPolicy:  awscloudfront.ViewerProtocolPolicy_REDIRECT_TO_HTTPS,
			ResponseHeadersPolicy: sitemapHeadersPolicy,
		},
	)

	siteURL := "https://" + *distribution.DistributionDomainName()
	if cfg.domain != "" {
		siteURL = "https://" + cfg.domain
	}

	deployLogGroup := awslogs.NewLogGroup(stack, jsii.String("DeployWebsiteLogGroup"), &awslogs.LogGroupProps{
		Retention:     awslogs.RetentionDays_TWO_WEEKS,
		RemovalPolicy: awscdk.RemovalPolicy_DESTROY,
	})

	awss3deployment.NewBucketDeployment(stack, jsii.String("DeployWebsite"), &awss3deployment.BucketDeploymentProps{
		Sources: &[]awss3deployment.ISource{
			awss3deployment.Source_Asset(jsii.String(cfg.frontendDistPath), nil),
		},
		DestinationBucket: storage.siteBucket,
		Distribution:      distribution,
		DistributionPaths: jsii.Strings("/*"),
		LogGroup:          deployLogGroup,
	})

	return siteURL
}

func newSecurityHeadersPolicy(
	stack awscdk.Stack,
	id string,
	comment string,
	referrerPolicy awscloudfront.HeadersReferrerPolicy,
	csp *string,
	extraHeaders ...*awscloudfront.ResponseCustomHeader,
) awscloudfront.ResponseHeadersPolicy {
	props := &awscloudfront.ResponseHeadersPolicyProps{
		Comment: jsii.String(comment),
		SecurityHeadersBehavior: &awscloudfront.ResponseSecurityHeadersBehavior{
			ContentSecurityPolicy: &awscloudfront.ResponseHeadersContentSecurityPolicy{
				ContentSecurityPolicy: csp,
				Override:              jsii.Bool(true),
			},
			ContentTypeOptions: &awscloudfront.ResponseHeadersContentTypeOptions{
				Override: jsii.Bool(true),
			},
			FrameOptions: &awscloudfront.ResponseHeadersFrameOptions{
				FrameOption: awscloudfront.HeadersFrameOption_DENY,
				Override:    jsii.Bool(true),
			},
			ReferrerPolicy: &awscloudfront.ResponseHeadersReferrerPolicy{
				ReferrerPolicy: referrerPolicy,
				Override:       jsii.Bool(true),
			},
			StrictTransportSecurity: &awscloudfront.ResponseHeadersStrictTransportSecurity{
				AccessControlMaxAge: awscdk.Duration_Days(jsii.Number(365)),
				IncludeSubdomains:   jsii.Bool(true),
				Override:            jsii.Bool(true),
			},
		},
	}
	if len(extraHeaders) > 0 {
		props.CustomHeadersBehavior = &awscloudfront.ResponseCustomHeadersBehavior{
			CustomHeaders: &extraHeaders,
		}
	}
	return awscloudfront.NewResponseHeadersPolicy(stack, jsii.String(id), props)
}

func noIndexCustomHeader() *awscloudfront.ResponseCustomHeader {
	return &awscloudfront.ResponseCustomHeader{
		Header:   jsii.String("X-Robots-Tag"),
		Value:    jsii.String("noindex, nofollow"),
		Override: jsii.Bool(true),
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
