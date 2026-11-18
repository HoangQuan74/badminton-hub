package venuegrpc

import (
	"context"

	identityException "github.com/kainguyen/badminton-hub/be/services/identity/internal/exception"
	identityV1 "github.com/kainguyen/badminton-hub/contracts/gen/identity/v1"
)

func (s *VenueServer) SubmitVenue(ctx context.Context, req *identityV1.TenantSubmitVenueRequest) (*identityV1.TenantVenueResponse, error) {
	actor, err := s.actor(ctx, req.GetAccessToken(), true)
	if err != nil {
		return nil, err
	}
	item, err := s.service.SubmitVenue(ctx, actor, req.GetVenueId())
	if err != nil {
		return nil, identityException.TenantGRPCMapper.Map(err)
	}
	return &identityV1.TenantVenueResponse{Venue: venueResponse(item)}, nil
}

func (s *VenueServer) ListVenueReviews(ctx context.Context, req *identityV1.TenantListVenueReviewsRequest) (*identityV1.TenantVenuesResponse, error) {
	if _, err := s.admins.RequireAdmin(ctx, req.GetAccessToken()); err != nil {
		return nil, identityException.TenantGRPCMapper.Map(err)
	}
	rows, err := s.service.ListVenuesForReview(ctx, req.GetStatus())
	if err != nil {
		return nil, identityException.TenantGRPCMapper.Map(err)
	}
	return &identityV1.TenantVenuesResponse{Items: mapVenues(rows)}, nil
}

func (s *VenueServer) ReviewVenue(ctx context.Context, req *identityV1.TenantReviewVenueRequest) (*identityV1.TenantVenueResponse, error) {
	admin, err := s.admins.RequireAdmin(ctx, req.GetAccessToken())
	if err != nil {
		return nil, identityException.TenantGRPCMapper.Map(err)
	}
	item, err := s.service.ReviewVenue(ctx, admin.ID, req.GetVenueId(), req.GetDecision(), req.GetNote())
	if err != nil {
		return nil, identityException.TenantGRPCMapper.Map(err)
	}
	return &identityV1.TenantVenueResponse{Venue: venueResponse(item)}, nil
}

func (s *VenueServer) SearchPublicVenues(ctx context.Context, req *identityV1.TenantSearchPublicVenuesRequest) (*identityV1.TenantVenuesResponse, error) {
	rows, err := s.service.SearchPublicVenues(ctx, req.GetQuery())
	if err != nil {
		return nil, identityException.TenantGRPCMapper.Map(err)
	}
	return &identityV1.TenantVenuesResponse{Items: mapVenues(rows)}, nil
}
