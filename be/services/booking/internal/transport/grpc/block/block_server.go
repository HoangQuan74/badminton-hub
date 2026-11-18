package blockgrpc

import (
	"context"
	"time"

	blockDomain "github.com/kainguyen/badminton-hub/be/services/booking/internal/domain/block"
	bookingException "github.com/kainguyen/badminton-hub/be/services/booking/internal/exception"
	"github.com/kainguyen/badminton-hub/be/services/booking/internal/model"
	grpcHelper "github.com/kainguyen/badminton-hub/be/services/booking/internal/transport/grpc/helper"
	bookingV1 "github.com/kainguyen/badminton-hub/contracts/gen/booking/v1"
)

type BlockService interface {
	CreateBlock(ctx context.Context, actor model.Actor, input blockDomain.CreateBlockInput) (model.CourtBlock, bool, error)
	ListBlocks(ctx context.Context, actor model.Actor, venueID, localDate string) ([]model.CourtBlock, error)
	ReleaseBlock(ctx context.Context, actor model.Actor, blockID string) (model.CourtBlock, error)
}

type BlockServer struct {
	bookingV1.UnimplementedBookingBlockServiceServer
	service    BlockService
	authorizer grpcHelper.TenantAuthorizer
}

func NewBlockServer(service BlockService, authorizer grpcHelper.TenantAuthorizer) *BlockServer {
	return &BlockServer{service: service, authorizer: authorizer}
}

func (s *BlockServer) ListCourtBlocks(ctx context.Context, request *bookingV1.ListCourtBlocksRequest) (*bookingV1.ListCourtBlocksResponse, error) {
	actor, err := s.authorizer.RequireTenantActor(ctx)
	if err != nil {
		return nil, err
	}
	blocks, err := s.service.ListBlocks(ctx, actor, request.GetVenueId(), request.GetLocalDate())
	if err != nil {
		return nil, bookingException.MapBlockError(err)
	}
	items := make([]*bookingV1.CourtBlock, 0, len(blocks))
	for _, block := range blocks {
		items = append(items, blockMessage(block))
	}
	return &bookingV1.ListCourtBlocksResponse{Items: items}, nil
}

func (s *BlockServer) CreateCourtBlock(ctx context.Context, request *bookingV1.CreateCourtBlockRequest) (*bookingV1.CourtBlockResponse, error) {
	actor, err := s.authorizer.RequireTenantActor(ctx)
	if err != nil {
		return nil, err
	}
	block, _, err := s.service.CreateBlock(ctx, actor, blockDomain.CreateBlockInput{
		CourtID:        request.GetCourtId(),
		LocalDate:      request.GetLocalDate(),
		StartMinute:    request.GetStartMinute(),
		EndMinute:      request.GetEndMinute(),
		Reason:         request.GetReason(),
		Note:           request.GetNote(),
		IdempotencyKey: request.GetIdempotencyKey(),
	})
	if err != nil {
		return nil, bookingException.MapBlockError(err)
	}
	return &bookingV1.CourtBlockResponse{Block: blockMessage(block)}, nil
}

func (s *BlockServer) ReleaseCourtBlock(ctx context.Context, request *bookingV1.ReleaseCourtBlockRequest) (*bookingV1.CourtBlockResponse, error) {
	actor, err := s.authorizer.RequireTenantActor(ctx)
	if err != nil {
		return nil, err
	}
	block, err := s.service.ReleaseBlock(ctx, actor, request.GetBlockId())
	if err != nil {
		return nil, bookingException.MapBlockError(err)
	}
	return &bookingV1.CourtBlockResponse{Block: blockMessage(block)}, nil
}

func blockMessage(value model.CourtBlock) *bookingV1.CourtBlock {
	message := &bookingV1.CourtBlock{
		Id:             value.ID,
		CourtId:        value.CourtID,
		VenueId:        value.VenueID,
		OrganizationId: value.OrganizationID,
		StartsAt:       value.StartsAt.UTC().Format(time.RFC3339),
		EndsAt:         value.EndsAt.UTC().Format(time.RFC3339),
		LocalDate:      value.LocalDate,
		StartMinute:    value.StartMinute,
		EndMinute:      value.EndMinute,
		Reason:         value.Reason,
		Note:           value.Note,
		Active:         value.Active,
		CreatedBy:      value.CreatedBy,
		CreatedAt:      value.CreatedAt.UTC().Format(time.RFC3339),
	}
	if value.ReleasedAt != nil {
		message.ReleasedAt = value.ReleasedAt.UTC().Format(time.RFC3339)
	}
	return message
}
