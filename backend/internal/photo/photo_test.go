package photo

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

func mustNewStore(t *testing.T, fake *fakeS3) *Store {
	t.Helper()
	st, err := New(Config{
		Client:    fake,
		Presigner: fake,
		Bucket:    "test-bucket",
	})
	if err != nil {
		t.Fatalf("New() unexpected error: %v", err)
	}
	return st
}

func TestNew(t *testing.T) {
	t.Parallel()
	fake := &fakeS3{}
	tests := []struct {
		name       string
		cfg        Config
		wantErr    error
		wantExpiry time.Duration
	}{
		{"missing client", Config{Presigner: fake, Bucket: "b"}, ErrInvalidConfig, 0},
		{"missing presigner", Config{Client: fake, Bucket: "b"}, ErrInvalidConfig, 0},
		{"missing bucket", Config{Client: fake, Presigner: fake}, ErrInvalidConfig, 0},
		{"negative expiry", Config{Client: fake, Presigner: fake, Bucket: "b", PresignExpiry: -time.Second}, ErrInvalidConfig, 0},
		{"default expiry", Config{Client: fake, Presigner: fake, Bucket: "b"}, nil, DefaultPresignExpiry},
		{"custom expiry", Config{Client: fake, Presigner: fake, Bucket: "b", PresignExpiry: 10 * time.Minute}, nil, 10 * time.Minute},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			st, err := New(tt.cfg)
			if tt.wantErr != nil {
				if !errors.Is(err, tt.wantErr) {
					t.Fatalf("New() err = %v, want %v", err, tt.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("New() unexpected error: %v", err)
			}
			if st.presignExpiry != tt.wantExpiry {
				t.Fatalf("presignExpiry = %v, want %v", st.presignExpiry, tt.wantExpiry)
			}
		})
	}
}

