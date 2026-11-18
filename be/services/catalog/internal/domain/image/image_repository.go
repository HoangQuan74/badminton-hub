package image

import (
	"context"

	"github.com/kainguyen/badminton-hub/be/services/catalog/internal/model"
)

type ImageRepository interface {
	CreateVenueImage(ctx context.Context, image model.VenueImage) (model.VenueImage, error)
	ListVenueImages(ctx context.Context, venueID string) ([]model.VenueImage, error)
	GetVenueImage(ctx context.Context, imageID string) (model.VenueImage, error)
}

type ImageStore interface {
	Put(ctx context.Context, key, contentType string, content []byte) error
	Get(ctx context.Context, key string, maxBytes int64) ([]byte, error)
	Delete(ctx context.Context, key string) error
}
