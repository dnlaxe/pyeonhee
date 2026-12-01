package app

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	v4 "github.com/aws/aws-sdk-go-v2/aws/signer/v4"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/aws/aws-sdk-go-v2/service/s3/types"
)

func TestPhotoSpecValidate(t *testing.T) {
	tests := []struct {
		name    string
		spec    PhotoSpec
		wantExt string
		wantErr bool
	}{
		{"jpeg ok", PhotoSpec{ContentType: "image/jpeg", ContentLength: 1024}, "jpg", false},
		{"png ok", PhotoSpec{ContentType: "image/png", ContentLength: maxPhotoBytes}, "png", false},
		{"webp ok", PhotoSpec{ContentType: "image/webp", ContentLength: 1}, "webp", false},
		{"bad type", PhotoSpec{ContentType: "image/gif", ContentLength: 100}, "", true},
		{"zero bytes", PhotoSpec{ContentType: "image/jpeg", ContentLength: 0}, "", true},
		{"too large", PhotoSpec{ContentType: "image/jpeg", ContentLength: maxPhotoBytes + 1}, "", true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ext, msg := tt.spec.validate()
			if tt.wantErr && msg == "" {
				t.Fatalf("expected error for %+v", tt.spec)
			}
			if !tt.wantErr && (msg != "" || ext != tt.wantExt) {
				t.Fatalf("got (%q, %q), want (%q, \"\")", ext, msg, tt.wantExt)
			}
		})
	}
}

func TestTmpKeyFor(t *testing.T) {
	got, err := tmpKeyFor("media/abc123.jpg")
	if err != nil || got != "tmp/abc123.jpg" {
		t.Fatalf("tmpKeyFor valid = (%q, %v), want (\"tmp/abc123.jpg\", nil)", got, err)
	}

	bad := []string{"", "media/", "tmp/abc.jpg", "media/sub/a.jpg", "media/../a.jpg", "other/a.jpg"}
	for _, key := range bad {
		if _, err := tmpKeyFor(key); !errors.Is(err, errBadPhoto) {
			t.Fatalf("tmpKeyFor(%q) err = %v, want errBadPhoto", key, err)
		}
	}
}

type fakeS3 struct {
	headIn  *s3.HeadObjectInput
	headOut *s3.HeadObjectOutput
	headErr error

	copyIn  *s3.CopyObjectInput
	copyErr error

	presignIn      *s3.PutObjectInput
	presignExpires time.Duration
	presignURL     string
	presignErr     error
}

func (f *fakeS3) HeadObject(_ context.Context, in *s3.HeadObjectInput, _ ...func(*s3.Options)) (*s3.HeadObjectOutput, error) {
	f.headIn = in
	if f.headErr != nil {
		return nil, f.headErr
	}
	return f.headOut, nil
}

func (f *fakeS3) CopyObject(_ context.Context, in *s3.CopyObjectInput, _ ...func(*s3.Options)) (*s3.CopyObjectOutput, error) {
	f.copyIn = in
	if f.copyErr != nil {
		return nil, f.copyErr
	}
	return &s3.CopyObjectOutput{}, nil
}

func (f *fakeS3) PresignPutObject(_ context.Context, in *s3.PutObjectInput, optFns ...func(*s3.PresignOptions)) (*v4.PresignedHTTPRequest, error) {
	f.presignIn = in
	var opts s3.PresignOptions
	for _, fn := range optFns {
		fn(&opts)
	}
	f.presignExpires = opts.Expires
	if f.presignErr != nil {
		return nil, f.presignErr
	}
	return &v4.PresignedHTTPRequest{URL: f.presignURL}, nil
}

func TestS3PhotoStorePresignUpload(t *testing.T) {
	t.Run("valid spec", func(t *testing.T) {
		fake := &fakeS3{presignURL: "https://s3.example/signed-put"}
		st := newS3PhotoStore(fake, fake, "test-bucket")

		mediaKey, upload, err := st.PresignUpload(context.Background(), PhotoSpec{
			ContentType:   "image/jpeg",
			ContentLength: 1024,
		})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if !strings.HasPrefix(mediaKey, photoPrefix) || !strings.HasSuffix(mediaKey, ".jpg") {
			t.Fatalf("mediaKey = %q, want media/*.jpg", mediaKey)
		}
		if upload.Key != mediaKey || upload.UploadURL != "https://s3.example/signed-put" {
			t.Fatalf("upload = %+v", upload)
		}
		if fake.presignIn == nil {
			t.Fatal("expected PresignPutObject to be called")
		}
		wantTmpKey := tmpPhotoPrefix + strings.TrimPrefix(mediaKey, photoPrefix)
		if aws.ToString(fake.presignIn.Bucket) != "test-bucket" ||
			aws.ToString(fake.presignIn.Key) != wantTmpKey ||
			aws.ToString(fake.presignIn.ContentType) != "image/jpeg" ||
			aws.ToInt64(fake.presignIn.ContentLength) != 1024 {
			t.Fatalf("presignIn = %+v", fake.presignIn)
		}
		if fake.presignExpires != 5*time.Minute {
			t.Fatalf("presignExpires = %v, want 5m", fake.presignExpires)
		}
	})

	t.Run("invalid spec skips presign", func(t *testing.T) {
		fake := &fakeS3{}
		st := newS3PhotoStore(fake, fake, "test-bucket")

		_, _, err := st.PresignUpload(context.Background(), PhotoSpec{
			ContentType:   "image/gif",
			ContentLength: 100,
		})
		if !errors.Is(err, errBadPhoto) {
			t.Fatalf("err = %v, want errBadPhoto", err)
		}
		if fake.presignIn != nil {
			t.Fatal("expected PresignPutObject not to be called")
		}
	})

	t.Run("presigner error", func(t *testing.T) {
		boom := errors.New("sign failed")
		fake := &fakeS3{presignErr: boom}
		st := newS3PhotoStore(fake, fake, "test-bucket")

		_, _, err := st.PresignUpload(context.Background(), PhotoSpec{
			ContentType:   "image/png",
			ContentLength: 512,
		})
		if !errors.Is(err, boom) {
			t.Fatalf("err = %v, want %v", err, boom)
		}
	})
}

