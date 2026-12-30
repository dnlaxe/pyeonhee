package main

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/aws/aws-cdk-go/awscdk/v2"
	"github.com/aws/aws-cdk-go/awscdk/v2/assertions"
	"github.com/aws/jsii-runtime-go"
	"github.com/cdklabs/cdk-nag-go/cdknag/v3"
)

func defaultTestConfig(t *testing.T) StackConfig {
	t.Helper()

	distDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(distDir, "index.html"), []byte("<html></html>"), 0o600); err != nil {
		t.Fatalf("write dummy frontend asset: %v", err)
	}

	cfg := DefaultStackConfig()
	cfg.UploadCORSOrigins = []string{"https://example.com"}
	cfg.FrontendDistPath = distDir
	return cfg
}

// synthTestTemplate synthesizes InfraStack directly from cfg without touching os.Getenv.
// Tests calling this helper must not use t.Parallel(): jsii-runtime-go's singleton
// kernel process is not safe for concurrent use.
func synthTestTemplate(t *testing.T, cfg StackConfig) assertions.Template {
	t.Helper()

	app := awscdk.NewApp(nil)
	stack := NewInfraStack(app, "TestStack", &InfraStackProps{
		Config: cfg,
	})
	return assertions.Template_FromStack(stack, nil)
}

