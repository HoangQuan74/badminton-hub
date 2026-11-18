package courtgrpc

import (
	"context"

	courtDomain "github.com/kainguyen/badminton-hub/be/services/catalog/internal/domain/court"
	catalogException "github.com/kainguyen/badminton-hub/be/services/catalog/internal/exception"
	catalogV2 "github.com/kainguyen/badminton-hub/contracts/gen/catalog/v2"
)

func (s *CourtServer) ListActiveVenueCourts(
	ctx context.Context,
	request *catalogV2.ListActiveVenueCourtsRequest,
) (*catalogV2.ListCourtsResponse, error) {
	courts, err := s.service.ListActiveVenueCourts(ctx, request.GetVenueId(), request.GetOrganizationId())
	if err != nil {
		return nil, catalogException.GRPCMapper.Map(err)
	}

	return courtListResponse(courts), nil
}

func (s *CourtServer) ListTenantCourts(
	ctx context.Context,
	request *catalogV2.ListTenantCourtsRequest,
) (*catalogV2.ListCourtsResponse, error) {
	// Verify the authenticated actor.
	actor, err := s.authorizer.RequireTenantActor(ctx)
	if err != nil {
		return nil, err
	}

	courts, err := s.service.ListTenantCourts(ctx, actor, request.GetVenueId())
	if err != nil {
		return nil, catalogException.GRPCMapper.Map(err)
	}

	return courtListResponse(courts), nil
}

func (s *CourtServer) CreateCourt(ctx context.Context, request *catalogV2.CreateCourtRequest) (*catalogV2.CourtResponse, error) {
	// Verify the authenticated actor.
	actor, err := s.authorizer.RequireTenantActor(ctx)
	if err != nil {
		return nil, err
	}

	input := courtDomain.CreateCourtInput{
		Name:                request.GetName(),
		SlotIntervalMinutes: request.GetSlotIntervalMinutes(),
	}

	court, err := s.service.CreateCourt(ctx, actor, request.GetVenueId(), input)
	if err != nil {
		return nil, catalogException.GRPCMapper.Map(err)
	}

	return courtResponse(court), nil
}

func (s *CourtServer) UpdateCourt(ctx context.Context, request *catalogV2.UpdateCourtRequest) (*catalogV2.CourtResponse, error) {
	// Verify the authenticated actor.
	actor, err := s.authorizer.RequireTenantActor(ctx)
	if err != nil {
		return nil, err
	}

	input := courtDomain.UpdateCourtInput{
		Name:                request.GetName(),
		SlotIntervalMinutes: request.GetSlotIntervalMinutes(),
		Status:              request.GetStatus(),
	}

	court, err := s.service.UpdateCourt(ctx, actor, request.GetCourtId(), input)
	if err != nil {
		return nil, catalogException.GRPCMapper.Map(err)
	}

	return courtResponse(court), nil
}

func (s *CourtServer) ArchiveCourt(ctx context.Context, request *catalogV2.ArchiveCourtRequest) (*catalogV2.ArchiveCourtResponse, error) {
	// Verify the authenticated actor.
	actor, err := s.authorizer.RequireTenantActor(ctx)
	if err != nil {
		return nil, err
	}

	court, err := s.service.ArchiveCourt(ctx, actor, request.GetCourtId())
	if err != nil {
		return nil, catalogException.GRPCMapper.Map(err)
	}

	return archivedCourtResponse(court), nil
}

func (s *CourtServer) GetTenantCourt(ctx context.Context, request *catalogV2.GetTenantCourtRequest) (*catalogV2.CourtResponse, error) {
	// Verify the authenticated actor.
	actor, err := s.authorizer.RequireTenantActor(ctx)
	if err != nil {
		return nil, err
	}

	court, err := s.service.GetTenantCourt(ctx, actor, request.GetCourtId())
	if err != nil {
		return nil, catalogException.GRPCMapper.Map(err)
	}

	return courtResponse(court), nil
}