func TestSpecValidate(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		spec    Spec
		wantExt string
		wantErr bool
	}{
		{"jpeg ok", Spec{ContentType: "image/jpeg", ContentLength: 1024}, "jpg", false},
		{"png ok", Spec{ContentType: "image/png", ContentLength: MaxBytes}, "png", false},
		{"webp ok", Spec{ContentType: "image/webp", ContentLength: 1}, "webp", false},
		{"bad type", Spec{ContentType: "image/gif", ContentLength: 100}, "", true},
		{"zero bytes", Spec{ContentType: "image/jpeg", ContentLength: 0}, "", true},
		{"too large", Spec{ContentType: "image/jpeg", ContentLength: MaxBytes + 1}, "", true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			ext, msg := tt.spec.Validate()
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
	t.Parallel()
	got, err := tmpKeyFor("media/abc123.jpg")
	if err != nil || got != "tmp/abc123.jpg" {
		t.Fatalf("tmpKeyFor valid = (%q, %v), want (\"tmp/abc123.jpg\", nil)", got, err)
	}

	bad := []string{"", "media/", "tmp/abc.jpg", "media/sub/a.jpg", "media/../a.jpg", "other/a.jpg"}
	for _, key := range bad {
		if _, err := tmpKeyFor(key); !errors.Is(err, ErrBadPhoto) {
			t.Fatalf("tmpKeyFor(%q) err = %v, want ErrBadPhoto", key, err)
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

func TestStorePresignUpload(t *testing.T) {
	t.Parallel()
	t.Run("valid spec", func(t *testing.T) {
		t.Parallel()
		fake := &fakeS3{presignURL: "https://s3.example/signed-put"}
		st := mustNewStore(t, fake)

		mediaKey, upload, err := st.PresignUpload(t.Context(), Spec{
			ContentType:   "image/jpeg",
			ContentLength: 1024,
		})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if !strings.HasPrefix(mediaKey, MediaPrefix) || !strings.HasSuffix(mediaKey, ".jpg") {
			t.Fatalf("mediaKey = %q, want media/*.jpg", mediaKey)
		}
		if upload.Key != mediaKey || upload.UploadURL != "https://s3.example/signed-put" {
			t.Fatalf("upload = %+v", upload)
		}
		if fake.presignIn == nil {
			t.Fatal("expected PresignPutObject to be called")
		}
		wantTmpKey := TmpPrefix + strings.TrimPrefix(mediaKey, MediaPrefix)
		if aws.ToString(fake.presignIn.Bucket) != "test-bucket" ||
			aws.ToString(fake.presignIn.Key) != wantTmpKey ||
			aws.ToString(fake.presignIn.ContentType) != "image/jpeg" ||
			aws.ToInt64(fake.presignIn.ContentLength) != 1024 {
			t.Fatalf("presignIn = %+v", fake.presignIn)
		}
		if fake.presignExpires != DefaultPresignExpiry {
			t.Fatalf("presignExpires = %v, want %v", fake.presignExpires, DefaultPresignExpiry)
		}
	})

	t.Run("invalid spec skips presign", func(t *testing.T) {
		t.Parallel()
		fake := &fakeS3{}
		st := mustNewStore(t, fake)

		_, _, err := st.PresignUpload(t.Context(), Spec{
			ContentType:   "image/gif",
			ContentLength: 100,
		})
		if !errors.Is(err, ErrBadPhoto) {
			t.Fatalf("err = %v, want ErrBadPhoto", err)
		}
		if fake.presignIn != nil {
			t.Fatal("expected PresignPutObject not to be called")
		}
	})

	t.Run("presigner error", func(t *testing.T) {
		t.Parallel()
		boom := errors.New("sign failed")
		fake := &fakeS3{presignErr: boom}
		st := mustNewStore(t, fake)

		_, _, err := st.PresignUpload(t.Context(), Spec{
			ContentType:   "image/png",
			ContentLength: 512,
		})
		if !errors.Is(err, boom) || err.Error() == boom.Error() {
			t.Fatalf("err = %v, want wrapped %v", err, boom)
		}
	})
}

func TestStoreCheckUpload(t *testing.T) {
	t.Parallel()
	t.Run("valid upload", func(t *testing.T) {
		t.Parallel()
		fake := &fakeS3{
			headOut: &s3.HeadObjectOutput{
				ContentType:   new("image/jpeg"),
				ContentLength: new(int64(2048)),
			},
		}
		st := mustNewStore(t, fake)

		if err := st.CheckUpload(t.Context(), "media/abc.jpg"); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if fake.headIn == nil ||
			aws.ToString(fake.headIn.Bucket) != "test-bucket" ||
			aws.ToString(fake.headIn.Key) != "tmp/abc.jpg" {
			t.Fatalf("headIn = %+v", fake.headIn)
		}
	})

	t.Run("invalid media key skips head", func(t *testing.T) {
		t.Parallel()
		fake := &fakeS3{}
		st := mustNewStore(t, fake)

		if err := st.CheckUpload(t.Context(), "../evil.jpg"); !errors.Is(err, ErrBadPhoto) {
			t.Fatalf("err = %v, want ErrBadPhoto", err)
		}
		if fake.headIn != nil {
			t.Fatal("expected HeadObject not to be called")
		}
	})

	t.Run("not found maps to ErrBadPhoto", func(t *testing.T) {
		t.Parallel()
		fake := &fakeS3{headErr: &types.NotFound{}}
		st := mustNewStore(t, fake)

		if err := st.CheckUpload(t.Context(), "media/abc.jpg"); !errors.Is(err, ErrBadPhoto) {
			t.Fatalf("err = %v, want ErrBadPhoto", err)
		}
	})

	t.Run("unexpected s3 error propagates", func(t *testing.T) {
		t.Parallel()
		boom := errors.New("access denied")
		fake := &fakeS3{headErr: boom}
		st := mustNewStore(t, fake)

		err := st.CheckUpload(t.Context(), "media/abc.jpg")
		if !errors.Is(err, boom) || errors.Is(err, ErrBadPhoto) || err.Error() == boom.Error() {
			t.Fatalf("err = %v, want wrapped %v", err, boom)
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
		{"too large", "media/abc.jpg", "image/jpeg", MaxBytes + 1},
	}
	for _, tt := range badMeta {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			fake := &fakeS3{
				headOut: &s3.HeadObjectOutput{
					ContentType:   new(tt.ctype),
					ContentLength: new(tt.length),
				},
			}
			st := mustNewStore(t, fake)

			if err := st.CheckUpload(t.Context(), tt.key); !errors.Is(err, ErrBadPhoto) {
				t.Fatalf("err = %v, want ErrBadPhoto", err)
			}
		})
	}
}

func TestStorePromote(t *testing.T) {
	t.Parallel()
	t.Run("valid promote", func(t *testing.T) {
		t.Parallel()
		fake := &fakeS3{}
		st := mustNewStore(t, fake)

		if err := st.Promote(t.Context(), "media/abc.jpg"); err != nil {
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
		t.Parallel()
		fake := &fakeS3{}
		st := mustNewStore(t, fake)

		if err := st.Promote(t.Context(), "other/abc.jpg"); !errors.Is(err, ErrBadPhoto) {
			t.Fatalf("err = %v, want ErrBadPhoto", err)
		}
		if fake.copyIn != nil {
			t.Fatal("expected CopyObject not to be called")
		}
	})

	t.Run("copy error propagates", func(t *testing.T) {
		t.Parallel()
		boom := errors.New("copy failed")
		fake := &fakeS3{copyErr: boom}
		st := mustNewStore(t, fake)

		if err := st.Promote(t.Context(), "media/abc.jpg"); !errors.Is(err, boom) || err.Error() == boom.Error() {
			t.Fatalf("err = %v, want wrapped %v", err, boom)
		}
	})
}

func FuzzTmpKeyFor(f *testing.F) {
	for _, seed := range []string{"media/abc.jpg", "", "media/", "media/../x.jpg", "media/a/b.jpg", "tmp/abc.jpg"} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, key string) {
		got, err := tmpKeyFor(key)
		if err != nil {
			return
		}
		if !strings.HasPrefix(got, TmpPrefix) || strings.Contains(got, "..") || strings.Count(got, "/") != 1 {
			t.Fatalf("tmpKeyFor(%q) returned unsafe key %q", key, got)
		}
	})
}