func TestDefaultStack(t *testing.T) {
	template := synthTestTemplate(t, defaultTestConfig(t))

	t.Run("stage RouteSettings depend on routes", func(t *testing.T) {
		routeLogicalIDs := map[string]string{}
		routes := template.FindResources(jsii.String("AWS::ApiGatewayV2::Route"), nil)
		for logicalID, raw := range *routes {
			props, ok := (*raw)["Properties"].(map[string]any)
			if !ok {
				t.Fatalf("route %s: expected Properties map, got %T", logicalID, (*raw)["Properties"])
			}
			routeKey, ok := props["RouteKey"].(string)
			if !ok {
				t.Fatalf("route %s: expected RouteKey string, got %T", logicalID, props["RouteKey"])
			}
			routeLogicalIDs[routeKey] = logicalID
		}

		stages := template.FindResources(jsii.String("AWS::ApiGatewayV2::Stage"), nil)
		if len(*stages) != 1 {
			t.Fatalf("expected 1 API Gateway Stage, got %d", len(*stages))
		}

		for _, raw := range *stages {
			res := *raw
			props, ok := res["Properties"].(map[string]any)
			if !ok {
				t.Fatalf("stage: expected Properties map, got %T", res["Properties"])
			}
			routeSettings, ok := props["RouteSettings"].(map[string]any)
			if !ok || len(routeSettings) == 0 {
				t.Fatalf("expected non-empty RouteSettings on stage, got %v", props["RouteSettings"])
			}

			dependsOn := map[string]bool{}
			switch deps := res["DependsOn"].(type) {
			case string:
				dependsOn[deps] = true
			case []any:
				for _, d := range deps {
					if id, ok := d.(string); ok {
						dependsOn[id] = true
					}
				}
			}

			for routeKey := range routeSettings {
				logicalID, exists := routeLogicalIDs[routeKey]
				if !exists {
					t.Fatalf("RouteSettings references unknown route %q", routeKey)
				}
				if !dependsOn[logicalID] {
					t.Errorf("Stage DependsOn missing route %q (%s); got %v", routeKey, logicalID, res["DependsOn"])
				}
			}
		}
	})

	t.Run("HttpApi default stage logs access to 14-day CloudWatch log group", func(t *testing.T) {
		logGroups := template.FindResources(jsii.String("AWS::Logs::LogGroup"), nil)
		stages := template.FindResources(jsii.String("AWS::ApiGatewayV2::Stage"), nil)
		if len(*stages) != 1 {
			t.Fatalf("expected 1 API Gateway Stage, got %d", len(*stages))
		}

		for _, raw := range *stages {
			props, ok := (*raw)["Properties"].(map[string]any)
			if !ok {
				t.Fatalf("stage: expected Properties map, got %T", (*raw)["Properties"])
			}
			accessLogs, ok := props["AccessLogSettings"].(map[string]any)
			if !ok {
				t.Fatalf("stage: expected AccessLogSettings map, got %v", props["AccessLogSettings"])
			}

			destArn, ok := accessLogs["DestinationArn"].(map[string]any)
			if !ok {
				t.Fatalf("expected DestinationArn Fn::GetAtt map, got %T (%v)", accessLogs["DestinationArn"], accessLogs["DestinationArn"])
			}
			getAtt, ok := destArn["Fn::GetAtt"].([]any)
			if !ok || len(getAtt) != 2 || getAtt[1] != "Arn" {
				t.Fatalf("expected DestinationArn Fn::GetAtt [<logGroup>, Arn], got %v", destArn)
			}
			logGroupID, _ := getAtt[0].(string)
			lgRaw, exists := (*logGroups)[logGroupID]
			if !exists {
				t.Fatalf("DestinationArn references unknown LogGroup %q", logGroupID)
			}
			lgProps, _ := (*lgRaw)["Properties"].(map[string]any)
			if lgProps["RetentionInDays"] != float64(14) {
				t.Errorf("expected access log group RetentionInDays=14, got %v", lgProps["RetentionInDays"])
			}

			format, ok := accessLogs["Format"].(string)
			if !ok || format == "" {
				t.Fatalf("expected non-empty Format string, got %v", accessLogs["Format"])
			}
			if strings.ContainsAny(format, "\r\n") {
				t.Errorf("expected single-line Format, got %q", format)
			}
			var fields map[string]string
			if err := json.Unmarshal([]byte(format), &fields); err != nil {
				t.Fatalf("expected Format to be valid JSON, got %q: %v", format, err)
			}
			if fields["requestId"] != "$context.requestId" {
				t.Errorf("expected requestId=$context.requestId, got %q", fields["requestId"])
			}
			if fields["ip"] != "$context.identity.sourceIp" {
				t.Errorf("expected ip=$context.identity.sourceIp, got %q", fields["ip"])
			}
		}
	})

	t.Run("Lambda uses managed log group and default feature gates", func(t *testing.T) {
		template.HasResourceProperties(jsii.String("AWS::Lambda::Function"), map[string]any{
			"MemorySize": 512,
			"LoggingConfig": map[string]any{
				"LogGroup": assertions.Match_AnyValue(),
			},
			"Environment": map[string]any{
				"Variables": map[string]any{
					"PINS_ENABLED":          "false",
					"POSTING_ENABLED":       "true",
					"SPAM_CHECK_PROVIDER":   "none",
					"ALERTS_TOPIC_ARN":      assertions.Match_AnyValue(),
					"SES_CONFIGURATION_SET": assertions.Match_AnyValue(),
				},
			},
		})

		policies := template.FindResources(jsii.String("AWS::IAM::Policy"), nil)
		for id, raw := range *policies {
			b, err := json.Marshal(raw)
			if err != nil {
				t.Fatalf("marshal policy %s: %v", id, err)
			}
			if strings.Contains(string(b), "bedrock:InvokeModel") {
				t.Fatalf("default stack should not grant bedrock:InvokeModel (policy %s)", id)
			}
		}
	})

	t.Run("report alert IAM publish policy", func(t *testing.T) {
		template.HasResourceProperties(jsii.String("AWS::IAM::Policy"), map[string]any{
			"PolicyDocument": map[string]any{
				"Statement": assertions.Match_ArrayWith(&[]any{
					assertions.Match_ObjectLike(&map[string]any{
						"Effect": "Allow",
						"Action": "sns:Publish",
					}),
				}),
			},
		})
	})

	t.Run("ApiFunction can delete media objects", func(t *testing.T) {
		template.HasResourceProperties(jsii.String("AWS::IAM::Policy"), map[string]any{
			"PolicyDocument": map[string]any{
				"Statement": assertions.Match_ArrayWith(&[]any{
					assertions.Match_ObjectLike(&map[string]any{
						"Effect": "Allow",
						"Action": "s3:DeleteObject*",
						"Resource": map[string]any{
							"Fn::Join": []any{
								"",
								assertions.Match_ArrayWith(&[]any{"/media/*"}),
							},
						},
					}),
				}),
			},
		})
	})

	t.Run("AppTable retains data and enables PITR", func(t *testing.T) {
		template.HasResource(jsii.String("AWS::DynamoDB::Table"), map[string]any{
			"DeletionPolicy":      "Retain",
			"UpdateReplacePolicy": "Retain",
			"Properties": map[string]any{
				"PointInTimeRecoverySpecification": map[string]any{
					"PointInTimeRecoveryEnabled": true,
				},
			},
		})
	})

	t.Run("UploadsBucket expires media objects by retention tag and 180d cap", func(t *testing.T) {
		template.HasResourceProperties(jsii.String("AWS::S3::Bucket"), map[string]any{
			"LifecycleConfiguration": map[string]any{
				"Rules": assertions.Match_ArrayWith(&[]any{
					assertions.Match_ObjectLike(&map[string]any{
						"Id":               "ExpireMedia14d",
						"Prefix":           "media/",
						"ExpirationInDays": 14,
						"Status":           "Enabled",
						"TagFilters": []any{
							map[string]any{"Key": "retention", "Value": "14d"},
						},
					}),
					assertions.Match_ObjectLike(&map[string]any{
						"Id":               "ExpireMedia60d",
						"Prefix":           "media/",
						"ExpirationInDays": 60,
						"Status":           "Enabled",
						"TagFilters": []any{
							map[string]any{"Key": "retention", "Value": "60d"},
						},
					}),
					assertions.Match_ObjectLike(&map[string]any{
						"Id":               "ExpireMediaMax180d",
						"Prefix":           "media/",
						"ExpirationInDays": 180,
						"Status":           "Enabled",
					}),
				}),
			},
		})
	})

	t.Run("ApiFunction can tag media objects", func(t *testing.T) {
		template.HasResourceProperties(jsii.String("AWS::IAM::Policy"), map[string]any{
			"PolicyDocument": map[string]any{
				"Statement": assertions.Match_ArrayWith(&[]any{
					assertions.Match_ObjectLike(&map[string]any{
						"Effect": "Allow",
						"Action": assertions.Match_ArrayWith(&[]any{"s3:PutObjectTagging"}),
						"Resource": map[string]any{
							"Fn::Join": []any{
								"",
								assertions.Match_ArrayWith(&[]any{"/media/*"}),
							},
						},
					}),
				}),
			},
		})
	})

	t.Run("CloudFront security headers policies attached to all behaviors", func(t *testing.T) {
		template.ResourceCountIs(jsii.String("AWS::CloudFront::ResponseHeadersPolicy"), jsii.Number(5))

		commonSecurity := func(referrerPolicy string, csp any) map[string]any {
			return map[string]any{
				"ContentSecurityPolicy": map[string]any{
					"ContentSecurityPolicy": csp,
					"Override":              true,
				},
				"ContentTypeOptions": map[string]any{
					"Override": true,
				},
				"FrameOptions": map[string]any{
					"FrameOption": "DENY",
					"Override":    true,
				},
				"ReferrerPolicy": map[string]any{
					"ReferrerPolicy": referrerPolicy,
					"Override":       true,
				},
				"StrictTransportSecurity": map[string]any{
					"AccessControlMaxAgeSec": 31536000,
					"IncludeSubdomains":      true,
					"Override":               true,
				},
			}
		}

		siteCSP := map[string]any{
			"Fn::Join": []any{
				"",
				assertions.Match_ArrayWith(&[]any{
					"default-src 'self'; script-src 'self'; style-src 'self' https://fonts.googleapis.com; font-src 'self' https://fonts.gstatic.com; img-src 'self' blob:; connect-src 'self' https://",
					"; object-src 'none'; base-uri 'self'; frame-ancestors 'none'; form-action 'self'; upgrade-insecure-requests",
				}),
			},
		}
		noIndexCustomHeaders := map[string]any{
			"Items": []any{
				map[string]any{
					"Header":   "X-Robots-Tag",
					"Value":    "noindex, nofollow",
					"Override": true,
				},
			},
		}

		// Site (/*) policy
		template.HasResourceProperties(jsii.String("AWS::CloudFront::ResponseHeadersPolicy"), map[string]any{
			"ResponseHeadersPolicyConfig": map[string]any{
				"SecurityHeadersConfig": commonSecurity("strict-origin-when-cross-origin", siteCSP),
				"CustomHeadersConfig":   assertions.Match_Absent(),
			},
		})

		// Site noindex policy
		template.HasResourceProperties(jsii.String("AWS::CloudFront::ResponseHeadersPolicy"), map[string]any{
			"ResponseHeadersPolicyConfig": map[string]any{
				"SecurityHeadersConfig": commonSecurity("strict-origin-when-cross-origin", siteCSP),
				"CustomHeadersConfig":   noIndexCustomHeaders,
			},
		})

		// Media (/media/*) policy
		template.HasResourceProperties(jsii.String("AWS::CloudFront::ResponseHeadersPolicy"), map[string]any{
			"ResponseHeadersPolicyConfig": map[string]any{
				"SecurityHeadersConfig": commonSecurity("no-referrer", "default-src 'none'; sandbox"),
			},
		})

		// API (/api/*) policy
		template.HasResourceProperties(jsii.String("AWS::CloudFront::ResponseHeadersPolicy"), map[string]any{
			"ResponseHeadersPolicyConfig": map[string]any{
				"SecurityHeadersConfig": commonSecurity("no-referrer", "default-src 'none'; frame-ancestors 'none'"),
				"CustomHeadersConfig":   noIndexCustomHeaders,
			},
		})

		// Sitemap (/sitemap.xml) policy (no X-Robots-Tag)
		template.HasResourceProperties(jsii.String("AWS::CloudFront::ResponseHeadersPolicy"), map[string]any{
			"ResponseHeadersPolicyConfig": map[string]any{
				"SecurityHeadersConfig": commonSecurity("no-referrer", "default-src 'none'; frame-ancestors 'none'"),
				"CustomHeadersConfig":   assertions.Match_Absent(),
			},
		})

		// Distribution attaches policies to /*, /media/*, and /api/*
		template.HasResourceProperties(jsii.String("AWS::CloudFront::Distribution"), map[string]any{
			"DistributionConfig": map[string]any{
				"DefaultCacheBehavior": map[string]any{
					"ResponseHeadersPolicyId": assertions.Match_AnyValue(),
				},
				"CacheBehaviors": assertions.Match_ArrayWith(&[]any{
					assertions.Match_ObjectLike(&map[string]any{
						"PathPattern":             "/media/*",
						"ResponseHeadersPolicyId": assertions.Match_AnyValue(),
					}),
					assertions.Match_ObjectLike(&map[string]any{
						"PathPattern":             "/api/*",
						"ResponseHeadersPolicyId": assertions.Match_AnyValue(),
					}),
				}),
			},
		})
	})

	t.Run("CloudFront noindex policy attached to non-public SPA routes", func(t *testing.T) {
		var siteNoIndexPolicyID string
		policies := template.FindResources(jsii.String("AWS::CloudFront::ResponseHeadersPolicy"), nil)
		for logicalID := range *policies {
			if strings.HasPrefix(logicalID, "SiteNoIndexResponseHeadersPolicy") {
				siteNoIndexPolicyID = logicalID
				break
			}
		}
		if siteNoIndexPolicyID == "" {
			t.Fatal("expected SiteNoIndexResponseHeadersPolicy resource")
		}

		var expectedBehaviors []any
		for _, path := range []string{"/report/*", "/manage/*", "/pay", "/pay/*", "/post", "/post/*"} {
			expectedBehaviors = append(expectedBehaviors, assertions.Match_ObjectLike(&map[string]any{
				"PathPattern":          path,
				"ViewerProtocolPolicy": "redirect-to-https",
				"ResponseHeadersPolicyId": map[string]any{
					"Ref": siteNoIndexPolicyID,
				},
				"FunctionAssociations": assertions.Match_ArrayWith(&[]any{
					assertions.Match_ObjectLike(&map[string]any{
						"EventType":   "viewer-request",
						"FunctionARN": assertions.Match_AnyValue(),
					}),
				}),
			}))
		}

		template.HasResourceProperties(jsii.String("AWS::CloudFront::Distribution"), map[string]any{
			"DistributionConfig": map[string]any{
				"CacheBehaviors": assertions.Match_ArrayWith(&expectedBehaviors),
			},
		})
	})

	t.Run("CloudFront caches sitemap.xml against API Gateway origin", func(t *testing.T) {
		template.HasResourceProperties(jsii.String("AWS::ApiGatewayV2::Route"), map[string]any{
			"RouteKey": "GET /sitemap.xml",
		})

		template.HasResourceProperties(jsii.String("AWS::CloudFront::CachePolicy"), map[string]any{
			"CachePolicyConfig": map[string]any{
				"MinTTL":     0,
				"DefaultTTL": 900,
				"MaxTTL":     3600,
				"ParametersInCacheKeyAndForwardedToOrigin": map[string]any{
					"CookiesConfig": map[string]any{
						"CookieBehavior": "none",
					},
					"HeadersConfig": map[string]any{
						"HeaderBehavior": "none",
					},
					"QueryStringsConfig": map[string]any{
						"QueryStringBehavior": "none",
					},
					"EnableAcceptEncodingGzip":   true,
					"EnableAcceptEncodingBrotli": true,
				},
			},
		})

		var sitemapCachePolicyID string
		cachePolicies := template.FindResources(jsii.String("AWS::CloudFront::CachePolicy"), nil)
		for logicalID := range *cachePolicies {
			if strings.HasPrefix(logicalID, "SitemapCachePolicy") {
				sitemapCachePolicyID = logicalID
				break
			}
		}
		if sitemapCachePolicyID == "" {
			t.Fatal("expected SitemapCachePolicy resource")
		}

		var sitemapHeadersPolicyID string
		headerPolicies := template.FindResources(jsii.String("AWS::CloudFront::ResponseHeadersPolicy"), nil)
		for logicalID := range *headerPolicies {
			if strings.HasPrefix(logicalID, "SitemapResponseHeadersPolicy") {
				sitemapHeadersPolicyID = logicalID
				break
			}
		}
		if sitemapHeadersPolicyID == "" {
			t.Fatal("expected SitemapResponseHeadersPolicy resource")
		}

		template.HasResourceProperties(jsii.String("AWS::CloudFront::Distribution"), map[string]any{
			"DistributionConfig": map[string]any{
				"CacheBehaviors": assertions.Match_ArrayWith(&[]any{
					assertions.Match_ObjectLike(&map[string]any{
						"PathPattern":          "/sitemap.xml",
						"AllowedMethods":       []any{"GET", "HEAD"},
						"ViewerProtocolPolicy": "redirect-to-https",
						"CachePolicyId": map[string]any{
							"Ref": sitemapCachePolicyID,
						},
						"ResponseHeadersPolicyId": map[string]any{
							"Ref": sitemapHeadersPolicyID,
						},
					}),
				}),
			},
		})
	})

	t.Run("mail relay omitted when domain unset", func(t *testing.T) {
		template.ResourceCountIs(jsii.String("AWS::SES::ReceiptRuleSet"), jsii.Number(0))
		template.ResourceCountIs(jsii.String("AWS::SES::ReceiptRule"), jsii.Number(0))
	})

	t.Run("SES configuration set and event destination", func(t *testing.T) {
		template.ResourceCountIs(jsii.String("AWS::SES::ConfigurationSet"), jsii.Number(1))
		template.HasResourceProperties(jsii.String("AWS::SES::ConfigurationSet"), map[string]any{
			"ReputationOptions": map[string]any{
				"ReputationMetricsEnabled": true,
			},
			"SuppressionOptions": map[string]any{
				"SuppressedReasons": []any{"BOUNCE", "COMPLAINT"},
			},
		})

		template.ResourceCountIs(jsii.String("AWS::SES::ConfigurationSetEventDestination"), jsii.Number(1))
		template.HasResourceProperties(jsii.String("AWS::SES::ConfigurationSetEventDestination"), map[string]any{
			"ConfigurationSetName": assertions.Match_AnyValue(),
			"EventDestination": map[string]any{
				"Enabled":            true,
				"MatchingEventTypes": []any{"bounce", "complaint", "reject"},
				"SnsDestination": map[string]any{
					"TopicARN": assertions.Match_AnyValue(),
				},
			},
		})

		template.HasResourceProperties(jsii.String("AWS::SNS::TopicPolicy"), map[string]any{
			"PolicyDocument": map[string]any{
				"Statement": assertions.Match_ArrayWith(&[]any{
					assertions.Match_ObjectLike(&map[string]any{
						"Sid":    "AWSSESSNSPublishingPermissions",
						"Effect": "Allow",
						"Action": "sns:Publish",
						"Principal": map[string]any{
							"Service": "ses.amazonaws.com",
						},
						"Condition": map[string]any{
							"StringEquals": map[string]any{
								"aws:SourceAccount": assertions.Match_AnyValue(),
							},
							"ArnLike": map[string]any{
								"aws:SourceArn": assertions.Match_AnyValue(),
							},
						},
					}),
				}),
			},
		})

		template.HasOutput(jsii.String("MailConfigurationSetName"), map[string]any{
			"Value": assertions.Match_AnyValue(),
		})
	})
}

