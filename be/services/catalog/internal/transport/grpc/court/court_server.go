package courtgrpc

import (
	"context"

	courtDomain "github.com/kainguyen/badminton-hub/be/services/catalog/internal/domain/court"
	"github.com/kainguyen/badminton-hub/be/services/catalog/internal/model"
	grpcHelper "github.com/kainguyen/badminton-hub/be/services/catalog/internal/transport/grpc/helper"
	catalogV2 "github.com/kainguyen/badminton-hub/contracts/gen/catalog/v2"
)

type CourtService interface {
	ListActiveVenueCourts(ctx context.Context, venueID, organizationID string) ([]model.Court, error)
	ListTenantCourts(ctx context.Context, actor model.Actor, venueID string) ([]model.Court, error)
	GetTenantCourt(ctx context.Context, actor model.Actor, courtID string) (model.Court, error)
	CreateCourt(ctx context.Context, actor model.Actor, venueID string, input courtDomain.CreateCourtInput) (model.Court, error)
	UpdateCourt(ctx context.Context, actor model.Actor, courtID string, input courtDomain.UpdateCourtInput) (model.Court, error)
	ArchiveCourt(ctx context.Context, actor model.Actor, courtID string) (model.Court, error)
}

type CourtServer struct {
	catalogV2.UnimplementedCatalogCourtServiceServer
	service    CourtService
	authorizer grpcHelper.TenantAuthorizer
}

func NewCourtServer(service CourtService, authorizer grpcHelper.TenantAuthorizer) *CourtServer {
	return &CourtServer{service: service, authorizer: authorizer}
}
