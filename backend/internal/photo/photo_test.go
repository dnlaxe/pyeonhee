package photo

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"hash/crc32"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"io"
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
	getIn     *s3.GetObjectInput
	getBody   []byte
	getLength *int64
	getErr    error

	putIn   *s3.PutObjectInput
	putBody []byte
	putErr  error

	deleteIn  *s3.DeleteObjectInput
	deleteErr error

	presignIn      *s3.PutObjectInput
	presignExpires time.Duration
	presignURL     string
	presignErr     error
}

func (f *fakeS3) GetObject(_ context.Context, in *s3.GetObjectInput, _ ...func(*s3.Options)) (*s3.GetObjectOutput, error) {
	f.getIn = in
	if f.getErr != nil {
		return nil, f.getErr
	}
	length := int64(len(f.getBody))
	if f.getLength != nil {
		length = *f.getLength
	}
	return &s3.GetObjectOutput{
		Body:          io.NopCloser(bytes.NewReader(f.getBody)),
		ContentLength: new(length),
	}, nil
}

func (f *fakeS3) PutObject(_ context.Context, in *s3.PutObjectInput, _ ...func(*s3.Options)) (*s3.PutObjectOutput, error) {
	f.putIn = in
	if in.Body != nil {
		data, err := io.ReadAll(in.Body)
		if err != nil {
			return nil, err
		}
		f.putBody = data
	}
	if f.putErr != nil {
		return nil, f.putErr
	}
	return &s3.PutObjectOutput{}, nil
}

func (f *fakeS3) DeleteObject(_ context.Context, in *s3.DeleteObjectInput, _ ...func(*s3.Options)) (*s3.DeleteObjectOutput, error) {
	f.deleteIn = in
	if f.deleteErr != nil {
		return nil, f.deleteErr
	}
	return &s3.DeleteObjectOutput{}, nil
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
		if upload.UploadURL != "https://s3.example/signed-put" {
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
	validUploads := []struct {
		name   string
		key    string
		format string
		body   []byte
	}{
		{"valid jpeg", "media/abc.jpg", "jpeg", makeTestJPEG(t, 4, 2)},
		{"valid png", "media/abc.png", "png", makeTestPNG(t, 4, 2)},
		{"valid webp", "media/abc.webp", "webp", makeTestWebP(64, 128, 192, 255)},
	}
	for _, tt := range validUploads {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			fake := &fakeS3{getBody: tt.body}
			st := mustNewStore(t, fake)

			img, err := st.CheckUpload(t.Context(), tt.key)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if img.Format != tt.format {
				t.Fatalf("Format = %q, want %q", img.Format, tt.format)
			}
			if !bytes.Equal(img.Bytes, tt.body) {
				t.Fatalf("Bytes len = %d, want %d matching uploaded bytes", len(img.Bytes), len(tt.body))
			}
			wantTmpKey := TmpPrefix + strings.TrimPrefix(tt.key, MediaPrefix)
			if fake.getIn == nil ||
				aws.ToString(fake.getIn.Bucket) != "test-bucket" ||
				aws.ToString(fake.getIn.Key) != wantTmpKey {
				t.Fatalf("getIn = %+v", fake.getIn)
			}
		})
	}

	t.Run("invalid media key skips get", func(t *testing.T) {
		t.Parallel()
		fake := &fakeS3{}
		st := mustNewStore(t, fake)

		if img, err := st.CheckUpload(t.Context(), "../evil.jpg"); !errors.Is(err, ErrBadPhoto) || img.Format != "" || len(img.Bytes) != 0 {
			t.Fatalf("got (%+v, %v), want (zero Image, ErrBadPhoto)", img, err)
		}
		if fake.getIn != nil {
			t.Fatal("expected GetObject not to be called")
		}
	})

	t.Run("no such key maps to ErrBadPhoto", func(t *testing.T) {
		t.Parallel()
		fake := &fakeS3{getErr: &types.NoSuchKey{}}
		st := mustNewStore(t, fake)

		if img, err := st.CheckUpload(t.Context(), "media/abc.jpg"); !errors.Is(err, ErrBadPhoto) || img.Format != "" || len(img.Bytes) != 0 {
			t.Fatalf("got (%+v, %v), want (zero Image, ErrBadPhoto)", img, err)
		}
	})

	t.Run("unexpected s3 error propagates", func(t *testing.T) {
		t.Parallel()
		boom := errors.New("access denied")
		fake := &fakeS3{getErr: boom}
		st := mustNewStore(t, fake)

		img, err := st.CheckUpload(t.Context(), "media/abc.jpg")
		if !errors.Is(err, boom) || errors.Is(err, ErrBadPhoto) || err.Error() == boom.Error() || img.Format != "" || len(img.Bytes) != 0 {
			t.Fatalf("got (%+v, %v), want (zero Image, wrapped %v)", img, err, boom)
		}
	})

	badPayloads := []struct {
		name      string
		key       string
		body      []byte
		getLength *int64
	}{
		{"html disguised as jpg", "media/abc.jpg", []byte("<html><script>alert(1)</script></html>"), nil},
		{"svg disguised as png", "media/abc.png", []byte(`<svg xmlns="http://www.w3.org/2000/svg"></svg>`), nil},
		{"random bytes as webp", "media/abc.webp", []byte("not-a-webp-image"), nil},
		{"png bytes under jpg key", "media/abc.jpg", makeTestPNG(t, 4, 2), nil},
		{"jpeg bytes under png key", "media/abc.png", makeTestJPEG(t, 4, 2), nil},
		{"unsupported key extension", "media/abc.gif", makeTestJPEG(t, 4, 2), nil},
		{"empty body", "media/abc.jpg", nil, nil},
		{"content-length exceeds max", "media/abc.jpg", makeTestJPEG(t, 4, 2), new(int64(MaxBytes + 1))},
		{"body exceeds max", "media/abc.jpg", bytes.Repeat([]byte{0}, MaxBytes+1), new(int64(100))},
		{"decompression bomb dimensions", "media/abc.png", makeDecompressionBombPNG(maxDimension+1, 10), nil},
	}
	for _, tt := range badPayloads {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			fake := &fakeS3{getBody: tt.body, getLength: tt.getLength}
			st := mustNewStore(t, fake)

			if img, err := st.CheckUpload(t.Context(), tt.key); !errors.Is(err, ErrBadPhoto) || img.Format != "" || len(img.Bytes) != 0 {
				t.Fatalf("got (%+v, %v), want (zero Image, ErrBadPhoto)", img, err)
			}
		})
	}
}