func TestObservabilityAndOverrides(t *testing.T) {
	cfg := defaultTestConfig(t)
	cfg.AlertEmail = "alerts@example.com"
	cfg.MonthlyBudgetUSD = 15
	cfg.PinsEnabled = true
	cfg.PostingEnabled = false

	template := synthTestTemplate(t, cfg)

	template.HasResourceProperties(jsii.String("AWS::SNS::Subscription"), map[string]any{
		"Protocol": "email",
		"Endpoint": "alerts@example.com",
	})
	template.HasResourceProperties(jsii.String("AWS::SNS::TopicPolicy"), map[string]any{
		"PolicyDocument": map[string]any{
			"Statement": assertions.Match_ArrayWith(&[]any{
				assertions.Match_ObjectLike(&map[string]any{
					"Sid":    "AWSBudgetsSNSPublishingPermissions",
					"Effect": "Allow",
					"Action": "sns:Publish",
					"Principal": map[string]any{
						"Service": "budgets.amazonaws.com",
					},
				}),
			}),
		},
	})
	template.HasResourceProperties(jsii.String("AWS::Budgets::Budget"), map[string]any{
		"Budget": map[string]any{
			"BudgetLimit": map[string]any{
				"Amount": 15,
				"Unit":   "USD",
			},
		},
	})
	template.HasResourceProperties(jsii.String("AWS::Lambda::Function"), map[string]any{
		"Environment": map[string]any{
			"Variables": map[string]any{
				"PINS_ENABLED":    "true",
				"POSTING_ENABLED": "false",
			},
		},
	})
}

