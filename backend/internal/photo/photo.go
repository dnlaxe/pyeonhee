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
	awsconfig "github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/aws/aws-sdk-go-v2/service/s3/types"
)

const (
	MediaPrefix          = "media/"
	TmpPrefix            = "tmp/"
	MaxBytes             = 2 << 20
	DefaultPresignExpiry = 5 * time.Minute
)

var (
	ErrBadPhoto      = errors.New("bad photo")
	ErrInvalidConfig = errors.New("invalid config")

	contentTypeExt = map[string]string{
		"image/jpeg": "jpg",
		"image/png":  "png",
		"image/webp": "webp",
	}
)

type Spec struct {
	ContentType   string `json:"contentType"`
	ContentLength int64  `json:"contentLength"`
}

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

type Upload struct {
	Key       string `json:"key"`
	UploadURL string `json:"uploadUrl"`
}

type ObjectClient interface {
	HeadObject(ctx context.Context, params *s3.HeadObjectInput, optFns ...func(*s3.Options)) (*s3.HeadObjectOutput, error)
	CopyObject(ctx context.Context, params *s3.CopyObjectInput, optFns ...func(*s3.Options)) (*s3.CopyObjectOutput, error)
}

type PresignClient interface {
	PresignPutObject(ctx context.Context, params *s3.PutObjectInput, optFns ...func(*s3.PresignOptions)) (*v4.PresignedHTTPRequest, error)
}

type Config struct {
	Client        ObjectClient
	Presigner     PresignClient
	Bucket        string
	PresignExpiry time.Duration
}

type Store struct {
	client        ObjectClient
	presigner     PresignClient
	bucket        string
	presignExpiry time.Duration
}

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

func NewFromAWS(ctx context.Context, bucket string) (*Store, error) {
	cfg, err := awsconfig.LoadDefaultConfig(ctx)
	if err != nil {
		return nil, fmt.Errorf("load aws config: %w", err)
	}
	client := s3.NewFromConfig(cfg, func(o *s3.Options) {
		o.RequestChecksumCalculation = aws.RequestChecksumCalculationWhenRequired
		o.ResponseChecksumValidation = aws.ResponseChecksumValidationWhenRequired
	})
	return New(Config{
		Client:    client,
		Presigner: s3.NewPresignClient(client),
		Bucket:    bucket,
	})
}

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
