package app

import (
	"context"
	"errors"

	"github.com/dnlaxe/pyeonhee/backend/internal/photo"
)

// PhotoStore defines the S3 photo upload lifecycle required by [App].
type PhotoStore interface {
	// PresignUpload validates spec and returns the target media key and presigned upload URL.
	PresignUpload(ctx context.Context, spec photo.Spec) (mediaKey string, upload photo.Upload, err error)

	// CheckUpload verifies the uploaded temporary object for mediaKey.
	CheckUpload(ctx context.Context, mediaKey string) error

	// Promote publishes the validated temporary object for mediaKey to public media storage.
	Promote(ctx context.Context, mediaKey string) error
}

type createListingResponse struct {
	ID      string         `json:"id"`
	Uploads []photo.Upload `json:"uploads,omitempty"`
}

func (a *App) presignPhotos(ctx context.Context, specs []photo.Spec) ([]string, []photo.Upload, error) {
	if len(specs) == 0 {
		return nil, nil, nil
	}
	if a.photos == nil {
		return nil, nil, errors.New("UPLOADS_BUCKET not set")
	}
	keys := make([]string, 0, len(specs))
	uploads := make([]photo.Upload, 0, len(specs))
	for _, spec := range specs {
		key, upload, err := a.photos.PresignUpload(ctx, spec)
		if err != nil {
			return nil, nil, err
		}
		keys = append(keys, key)
		uploads = append(uploads, upload)
	}
	return keys, uploads, nil
}