func TestCustomDomainAndRedirect(t *testing.T) {
	certArn := "arn:aws:acm:us-east-1:123456789012:certificate/test-cert"
	cfg := defaultTestConfig(t)
	cfg.SiteDomain = "example.com"
	cfg.SiteCertificateARN = certArn

	template := synthTestTemplate(t, cfg)

	template.HasResourceProperties(jsii.String("AWS::CloudFront::Distribution"), map[string]any{
		"DistributionConfig": map[string]any{
			"Aliases": []any{"example.com", "www.example.com"},
			"ViewerCertificate": map[string]any{
				"AcmCertificateArn":      certArn,
				"MinimumProtocolVersion": "TLSv1.2_2021",
			},
		},
	})

	template.HasResourceProperties(jsii.String("AWS::Lambda::Function"), map[string]any{
		"Environment": map[string]any{
			"Variables": map[string]any{
				"SITE_URL": "https://example.com",
			},
		},
	})

	template.HasOutput(jsii.String("SiteUrl"), map[string]any{
		"Value": "https://example.com",
	})

	fns := template.FindResources(jsii.String("AWS::CloudFront::Function"), nil)
	if len(*fns) != 1 {
		t.Fatalf("expected 1 CloudFront Function, got %d", len(*fns))
	}
	for _, raw := range *fns {
		props, ok := (*raw)["Properties"].(map[string]any)
		if !ok {
			t.Fatalf("expected Properties map, got %T", (*raw)["Properties"])
		}
		code, ok := props["FunctionCode"].(string)
		if !ok {
			t.Fatalf("expected FunctionCode string, got %T", props["FunctionCode"])
		}
		if !strings.Contains(code, `var canonical = "example.com";`) || !strings.Contains(code, "statusCode: 301") {
			t.Fatalf("expected canonical redirect in FunctionCode, got:\n%s", code)
		}
	}
}