func TestS3PhotoStoreCheckUpload(t *testing.T) {
	t.Run("valid upload", func(t *testing.T) {
		fake := &fakeS3{
			headOut: &s3.HeadObjectOutput{
				ContentType:   aws.String("image/jpeg"),
				ContentLength: aws.Int64(2048),
			},
		}
		st := newS3PhotoStore(fake, fake, "test-bucket")

		if err := st.CheckUpload(context.Background(), "media/abc.jpg"); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if fake.headIn == nil ||
			aws.ToString(fake.headIn.Bucket) != "test-bucket" ||
			aws.ToString(fake.headIn.Key) != "tmp/abc.jpg" {
			t.Fatalf("headIn = %+v", fake.headIn)
		}
	})

	t.Run("invalid media key skips head", func(t *testing.T) {
		fake := &fakeS3{}
		st := newS3PhotoStore(fake, fake, "test-bucket")

		if err := st.CheckUpload(context.Background(), "../evil.jpg"); !errors.Is(err, errBadPhoto) {
			t.Fatalf("err = %v, want errBadPhoto", err)
		}
		if fake.headIn != nil {
			t.Fatal("expected HeadObject not to be called")
		}
	})

	t.Run("not found maps to errBadPhoto", func(t *testing.T) {
		fake := &fakeS3{headErr: &types.NotFound{}}
		st := newS3PhotoStore(fake, fake, "test-bucket")

		if err := st.CheckUpload(context.Background(), "media/abc.jpg"); !errors.Is(err, errBadPhoto) {
			t.Fatalf("err = %v, want errBadPhoto", err)
		}
	})

	t.Run("unexpected s3 error propagates", func(t *testing.T) {
		boom := errors.New("access denied")
		fake := &fakeS3{headErr: boom}
		st := newS3PhotoStore(fake, fake, "test-bucket")

		err := st.CheckUpload(context.Background(), "media/abc.jpg")
		if !errors.Is(err, boom) || errors.Is(err, errBadPhoto) {
			t.Fatalf("err = %v, want %v", err, boom)
		}
	})

	badMeta := []struct {
		name   string
		key    string
		ctype  string
		length int64
	}{
		{"unsupported type", "media/abc.jpg", "image/gif", 100},
		{"extension mismatch", "media/abc.jpg", "image/png", 100},
		{"zero bytes", "media/abc.jpg", "image/jpeg", 0},
		{"too large", "media/abc.jpg", "image/jpeg", maxPhotoBytes + 1},
	}
	for _, tt := range badMeta {
		t.Run(tt.name, func(t *testing.T) {
			fake := &fakeS3{
				headOut: &s3.HeadObjectOutput{
					ContentType:   aws.String(tt.ctype),
					ContentLength: aws.Int64(tt.length),
				},
			}
			st := newS3PhotoStore(fake, fake, "test-bucket")

			if err := st.CheckUpload(context.Background(), tt.key); !errors.Is(err, errBadPhoto) {
				t.Fatalf("err = %v, want errBadPhoto", err)
			}
		})
	}
}

func TestS3PhotoStorePromote(t *testing.T) {
	t.Run("valid promote", func(t *testing.T) {
		fake := &fakeS3{}
		st := newS3PhotoStore(fake, fake, "test-bucket")

		if err := st.Promote(context.Background(), "media/abc.jpg"); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if fake.copyIn == nil ||
			aws.ToString(fake.copyIn.Bucket) != "test-bucket" ||
			aws.ToString(fake.copyIn.CopySource) != "test-bucket/tmp/abc.jpg" ||
			aws.ToString(fake.copyIn.Key) != "media/abc.jpg" {
			t.Fatalf("copyIn = %+v", fake.copyIn)
		}
	})

	t.Run("invalid media key skips copy", func(t *testing.T) {
		fake := &fakeS3{}
		st := newS3PhotoStore(fake, fake, "test-bucket")

		if err := st.Promote(context.Background(), "other/abc.jpg"); !errors.Is(err, errBadPhoto) {
			t.Fatalf("err = %v, want errBadPhoto", err)
		}
		if fake.copyIn != nil {
			t.Fatal("expected CopyObject not to be called")
		}
	})

	t.Run("copy error propagates", func(t *testing.T) {
		boom := errors.New("copy failed")
		fake := &fakeS3{copyErr: boom}
		st := newS3PhotoStore(fake, fake, "test-bucket")

		if err := st.Promote(context.Background(), "media/abc.jpg"); !errors.Is(err, boom) {
			t.Fatalf("err = %v, want %v", err, boom)
		}
	})
}
