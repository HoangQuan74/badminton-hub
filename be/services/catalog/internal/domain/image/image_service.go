package image

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	imageCodec "image"
	_ "image/jpeg"
	_ "image/png"
	"log/slog"
	"strings"

	"github.com/google/uuid"
	"github.com/kainguyen/badminton-hub/be/services/catalog/internal/constant"
	"github.com/kainguyen/badminton-hub/be/services/catalog/internal/domain/access"
	catalogException "github.com/kainguyen/badminton-hub/be/services/catalog/internal/exception"
	"github.com/kainguyen/badminton-hub/be/services/catalog/internal/model"
)

type Service struct {
	repository ImageRepository
	store      ImageStore
}

func NewService(repository ImageRepository, store ImageStore) *Service {
	return &Service{
		repository: repository,
		store:      store,
	}
}

func (s *Service) UploadVenueImage(ctx context.Context, actor model.Actor, venueID string, content []byte) (model.VenueImage, error) {
	if strings.TrimSpace(actor.ID) == "" {
		return model.VenueImage{}, catalogException.ErrForbidden
	}

	if _, err := access.RequireVenue(actor, venueID, true); err != nil {
		return model.VenueImage{}, err
	}

	contentType, extension, err := validateImage(content)
	if err != nil {
		return model.VenueImage{}, err
	}

	// Use server-generated keys; no user-provided filename reaches object storage.
	imageID := uuid.NewString()
	item := model.VenueImage{
		ID:          imageID,
		VenueID:     venueID,
		ObjectKey:   "venues/" + venueID + "/" + imageID + extension,
		ContentType: contentType,
		SizeBytes:   int32(len(content)),
	}
	storeCtx, cancel := context.WithTimeout(ctx, constant.ImageStoreTimeout)
	defer cancel()
	if err := s.store.Put(
		storeCtx,
		item.ObjectKey,
		item.ContentType,
		content,
	); err != nil {
		s.cleanup(item)
		return model.VenueImage{}, fmt.Errorf(
			"%w: store venue image: %v",
			catalogException.ErrImageStorage,
			err,
		)
	}

	// The accepted access snapshot remains authoritative for this request.
	saved, err := s.repository.CreateVenueImage(ctx, item)
	if err != nil {
		s.cleanup(item)
		return model.VenueImage{}, err
	}

	return saved, nil
}

func (s *Service) ListVenueImages(ctx context.Context, venueID string) ([]model.VenueImage, error) {
	return s.repository.ListVenueImages(ctx, venueID)
}

// GetVenueImageMetadata lets Gateway resolve the owning venue before exposing content.
func (s *Service) GetVenueImageMetadata(ctx context.Context, imageID string) (model.VenueImage, error) {
	return s.repository.GetVenueImage(ctx, imageID)
}

func (s *Service) ListTenantVenueImages(ctx context.Context, actor model.Actor, venueID string) ([]model.VenueImage, error) {
	if strings.TrimSpace(actor.ID) == "" {
		return nil, catalogException.ErrForbidden
	}

	if _, err := access.RequireVenue(actor, venueID, false); err != nil {
		return nil, err
	}

	return s.repository.ListVenueImages(ctx, venueID)
}

func (s *Service) GetVenueImageContent(ctx context.Context, imageID string) (model.VenueImage, []byte, error) {
	item, err := s.repository.GetVenueImage(ctx, imageID)
	if err != nil {
		return model.VenueImage{}, nil, err
	}

	return s.get(ctx, item)
}

func (s *Service) GetTenantVenueImage(ctx context.Context, actor model.Actor, imageID string) (model.VenueImage, []byte, error) {
	if strings.TrimSpace(actor.ID) == "" {
		return model.VenueImage{}, nil, catalogException.ErrForbidden
	}

	item, err := s.repository.GetVenueImage(ctx, imageID)
	if err != nil {
		return model.VenueImage{}, nil, err
	}

	_, err = access.RequireVenue(actor, item.VenueID, false)
	if errors.Is(err, catalogException.ErrForbidden) {
		return model.VenueImage{}, nil, catalogException.ErrNotFound
	}
	if err != nil {
		return model.VenueImage{}, nil, err
	}

	return s.get(ctx, item)
}

func (s *Service) get(ctx context.Context, item model.VenueImage) (model.VenueImage, []byte, error) {
	storeCtx, cancel := context.WithTimeout(ctx, constant.ImageStoreTimeout)
	defer cancel()
	content, err := s.store.Get(
		storeCtx,
		item.ObjectKey,
		constant.MaxVenueImageBytes,
	)
	if err != nil {
		return model.VenueImage{}, nil, fmt.Errorf(
			"%w: read venue image: %v",
			catalogException.ErrImageStorage,
			err,
		)
	}

	return item, content, nil
}

func validateImage(content []byte) (string, string, error) {
	if len(content) == 0 || len(content) > constant.MaxVenueImageBytes {
		return "", "", catalogException.ErrInvalidInput
	}

	config, format, err := imageCodec.DecodeConfig(bytes.NewReader(content))
	if err != nil || config.Width <= 0 || config.Height <= 0 || int64(config.Width)*int64(config.Height) > constant.MaxVenueImagePixels {
		return "", "", catalogException.ErrInvalidInput
	}

	switch format {
	case "jpeg", "png":
		if _, _, err := imageCodec.Decode(bytes.NewReader(content)); err != nil {
			return "", "", catalogException.ErrInvalidInput
		}
	default:
		return "", "", catalogException.ErrInvalidInput
	}

	if format == "jpeg" {
		return "image/jpeg", ".jpg", nil
	}

	return "image/png", ".png", nil
}

func (s *Service) cleanup(item model.VenueImage) {
	ctx, cancel := context.WithTimeout(context.Background(), constant.ImageCleanupTimeout)
	defer cancel()
	if err := s.store.Delete(ctx, item.ObjectKey); err != nil {
		slog.Error(
			"venue image cleanup failed",
			"image_id",
			item.ID,
			"error",
			err,
		)
	}
}