func TestSesDomainIdentityPolicy(t *testing.T) {
	cfg := defaultTestConfig(t)
	cfg.SESFromEmail = "noreply@example.com"

	template := synthTestTemplate(t, cfg)

	template.HasResourceProperties(jsii.String("AWS::Lambda::Function"), map[string]any{
		"Environment": map[string]any{
			"Variables": map[string]any{
				"SES_FROM_EMAIL": "noreply@example.com",
			},
		},
	})

	template.HasResourceProperties(jsii.String("AWS::IAM::Policy"), map[string]any{
		"PolicyDocument": map[string]any{
			"Statement": assertions.Match_ArrayWith(&[]any{
				assertions.Match_ObjectLike(&map[string]any{
					"Effect": "Allow",
					"Action": "ses:SendEmail",
					"Resource": []any{
						map[string]any{
							"Fn::Join": []any{
								"",
								assertions.Match_ArrayWith(&[]any{":identity/noreply@example.com"}),
							},
						},
						map[string]any{
							"Fn::Join": []any{
								"",
								assertions.Match_ArrayWith(&[]any{":identity/example.com"}),
							},
						},
						map[string]any{
							"Fn::Join": []any{
								"",
								assertions.Match_ArrayWith(&[]any{":configuration-set/"}),
							},
						},
					},
					"Condition": map[string]any{
						"StringEquals": map[string]any{
							"ses:FromAddress": "noreply@example.com",
						},
					},
				}),
			}),
		},
	})
}