func TestStorePromote(t *testing.T) {
	t.Parallel()
	t.Run("jpeg strips exif and normalizes orientation", func(t *testing.T) {
		t.Parallel()
		const gpsSecret = "GPS_HOME_37.5665_126.9780"
		raw := makeTestJPEGWithEXIF(t, 4, 2, 6, gpsSecret)
		if !bytes.Contains(raw, []byte(gpsSecret)) {
			t.Fatal("test fixture missing EXIF marker")
		}
		fake := &fakeS3{getBody: raw}
		st := mustNewStore(t, fake)

		if err := st.Promote(t.Context(), "media/abc.jpg", Retention60d); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if fake.putIn == nil ||
			aws.ToString(fake.putIn.Bucket) != "test-bucket" ||
			aws.ToString(fake.putIn.Key) != "media/abc.jpg" ||
			aws.ToString(fake.putIn.ContentType) != "image/jpeg" ||
			aws.ToString(fake.putIn.Tagging) != "retention=60d" {
			t.Fatalf("putIn = %+v", fake.putIn)
		}
		if bytes.Contains(fake.putBody, []byte(gpsSecret)) || bytes.Contains(fake.putBody, []byte("Exif")) {
			t.Fatal("promoted JPEG still contains EXIF metadata")
		}
		img, err := jpeg.Decode(bytes.NewReader(fake.putBody))
		if err != nil {
			t.Fatalf("promoted JPEG invalid: %v", err)
		}
		if b := img.Bounds(); b.Dx() != 2 || b.Dy() != 4 {
			t.Fatalf("promoted bounds = %v, want 2x4", b)
		}
	})

	t.Run("png strips metadata chunks", func(t *testing.T) {
		t.Parallel()
		const secret = "PRIVATE_PNG_COMMENT"
		raw := makeTestPNGWithText(t, 4, 2, secret)
		if !bytes.Contains(raw, []byte(secret)) {
			t.Fatal("test fixture missing tEXt chunk")
		}
		fake := &fakeS3{getBody: raw}
		st := mustNewStore(t, fake)

		if err := st.Promote(t.Context(), "media/abc.png", Retention60d); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if aws.ToString(fake.putIn.ContentType) != "image/png" {
			t.Fatalf("ContentType = %q, want image/png", aws.ToString(fake.putIn.ContentType))
		}
		if bytes.Contains(fake.putBody, []byte(secret)) {
			t.Fatal("promoted PNG still contains tEXt metadata")
		}
		if _, err := png.Decode(bytes.NewReader(fake.putBody)); err != nil {
			t.Fatalf("promoted PNG invalid: %v", err)
		}
	})

	t.Run("opaque webp re-encodes to jpeg", func(t *testing.T) {
		t.Parallel()
		fake := &fakeS3{getBody: makeTestWebP(64, 128, 192, 255)}
		st := mustNewStore(t, fake)

		if err := st.Promote(t.Context(), "media/abc.webp", Retention14d); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if aws.ToString(fake.putIn.ContentType) != "image/jpeg" {
			t.Fatalf("ContentType = %q, want image/jpeg", aws.ToString(fake.putIn.ContentType))
		}
		if _, err := jpeg.Decode(bytes.NewReader(fake.putBody)); err != nil {
			t.Fatalf("promoted opaque WebP is not valid JPEG: %v", err)
		}
	})

	t.Run("transparent webp re-encodes to png preserving alpha", func(t *testing.T) {
		t.Parallel()
		fake := &fakeS3{getBody: makeTestWebP(64, 128, 192, 128)}
		st := mustNewStore(t, fake)

		if err := st.Promote(t.Context(), "media/abc.webp", Retention14d); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if aws.ToString(fake.putIn.ContentType) != "image/png" {
			t.Fatalf("ContentType = %q, want image/png", aws.ToString(fake.putIn.ContentType))
		}
		img, err := png.Decode(bytes.NewReader(fake.putBody))
		if err != nil {
			t.Fatalf("promoted transparent WebP is not valid PNG: %v", err)
		}
		_, _, _, a := img.At(0, 0).RGBA()
		if a == 0xffff {
			t.Fatalf("expected non-opaque alpha, got %#x", a)
		}
	})

	t.Run("invalid bytes return ErrBadPhoto without put", func(t *testing.T) {
		t.Parallel()
		fake := &fakeS3{getBody: []byte("<html>not an image</html>")}
		st := mustNewStore(t, fake)

		if err := st.Promote(t.Context(), "media/abc.jpg", Retention14d); !errors.Is(err, ErrBadPhoto) {
			t.Fatalf("err = %v, want ErrBadPhoto", err)
		}
		if fake.putIn != nil {
			t.Fatal("expected PutObject not to be called")
		}
	})

	t.Run("invalid media key skips get and put", func(t *testing.T) {
		t.Parallel()
		fake := &fakeS3{}
		st := mustNewStore(t, fake)

		if err := st.Promote(t.Context(), "other/abc.jpg", Retention14d); !errors.Is(err, ErrBadPhoto) {
			t.Fatalf("err = %v, want ErrBadPhoto", err)
		}
		if fake.getIn != nil || fake.putIn != nil {
			t.Fatal("expected GetObject and PutObject not to be called")
		}
	})

	t.Run("get error propagates", func(t *testing.T) {
		t.Parallel()
		boom := errors.New("get failed")
		fake := &fakeS3{getErr: boom}
		st := mustNewStore(t, fake)

		if err := st.Promote(t.Context(), "media/abc.jpg", Retention14d); !errors.Is(err, boom) || err.Error() == boom.Error() {
			t.Fatalf("err = %v, want wrapped %v", err, boom)
		}
	})

	t.Run("put error propagates", func(t *testing.T) {
		t.Parallel()
		boom := errors.New("put failed")
		fake := &fakeS3{getBody: makeTestJPEG(t, 4, 2), putErr: boom}
		st := mustNewStore(t, fake)

		if err := st.Promote(t.Context(), "media/abc.jpg", Retention14d); !errors.Is(err, boom) || err.Error() == boom.Error() {
			t.Fatalf("err = %v, want wrapped %v", err, boom)
		}
	})

	t.Run("tags promoted objects by retention tier", func(t *testing.T) {
		t.Parallel()
		for _, retention := range []Retention{Retention14d, Retention60d, Retention180d} {
			fake := &fakeS3{getBody: makeTestJPEG(t, 2, 2)}
			st := mustNewStore(t, fake)
			if err := st.Promote(t.Context(), "media/abc.jpg", retention); err != nil {
				t.Fatalf("Promote(%q) unexpected error: %v", retention, err)
			}
			wantTag := retentionTagKey + "=" + string(retention)
			if aws.ToString(fake.putIn.Tagging) != wantTag {
				t.Fatalf("Tagging = %q, want %q", aws.ToString(fake.putIn.Tagging), wantTag)
			}
		}
	})

	t.Run("invalid retention skips get and put", func(t *testing.T) {
		t.Parallel()
		for _, bad := range []Retention{"", "7d", "14d&foo=bar"} {
			fake := &fakeS3{getBody: makeTestJPEG(t, 2, 2)}
			st := mustNewStore(t, fake)
			if err := st.Promote(t.Context(), "media/abc.jpg", bad); !errors.Is(err, ErrInvalidConfig) {
				t.Fatalf("Promote(%q) err = %v, want ErrInvalidConfig", bad, err)
			}
			if fake.getIn != nil || fake.putIn != nil {
				t.Fatalf("Promote(%q) unexpectedly called S3", bad)
			}
		}
	})
}

