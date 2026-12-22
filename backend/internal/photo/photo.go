package photo

import (
	"bytes"
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	v4 "github.com/aws/aws-sdk-go-v2/aws/signer/v4"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/aws/aws-sdk-go-v2/service/s3/types"
)

const (
	MediaPrefix          = "media/"
	TmpPrefix            = "tmp/"
	MaxBytes             = 2 << 20
	MaxDimension         = 6000
	MaxPixels            = 20_000_000
	DefaultPresignExpiry = 5 * time.Minute

	RetentionTagKey = "retention"
)

type Retention string

const (
	Retention14d  Retention = "14d"
	Retention60d  Retention = "60d"
	Retention180d Retention = "180d"
)

func (r Retention) valid() bool {
	switch r {
	case Retention14d, Retention60d, Retention180d:
		return true
	default:
		return false
	}
}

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
	UploadURL string `json:"uploadUrl"`
}

type ObjectClient interface {
	GetObject(ctx context.Context, params *s3.GetObjectInput, optFns ...func(*s3.Options)) (*s3.GetObjectOutput, error)
	PutObject(ctx context.Context, params *s3.PutObjectInput, optFns ...func(*s3.Options)) (*s3.PutObjectOutput, error)
	DeleteObject(ctx context.Context, params *s3.DeleteObjectInput, optFns ...func(*s3.Options)) (*s3.DeleteObjectOutput, error)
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
	return mediaKey, Upload{UploadURL: out.URL}, nil
}

func (s *Store) CheckUpload(ctx context.Context, mediaKey string) error {
	wantFormat, err := formatForKey(mediaKey)
	if err != nil {
		return err
	}
	raw, err := s.fetchTmpObject(ctx, mediaKey)
	if err != nil {
		return err
	}
	if _, err := validateAndDecode(raw, wantFormat); err != nil {
		return err
	}
	return nil
}

func (s *Store) Promote(ctx context.Context, mediaKey string, retention Retention) error {
	if !retention.valid() {
		return fmt.Errorf("%w: unsupported retention %q", ErrInvalidConfig, retention)
	}
	wantFormat, err := formatForKey(mediaKey)
	if err != nil {
		return err
	}
	raw, err := s.fetchTmpObject(ctx, mediaKey)
	if err != nil {
		return err
	}
	clean, contentType, err := sanitizeImage(raw, wantFormat)
	if err != nil {
		return err
	}
	_, err = s.client.PutObject(ctx, &s3.PutObjectInput{
		Bucket:        new(s.bucket),
		Key:           new(mediaKey),
		Body:          bytes.NewReader(clean),
		ContentType:   new(contentType),
		ContentLength: new(int64(len(clean))),
		Tagging:       new(RetentionTagKey + "=" + string(retention)),
	})
	if err != nil {
		return fmt.Errorf("promote photo: %w", err)
	}
	return nil
}

func (s *Store) Delete(ctx context.Context, mediaKey string) error {
	if _, err := tmpKeyFor(mediaKey); err != nil {
		return err
	}
	_, err := s.client.DeleteObject(ctx, &s3.DeleteObjectInput{
		Bucket: new(s.bucket),
		Key:    new(mediaKey),
	})
	if err != nil {
		return fmt.Errorf("delete photo: %w", err)
	}
	return nil
}

func (s *Store) fetchTmpObject(ctx context.Context, mediaKey string) ([]byte, error) {
	tmpKey, err := tmpKeyFor(mediaKey)
	if err != nil {
		return nil, err
	}
	out, err := s.client.GetObject(ctx, &s3.GetObjectInput{
		Bucket: new(s.bucket),
		Key:    new(tmpKey),
	})
	if err != nil {
		if _, ok := errors.AsType[*types.NoSuchKey](err); ok {
			return nil, ErrBadPhoto
		}
		if _, ok := errors.AsType[*types.NotFound](err); ok {
			return nil, ErrBadPhoto
		}
		return nil, fmt.Errorf("get uploaded photo: %w", err)
	}
	defer func() { _ = out.Body.Close() }()

	if out.ContentLength != nil && (*out.ContentLength < 1 || *out.ContentLength > MaxBytes) {
		return nil, ErrBadPhoto
	}
	data, err := io.ReadAll(io.LimitReader(out.Body, MaxBytes+1))
	if err != nil {
		return nil, fmt.Errorf("read uploaded photo: %w", err)
	}
	if len(data) < 1 || len(data) > MaxBytes {
		return nil, ErrBadPhoto
	}
	return data, nil
}

func tmpKeyFor(mediaKey string) (string, error) {
	rest, ok := strings.CutPrefix(mediaKey, MediaPrefix)
	if !ok || rest == "" || strings.Contains(rest, "/") || strings.Contains(rest, "..") {
		return "", ErrBadPhoto
	}
	return TmpPrefix + rest, nil
}