func TestMailRelayResourcesWhenDomainSet(t *testing.T) {
	cfg := defaultTestConfig(t)
	cfg.SESFromEmail = "noreply@example.com"
	cfg.MailRelayDomain = "reply.example.com"
	cfg.MailOverrideTo = "dev@example.com"

	template := synthTestTemplate(t, cfg)

	// ApiFunction gets MAIL_RELAY_DOMAIN and MAIL_OVERRIDE_TO
	template.HasResourceProperties(jsii.String("AWS::Lambda::Function"), map[string]any{
		"Environment": map[string]any{
			"Variables": map[string]any{
				"MAIL_RELAY_DOMAIN":     "reply.example.com",
				"MAIL_OVERRIDE_TO":      "dev@example.com",
				"ALERTS_TOPIC_ARN":      assertions.Match_AnyValue(),
				"SES_CONFIGURATION_SET": assertions.Match_AnyValue(),
			},
		},
	})

	// MailRelayFunction gets inbound bucket, prefix, SES, relay domain, and override
	template.HasResourceProperties(jsii.String("AWS::Lambda::Function"), map[string]any{
		"Environment": map[string]any{
			"Variables": map[string]any{
				"TABLE_NAME":            assertions.Match_AnyValue(),
				"INBOUND_MAIL_BUCKET":   assertions.Match_AnyValue(),
				"INBOUND_MAIL_PREFIX":   "inbound/",
				"SES_FROM_EMAIL":        "noreply@example.com",
				"SES_CONFIGURATION_SET": assertions.Match_AnyValue(),
				"MAIL_RELAY_DOMAIN":     "reply.example.com",
				"MAIL_OVERRIDE_TO":      "dev@example.com",
			},
		},
	})

	// InboundMailBucket has 1-day lifecycle rule on inbound/
	template.HasResourceProperties(jsii.String("AWS::S3::Bucket"), map[string]any{
		"LifecycleConfiguration": map[string]any{
			"Rules": assertions.Match_ArrayWith(&[]any{
				assertions.Match_ObjectLike(&map[string]any{
					"Prefix":           "inbound/",
					"ExpirationInDays": 1,
					"Status":           "Enabled",
				}),
			}),
		},
	})

	// SES ReceiptRuleSet + ReceiptRule (S3 -> Lambda)
	template.ResourceCountIs(jsii.String("AWS::SES::ReceiptRuleSet"), jsii.Number(1))
	template.HasResourceProperties(jsii.String("AWS::SES::ReceiptRuleSet"), map[string]any{
		"RuleSetName": "pyeonhee-mail-relay",
	})
	template.ResourceCountIs(jsii.String("AWS::SES::ReceiptRule"), jsii.Number(1))
	template.HasResourceProperties(jsii.String("AWS::SES::ReceiptRule"), map[string]any{
		"Rule": map[string]any{
			"Enabled":     true,
			"ScanEnabled": true,
			"Recipients":  []any{"reply.example.com"},
			"Actions": []any{
				map[string]any{
					"S3Action": map[string]any{
						"BucketName":      assertions.Match_AnyValue(),
						"ObjectKeyPrefix": "inbound/",
					},
				},
				map[string]any{
					"LambdaAction": map[string]any{
						"FunctionArn":    assertions.Match_AnyValue(),
						"InvocationType": "Event",
					},
				},
			},
		},
	})

	// Stack output for one-time rule set activation
	template.HasOutput(jsii.String("MailRelayRuleSetName"), map[string]any{
		"Value": assertions.Match_AnyValue(),
	})
}