func TestStoreDelete(t *testing.T) {
	t.Parallel()
	t.Run("valid media key deletes object", func(t *testing.T) {
		t.Parallel()
		fake := &fakeS3{}
		st := mustNewStore(t, fake)

		if err := st.Delete(t.Context(), "media/abc.jpg"); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if fake.deleteIn == nil ||
			aws.ToString(fake.deleteIn.Bucket) != "test-bucket" ||
			aws.ToString(fake.deleteIn.Key) != "media/abc.jpg" {
			t.Fatalf("deleteIn = %+v", fake.deleteIn)
		}
	})

	t.Run("invalid keys skip delete", func(t *testing.T) {
		t.Parallel()
		bad := []string{"", "media/", "tmp/abc.jpg", "media/sub/a.jpg", "media/../a.jpg", "other/a.jpg"}
		for _, key := range bad {
			fake := &fakeS3{}
			st := mustNewStore(t, fake)
			if err := st.Delete(t.Context(), key); !errors.Is(err, ErrBadPhoto) {
				t.Fatalf("Delete(%q) err = %v, want ErrBadPhoto", key, err)
			}
			if fake.deleteIn != nil {
				t.Fatalf("Delete(%q) unexpectedly called DeleteObject", key)
			}
		}
	})

	t.Run("delete error propagates", func(t *testing.T) {
		t.Parallel()
		boom := errors.New("delete failed")
		fake := &fakeS3{deleteErr: boom}
		st := mustNewStore(t, fake)

		if err := st.Delete(t.Context(), "media/abc.jpg"); !errors.Is(err, boom) || err.Error() == boom.Error() {
			t.Fatalf("err = %v, want wrapped %v", err, boom)
		}
	})
}

