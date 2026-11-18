package courtgrpc

import (
	"time"

	"github.com/kainguyen/badminton-hub/be/services/catalog/internal/model"
	catalogV2 "github.com/kainguyen/badminton-hub/contracts/gen/catalog/v2"
)

func courtResponse(value model.Court) *catalogV2.CourtResponse {
	return &catalogV2.CourtResponse{Court: mapCourt(value)}
}

func courtListResponse(values []model.Court) *catalogV2.ListCourtsResponse {
	return &catalogV2.ListCourtsResponse{Items: mapCourts(values)}
}

func archivedCourtResponse(value model.Court) *catalogV2.ArchiveCourtResponse {
	return &catalogV2.ArchiveCourtResponse{Court: mapCourt(value)}
}

func mapCourts(values []model.Court) []*catalogV2.Court {
	items := make([]*catalogV2.Court, 0, len(values))
	for _, value := range values {
		items = append(items, mapCourt(value))
	}
	return items
}

func mapCourt(value model.Court) *catalogV2.Court {
	return &catalogV2.Court{
		Id:                  value.ID,
		VenueId:             value.VenueID,
		OrganizationId:      value.OrganizationID,
		Name:                value.Name,
		Status:              value.Status,
		SlotIntervalMinutes: value.SlotIntervalMinutes,
		CreatedAt:           value.CreatedAt.UTC().Format(time.RFC3339Nano),
		UpdatedAt:           value.UpdatedAt.UTC().Format(time.RFC3339Nano),
	}
}