func TestSpaRewriteCodeWithoutCanonicalHost(t *testing.T) {
	t.Parallel()
	code := spaRewriteCode("")
	if !strings.Contains(code, "request.uri = '/index.html';") {
		t.Errorf("expected SPA rewrite to /index.html, got:\n%s", code)
	}
	if strings.Contains(code, "statusCode: 301") || strings.Contains(code, "var canonical") {
		t.Errorf("expected no canonical redirect when host is empty, got:\n%s", code)
	}
}

func TestBedrockSpamCheckPolicy(t *testing.T) {
	t.Run("global cross-region inference profile grants 3-part zero-wildcard policy", func(t *testing.T) {
		cfg := defaultTestConfig(t)
		cfg.SpamCheckProvider = "bedrock"
		cfg.SpamCheckTimeoutMS = 6000

		template := synthTestTemplate(t, cfg)

		template.HasResourceProperties(jsii.String("AWS::Lambda::Function"), map[string]any{
			"Environment": map[string]any{
				"Variables": map[string]any{
					"SPAM_CHECK_PROVIDER":   "bedrock",
					"SPAM_CHECK_MODEL_ID":   "global.amazon.nova-2-lite-v1:0",
					"SPAM_CHECK_TIMEOUT_MS": "6000",
				},
			},
		})

		template.HasResourceProperties(jsii.String("AWS::IAM::Policy"), map[string]any{
			"PolicyDocument": map[string]any{
				"Statement": assertions.Match_ArrayWith(&[]any{
					assertions.Match_ObjectLike(&map[string]any{
						"Effect": "Allow",
						"Action": "bedrock:InvokeModel",
						"Resource": map[string]any{
							"Fn::Join": []any{
								"",
								assertions.Match_ArrayWith(&[]any{":inference-profile/global.amazon.nova-2-lite-v1:0"}),
							},
						},
						"Condition": map[string]any{
							"StringEquals": map[string]any{
								"aws:RequestedRegion": assertions.Match_AnyValue(),
							},
						},
					}),
					assertions.Match_ObjectLike(&map[string]any{
						"Effect": "Allow",
						"Action": "bedrock:InvokeModel",
						"Resource": map[string]any{
							"Fn::Join": []any{
								"",
								assertions.Match_ArrayWith(&[]any{"::foundation-model/amazon.nova-2-lite-v1:0"}),
							},
						},
						"Condition": map[string]any{
							"StringEquals": map[string]any{
								"aws:RequestedRegion":         assertions.Match_AnyValue(),
								"bedrock:InferenceProfileArn": assertions.Match_AnyValue(),
							},
						},
					}),
					assertions.Match_ObjectLike(&map[string]any{
						"Effect": "Allow",
						"Action": "bedrock:InvokeModel",
						"Resource": map[string]any{
							"Fn::Join": []any{
								"",
								assertions.Match_ArrayWith(&[]any{":bedrock:::foundation-model/amazon.nova-2-lite-v1:0"}),
							},
						},
						"Condition": map[string]any{
							"StringEquals": map[string]any{
								"aws:RequestedRegion":         "unspecified",
								"bedrock:InferenceProfileArn": assertions.Match_AnyValue(),
							},
						},
					}),
				}),
			},
		})
	})

	t.Run("direct model ID grants single regional foundation-model policy", func(t *testing.T) {
		cfg := defaultTestConfig(t)
		cfg.SpamCheckProvider = "bedrock"
		cfg.SpamCheckModelID = "amazon.nova-lite-v1:0"

		template := synthTestTemplate(t, cfg)

		template.HasResourceProperties(jsii.String("AWS::IAM::Policy"), map[string]any{
			"PolicyDocument": map[string]any{
				"Statement": assertions.Match_ArrayWith(&[]any{
					assertions.Match_ObjectLike(&map[string]any{
						"Effect": "Allow",
						"Action": "bedrock:InvokeModel",
						"Resource": map[string]any{
							"Fn::Join": []any{
								"",
								assertions.Match_ArrayWith(&[]any{"::foundation-model/amazon.nova-lite-v1:0"}),
							},
						},
					}),
				}),
			},
		})
	})
}