func makeTestImage(w, h int) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			img.SetRGBA(x, y, color.RGBA{R: uint8(x * 40), G: uint8(y * 80), B: 120, A: 255})
		}
	}
	return img
}

func makeTestJPEG(t *testing.T, w, h int) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, makeTestImage(w, h), &jpeg.Options{Quality: 85}); err != nil {
		t.Fatalf("encode jpeg: %v", err)
	}
	return buf.Bytes()
}

func makeTestJPEGWithEXIF(t *testing.T, w, h int, orientation uint16, comment string) []byte {
	t.Helper()
	base := makeTestJPEG(t, w, h)

	var tiff bytes.Buffer
	tiff.WriteString("II")
	_ = binary.Write(&tiff, binary.LittleEndian, uint16(42))
	_ = binary.Write(&tiff, binary.LittleEndian, uint32(8))
	// IFD0: 2 entries (Orientation + ImageDescription) + 4-byte next-IFD pointer (0).
	_ = binary.Write(&tiff, binary.LittleEndian, uint16(2))
	// Entry 1: Orientation (0x0112), SHORT (3), count 1, inline value.
	_ = binary.Write(&tiff, binary.LittleEndian, uint16(0x0112))
	_ = binary.Write(&tiff, binary.LittleEndian, uint16(3))
	_ = binary.Write(&tiff, binary.LittleEndian, uint32(1))
	_ = binary.Write(&tiff, binary.LittleEndian, orientation)
	_ = binary.Write(&tiff, binary.LittleEndian, uint16(0))
	// Entry 2: ImageDescription (0x010E), ASCII (2), offset right after IFD0 (8 + 2 + 24 + 4 = 38).
	commentBytes := append([]byte(comment), 0)
	_ = binary.Write(&tiff, binary.LittleEndian, uint16(0x010E))
	_ = binary.Write(&tiff, binary.LittleEndian, uint16(2))
	_ = binary.Write(&tiff, binary.LittleEndian, uint32(len(commentBytes)))
	_ = binary.Write(&tiff, binary.LittleEndian, uint32(38))
	_ = binary.Write(&tiff, binary.LittleEndian, uint32(0))
	tiff.Write(commentBytes)

	payload := append([]byte("Exif\x00\x00"), tiff.Bytes()...)
	var out bytes.Buffer
	out.Write(base[:2]) // SOI (0xFF 0xD8)
	out.Write([]byte{0xFF, 0xE1})
	_ = binary.Write(&out, binary.BigEndian, uint16(len(payload)+2))
	out.Write(payload)
	out.Write(base[2:])
	return out.Bytes()
}

