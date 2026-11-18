package imagegrpc

import (
	"time"

	"github.com/kainguyen/badminton-hub/be/services/catalog/internal/model"
	catalogV2 "github.com/kainguyen/badminton-hub/contracts/gen/catalog/v2"
)

func mapImages(items []model.VenueImage) []*catalogV2.VenueImage {
	result := make([]*catalogV2.VenueImage, 0, len(items))
	for _, item := range items {
		result = append(result, mapImage(item))
	}
	return result
}

func mapImage(item model.VenueImage) *catalogV2.VenueImage {
	return &catalogV2.VenueImage{
		Id:          item.ID,
		VenueId:     item.VenueID,
		ContentType: item.ContentType,
		SizeBytes:   item.SizeBytes,
		CreatedAt:   item.CreatedAt.UTC().Format(time.RFC3339Nano),
	}
}
