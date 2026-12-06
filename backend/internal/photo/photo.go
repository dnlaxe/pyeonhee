/*
Package photo manages listing image uploads backed by AWS S3.

Uploads follow a two-step lifecycle: [Store.PresignUpload] mints a presigned
PUT URL under [TmpPrefix], [Store.CheckUpload] verifies the uploaded object's
content type and size, and [Store.Promote] copies it under [MediaPrefix].
Construct a [*Store] with [New] or [NewFromAWSConfig].
*/
package photo

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	v4 "github.com/aws/aws-sdk-go-v2/aws/signer/v4"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/aws/aws-sdk-go-v2/service/s3/types"
)

// Key prefixes, size limits, and default presign TTL applied by [Store].
const (
	MediaPrefix          = "media/"
	TmpPrefix            = "tmp/"
	MaxBytes             = 2 << 20
	DefaultPresignExpiry = 5 * time.Minute
)

// Sentinel errors returned by [New] and [Store] operations.
var (
	ErrBadPhoto      = errors.New("bad photo")
	ErrInvalidConfig = errors.New("invalid config")

	contentTypeExt = map[string]string{
		"image/jpeg": "jpg",
		"image/png":  "png",
		"image/webp": "webp",
	}
)

// Spec describes a client-requested photo upload before presigning.
type Spec struct {
	ContentType   string `json:"contentType"`
	ContentLength int64  `json:"contentLength"`
}

// Validate checks ContentType and ContentLength against supported image types
// and [MaxBytes]. On success it returns the canonical file extension and an
// empty message; on failure it returns a user-facing validation message.
func (s Spec) Validate() (string, string) {
	ext, ok := contentTypeExt[s.ContentType]
	if !ok {
		return "", "Use a JPEG, PNG, or WebP image."
	}
	if s.ContentLength < 1 || s.ContentLength > MaxBytes {
		return "", "Use a photo smaller than 2 MB."
	}
	return ext, ""
}

// Upload pairs a final media key with its temporary presigned PUT URL.
type Upload struct {
	Key       string `json:"key"`
	UploadURL string `json:"uploadUrl"`
}

// ObjectClient is the minimal AWS S3 object API required by [Store].
type ObjectClient interface {
	HeadObject(ctx context.Context, params *s3.HeadObjectInput, optFns ...func(*s3.Options)) (*s3.HeadObjectOutput, error)
	CopyObject(ctx context.Context, params *s3.CopyObjectInput, optFns ...func(*s3.Options)) (*s3.CopyObjectOutput, error)
}

// PresignClient is the minimal AWS S3 presigning API required by [Store].
type PresignClient interface {
	PresignPutObject(ctx context.Context, params *s3.PutObjectInput, optFns ...func(*s3.PresignOptions)) (*v4.PresignedHTTPRequest, error)
}

// Config configures [New]. A zero-value Config is invalid; Client, Presigner,
// and Bucket are required.
type Config struct {
	// Required: S3 client used for HeadObject and CopyObject.
	Client ObjectClient

	// Required: S3 presigner used for PUT upload URLs.
	Presigner PresignClient

	// Required: target S3 bucket name.
	Bucket string

	// Optional: presigned PUT lifetime; defaults to [DefaultPresignExpiry].
	PresignExpiry time.Duration
}

// Store presigns, validates, and promotes listing photos in S3.
type Store struct {
	client        ObjectClient
	presigner     PresignClient
	bucket        string
	presignExpiry time.Duration
}

// New validates cfg, applies [DefaultPresignExpiry] when cfg.PresignExpiry is
// zero, and returns a concrete [*Store]. Returns [ErrInvalidConfig] on invalid
// input.
func New(cfg Config) (*Store, error) {
	if cfg.Client == nil {
		return nil, fmt.Errorf("%w: client is required", ErrInvalidConfig)
	}
	if cfg.Presigner == nil {
		return nil, fmt.Errorf("%w: presigner is required", ErrInvalidConfig)
	}
	bucket := strings.TrimSpace(cfg.Bucket)
	if bucket == "" {
		return nil, fmt.Errorf("%w: bucket is required", ErrInvalidConfig)
	}
	if cfg.PresignExpiry < 0 {
		return nil, fmt.Errorf("%w: presign expiry must be non-negative", ErrInvalidConfig)
	}
	expiry := cfg.PresignExpiry
	if expiry == 0 {
		expiry = DefaultPresignExpiry
	}
	return &Store{
		client:        cfg.Client,
		presigner:     cfg.Presigner,
		bucket:        bucket,
		presignExpiry: expiry,
	}, nil
}

