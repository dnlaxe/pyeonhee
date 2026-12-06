package app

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
	photoPrefix    = "media/"
	tmpPhotoPrefix = "tmp/"
)

type PhotoSpec struct {
	ContentType   string `json:"contentType"`
	ContentLength int64  `json:"contentLength"`
}

func (p PhotoSpec) validate() (string, string) {
	ext, ok := photoExt[p.ContentType]
	if !ok {
		return "", "Use a JPEG, PNG, or WebP image."
	}
	if p.ContentLength < 1 || p.ContentLength > maxPhotoBytes {
		return "", "Use a photo smaller than 2 MB."
	}
	return ext, ""
}

type PhotoUpload struct {
	Key       string `json:"key"`
	UploadURL string `json:"uploadUrl"`
}

type createListingResponse struct {
	ID      string        `json:"id"`
	Uploads []PhotoUpload `json:"uploads,omitempty"`
}

func (a *App) presignPhotos(ctx context.Context, specs []PhotoSpec) ([]string, []PhotoUpload, error) {
	if len(specs) == 0 {
		return nil, nil, nil
	}
	if a.Photos == nil {
		return nil, nil, errors.New("UPLOADS_BUCKET not set")
	}
	keys := make([]string, 0, len(specs))
	uploads := make([]PhotoUpload, 0, len(specs))
	for _, spec := range specs {
		key, upload, err := a.Photos.PresignUpload(ctx, spec)
		if err != nil {
			return nil, nil, err
		}
		keys = append(keys, key)
		uploads = append(uploads, upload)
	}
	return keys, uploads, nil
}

type PhotoStore interface {
	PresignUpload(ctx context.Context, spec PhotoSpec) (mediaKey string, upload PhotoUpload, err error)
	CheckUpload(ctx context.Context, mediaKey string) error
	Promote(ctx context.Context, mediaKey string) error
}

func tmpKeyFor(mediaKey string) (string, error) {
	rest, ok := strings.CutPrefix(mediaKey, photoPrefix)
	if !ok || rest == "" || strings.Contains(rest, "/") || strings.Contains(rest, "..") {
		return "", errBadPhoto
	}
	return tmpPhotoPrefix + rest, nil
}

type s3ObjectClient interface {
	HeadObject(ctx context.Context, params *s3.HeadObjectInput, optFns ...func(*s3.Options)) (*s3.HeadObjectOutput, error)
	CopyObject(ctx context.Context, params *s3.CopyObjectInput, optFns ...func(*s3.Options)) (*s3.CopyObjectOutput, error)
}

type s3PresignClient interface {
	PresignPutObject(ctx context.Context, params *s3.PutObjectInput, optFns ...func(*s3.PresignOptions)) (*v4.PresignedHTTPRequest, error)
}

type s3PhotoStore struct {
	client    s3ObjectClient
	presigner s3PresignClient
	bucket    string
}

func newS3PhotoStore(client s3ObjectClient, presigner s3PresignClient, bucket string) *s3PhotoStore {
	return &s3PhotoStore{client: client, presigner: presigner, bucket: bucket}
}

func (s *s3PhotoStore) PresignUpload(ctx context.Context, spec PhotoSpec) (string, PhotoUpload, error) {
	ext, msg := spec.validate()
	if msg != "" {
		return "", PhotoUpload{}, errBadPhoto
	}
	name := rand.Text() + "." + ext
	tmpKey := tmpPhotoPrefix + name
	mediaKey := photoPrefix + name

	out, err := s.presigner.PresignPutObject(ctx, &s3.PutObjectInput{
		Bucket:        new(s.bucket),
		Key:           new(tmpKey),
		ContentType:   new(spec.ContentType),
		ContentLength: new(spec.ContentLength),
	}, s3.WithPresignExpires(5*time.Minute))
	if err != nil {
		return "", PhotoUpload{}, fmt.Errorf("presign photo upload: %w", err)
	}
	return mediaKey, PhotoUpload{Key: mediaKey, UploadURL: out.URL}, nil
}

func (s *s3PhotoStore) CheckUpload(ctx context.Context, mediaKey string) error {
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
			return errBadPhoto
		}
		return fmt.Errorf("head uploaded photo: %w", err)
	}
	ext, ok := photoExt[aws.ToString(out.ContentType)]
	if !ok || !strings.HasSuffix(tmpKey, "."+ext) {
		return errBadPhoto
	}
	n := aws.ToInt64(out.ContentLength)
	if n < 1 || n > maxPhotoBytes {
		return errBadPhoto
	}
	return nil
}

func (s *s3PhotoStore) Promote(ctx context.Context, mediaKey string) error {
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

func newS3PhotoStoreFromAWS(ctx context.Context, bucket string) (*s3PhotoStore, error) {
	cfg, err := awsconfig.LoadDefaultConfig(ctx)
	if err != nil {
		return nil, fmt.Errorf("load aws config: %w", err)
	}
	client := s3.NewFromConfig(cfg, func(o *s3.Options) {
		o.RequestChecksumCalculation = aws.RequestChecksumCalculationWhenRequired
		o.ResponseChecksumValidation = aws.ResponseChecksumValidationWhenRequired
	})
	return newS3PhotoStore(client, s3.NewPresignClient(client), bucket), nil
}

var errBadPhoto = errors.New("bad photo")