func makeTestPNG(t *testing.T, w, h int) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := png.Encode(&buf, makeTestImage(w, h)); err != nil {
		t.Fatalf("encode png: %v", err)
	}
	return buf.Bytes()
}

func makePNGChunk(typ string, data []byte) []byte {
	var buf bytes.Buffer
	_ = binary.Write(&buf, binary.BigEndian, uint32(len(data)))
	buf.WriteString(typ)
	buf.Write(data)
	crc := crc32.NewIEEE()
	_, _ = crc.Write([]byte(typ))
	_, _ = crc.Write(data)
	_ = binary.Write(&buf, binary.BigEndian, crc.Sum32())
	return buf.Bytes()
}

func makeTestPNGWithText(t *testing.T, w, h int, secret string) []byte {
	t.Helper()
	base := makeTestPNG(t, w, h)
	const iendLen = 12
	chunk := makePNGChunk("tEXt", append([]byte("Comment\x00"), []byte(secret)...))
	var out bytes.Buffer
	out.Write(base[:len(base)-iendLen])
	out.Write(chunk)
	out.Write(base[len(base)-iendLen:])
	return out.Bytes()
}

func makeDecompressionBombPNG(w, h int) []byte {
	var ihdr bytes.Buffer
	_ = binary.Write(&ihdr, binary.BigEndian, uint32(w))
	_ = binary.Write(&ihdr, binary.BigEndian, uint32(h))
	ihdr.Write([]byte{8, 6, 0, 0, 0}) // 8-bit RGBA

	var out bytes.Buffer
	out.Write([]byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n'})
	out.Write(makePNGChunk("IHDR", ihdr.Bytes()))
	out.Write(makePNGChunk("IEND", nil))
	return out.Bytes()
}

// makeTestWebP constructs a minimal valid 1x1 lossless WebP (VP8L) with RGBA color (r, g, b, a).
func makeTestWebP(r, g, b, a uint8) []byte {
	var bits uint64
	var nbits uint
	var stream []byte
	writeBits := func(v uint64, n uint) {
		bits |= v << nbits
		nbits += n
		for nbits >= 8 {
			stream = append(stream, byte(bits&0xff))
			bits >>= 8
			nbits -= 8
		}
	}
	writeBits(0, 1) // has_transform = 0
	writeBits(0, 1) // color_cache_used = 0
	writeBits(0, 1) // use_meta_huffman = 0
	for _, sym := range []uint8{g, r, b, a} {
		writeBits(1, 1) // simple prefix code
		writeBits(0, 1) // 1 symbol
		writeBits(1, 1) // 8-bit symbol
		writeBits(uint64(sym), 8)
	}
	// Distance code: 1 symbol (0) encoded in 1 bit.
	writeBits(1, 1)
	writeBits(0, 1)
	writeBits(0, 1)
	writeBits(0, 1)
	if nbits > 0 {
		stream = append(stream, byte(bits&0xff))
	}

	var vp8l bytes.Buffer
	vp8l.WriteByte(0x2f) // VP8L signature
	var header uint32
	if a < 255 {
		header |= 1 << 28 // alpha_is_used
	}
	_ = binary.Write(&vp8l, binary.LittleEndian, header)
	vp8l.Write(stream)

	vp8lBytes := vp8l.Bytes()
	var out bytes.Buffer
	out.WriteString("RIFF")
	riffSize := uint32(4 + 8 + len(vp8lBytes) + (len(vp8lBytes) & 1))
	_ = binary.Write(&out, binary.LittleEndian, riffSize)
	out.WriteString("WEBP")
	out.WriteString("VP8L")
	_ = binary.Write(&out, binary.LittleEndian, uint32(len(vp8lBytes)))
	out.Write(vp8lBytes)
	if len(vp8lBytes)%2 == 1 {
		out.WriteByte(0)
	}
	return out.Bytes()
}