// NewFromAWSConfig builds a [*Store] from an already-loaded AWS SDK config,
// configuring S3 checksum options compatible with browser presigned PUT uploads.
func NewFromAWSConfig(awsCfg aws.Config, bucket string) (*Store, error) {
	client := s3.NewFromConfig(awsCfg, func(o *s3.Options) {
		o.RequestChecksumCalculation = aws.RequestChecksumCalculationWhenRequired
		o.ResponseChecksumValidation = aws.ResponseChecksumValidationWhenRequired
	})
	return New(Config{
		Client:    client,
		Presigner: s3.NewPresignClient(client),
		Bucket:    bucket,
	})
}

// PresignUpload validates spec and returns the final media key along with a
// presigned PUT [Upload] targeting [TmpPrefix]. Returns [ErrBadPhoto] on
// invalid specs and wraps S3 presigner errors with %w.
func (s *Store) PresignUpload(ctx context.Context, spec Spec) (string, Upload, error) {
	ext, msg := spec.Validate()
	if msg != "" {
		return "", Upload{}, ErrBadPhoto
	}
	name := rand.Text() + "." + ext
	tmpKey := TmpPrefix + name
	mediaKey := MediaPrefix + name

	out, err := s.presigner.PresignPutObject(ctx, &s3.PutObjectInput{
		Bucket:        new(s.bucket),
		Key:           new(tmpKey),
		ContentType:   new(spec.ContentType),
		ContentLength: new(spec.ContentLength),
	}, s3.WithPresignExpires(s.presignExpiry))
	if err != nil {
		return "", Upload{}, fmt.Errorf("presign photo upload: %w", err)
	}
	return mediaKey, Upload{Key: mediaKey, UploadURL: out.URL}, nil
}

// CheckUpload verifies that the temporary object for mediaKey exists in S3 and
// matches an allowed content type, extension, and size within [MaxBytes].
// Missing or invalid uploads return [ErrBadPhoto]; unexpected S3 errors wrap
// with %w.
func (s *Store) CheckUpload(ctx context.Context, mediaKey string) error {
	tmpKey, err := tmpKeyFor(mediaKey)
	if err != nil {
		return err
	}
	out, err := s.client.HeadObject(ctx, &s3.HeadObjectInput{
		Bucket: new(s.bucket),
		Key:    new(tmpKey),
	})
	if err != nil {
		if _, ok := errors.AsType[*types.NotFound](err); ok {
			return ErrBadPhoto
		}
		return fmt.Errorf("head uploaded photo: %w", err)
	}
	ext, ok := contentTypeExt[aws.ToString(out.ContentType)]
	if !ok || !strings.HasSuffix(tmpKey, "."+ext) {
		return ErrBadPhoto
	}
	n := aws.ToInt64(out.ContentLength)
	if n < 1 || n > MaxBytes {
		return ErrBadPhoto
	}
	return nil
}

// Promote copies the validated object for mediaKey from [TmpPrefix] to
// [MediaPrefix]. Invalid keys return [ErrBadPhoto]; S3 errors wrap with %w.
func (s *Store) Promote(ctx context.Context, mediaKey string) error {
	tmpKey, err := tmpKeyFor(mediaKey)
	if err != nil {
		return err
	}
	_, err = s.client.CopyObject(ctx, &s3.CopyObjectInput{
		Bucket:     new(s.bucket),
		CopySource: new(s.bucket + "/" + tmpKey),
		Key:        new(mediaKey),
	})
	if err != nil {
		return fmt.Errorf("promote photo: %w", err)
	}
	return nil
}

func tmpKeyFor(mediaKey string) (string, error) {
	rest, ok := strings.CutPrefix(mediaKey, MediaPrefix)
	if !ok || rest == "" || strings.Contains(rest, "/") || strings.Contains(rest, "..") {
		return "", ErrBadPhoto
	}
	return TmpPrefix + rest, nil
}
