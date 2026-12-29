package app

import (
	"context"
	"errors"

	"github.com/dnlaxe/pyeonhee/backend/internal/photo"
)

type PhotoStore interface {
	PresignUpload(ctx context.Context, spec photo.Spec) (mediaKey string, upload photo.Upload, err error)
	CheckUpload(ctx context.Context, mediaKey string) (photo.Image, error)
	Promote(ctx context.Context, mediaKey string, retention photo.Retention) error
	Delete(ctx context.Context, mediaKey string) error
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