func TestCDKNag(t *testing.T) {
	cfg := defaultTestConfig(t)
	cfg.SiteDomain = "example.com"
	cfg.SiteCertificateARN = "arn:aws:acm:us-east-1:123456789012:certificate/test-cert"
	cfg.AlertEmail = "alerts@example.com"
	cfg.SESFromEmail = "noreply@example.com"
	cfg.MailRelayDomain = "reply.example.com"
	cfg.SpamCheckProvider = "bedrock"

	app := awscdk.NewApp(nil)
	stack := NewInfraStack(app, "TestStack", &InfraStackProps{
		Config: cfg,
	})
	awscdk.Validations_Of(app).AddPlugins(cdknag.NewAwsSolutionsChecks(app, &cdknag.NagPackProps{
		Verbose: jsii.Bool(true),
	}))

	awscdk.Validations_Of(stack).Acknowledge(
		// Intentionally skipped for this public, low-traffic classifieds stack.
		&awscdk.Acknowledgment{
			Id:     jsii.String("AwsSolutions-S1"),
			Reason: jsii.String("S3 server access logging omitted for a small site; buckets are private behind CloudFront OAC or presigned URLs."),
		},
		&awscdk.Acknowledgment{
			Id:     jsii.String("AwsSolutions-IAM4"),
			Reason: jsii.String("Lambdas use standard AWSLambdaBasicExecutionRole for CloudWatch Logs."),
		},
		&awscdk.Acknowledgment{
			Id:     jsii.String("AwsSolutions-IAM5"),
			Reason: jsii.String("Wildcards come from CDK Grant* helpers on scoped prefixes (tmp/*, media/*, inbound/*) and CDK BucketDeployment."),
		},
		&awscdk.Acknowledgment{
			Id:     jsii.String("AwsSolutions-L1"),
			Reason: jsii.String("Custom::CDKBucketDeployment Lambda runtime is managed internally by aws-cdk-lib."),
		},
		&awscdk.Acknowledgment{
			Id:     jsii.String("AwsSolutions-APIG4"),
			Reason: jsii.String("Public classifieds API without user accounts; writes are protected by bot-check, manage tokens, and API throttling."),
		},
		&awscdk.Acknowledgment{
			Id:     jsii.String("AwsSolutions-CFR1"),
			Reason: jsii.String("Site is intentionally accessible worldwide."),
		},
		&awscdk.Acknowledgment{
			Id:     jsii.String("AwsSolutions-CFR2"),
			Reason: jsii.String("AWS WAF omitted to avoid fixed monthly cost; API Gateway per-route throttling is configured."),
		},
		&awscdk.Acknowledgment{
			Id:     jsii.String("AwsSolutions-CFR3"),
			Reason: jsii.String("CloudFront standard access logging omitted for a small site."),
		},
	)

	app.Synth(nil)

	reportPath := filepath.Join(*app.Outdir(), "validation-report.json")
	data, err := os.ReadFile(reportPath)
	if errors.Is(err, os.ErrNotExist) {
		return
	}
	if err != nil {
		t.Fatalf("read cdk-nag validation report: %v", err)
	}

	var report struct {
		PluginReports []struct {
			PluginName string `json:"pluginName"`
			Violations []struct {
				RuleName            string `json:"ruleName"`
				Severity            string `json:"severity"`
				ViolatingConstructs []struct {
					ConstructPath string `json:"constructPath"`
				} `json:"violatingConstructs"`
			} `json:"violations"`
		} `json:"pluginReports"`
	}
	if err := json.Unmarshal(data, &report); err != nil {
		t.Fatalf("parse cdk-nag validation report: %v", err)
	}

	var failures []string
	for _, pr := range report.PluginReports {
		for _, v := range pr.Violations {
			for _, c := range v.ViolatingConstructs {
				failures = append(failures, pr.PluginName+": ["+v.Severity+"] "+v.RuleName+" at "+c.ConstructPath)
			}
		}
	}
	if len(failures) > 0 {
		t.Fatalf("unacknowledged cdk-nag violations:\n%s", strings.Join(failures, "\n"))
	}
}
