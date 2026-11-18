package imagegrpc

import (
	"context"

	catalogException "github.com/kainguyen/badminton-hub/be/services/catalog/internal/exception"
	catalogV2 "github.com/kainguyen/badminton-hub/contracts/gen/catalog/v2"
)

func (s *ImageServer) GetVenueImageMetadata(ctx context.Context, request *catalogV2.GetVenueImageRequest) (*catalogV2.VenueImageResponse, error) {
	if s.service == nil {
		return nil, catalogException.ErrGRPCImageStorageUnavailable
	}

	item, err := s.service.GetVenueImageMetadata(ctx, request.GetImageId())
	if err != nil {
		return nil, catalogException.GRPCMapper.Map(err)
	}

	return &catalogV2.VenueImageResponse{Image: mapImage(item)}, nil
}

func (s *ImageServer) UploadVenueImage(
	ctx context.Context,
	request *catalogV2.UploadVenueImageRequest,
) (*catalogV2.VenueImageResponse, error) {
	// Verify the authenticated actor.
	actor, err := s.authorizer.RequireTenantActor(ctx)
	if err != nil {
		return nil, err
	}

	if s.service == nil {
		return nil, catalogException.ErrGRPCImageStorageUnavailable
	}

	item, err := s.service.UploadVenueImage(ctx, actor, request.GetVenueId(), request.GetContent())
	if err != nil {
		return nil, catalogException.GRPCMapper.Map(err)
	}

	return &catalogV2.VenueImageResponse{Image: mapImage(item)}, nil
}

func (s *ImageServer) ListVenueImages(
	ctx context.Context,
	request *catalogV2.ListVenueImagesRequest,
) (*catalogV2.VenueImageListResponse, error) {
	if s.service == nil {
		return nil, catalogException.ErrGRPCImageStorageUnavailable
	}

	items, err := s.service.ListVenueImages(ctx, request.GetVenueId())
	if err != nil {
		return nil, catalogException.GRPCMapper.Map(err)
	}

	return &catalogV2.VenueImageListResponse{Items: mapImages(items)}, nil
}

func (s *ImageServer) ListTenantVenueImages(
	ctx context.Context,
	request *catalogV2.ListTenantVenueImagesRequest,
) (*catalogV2.VenueImageListResponse, error) {
	// Verify the authenticated actor.
	actor, err := s.authorizer.RequireTenantActor(ctx)
	if err != nil {
		return nil, err
	}

	if s.service == nil {
		return nil, catalogException.ErrGRPCImageStorageUnavailable
	}

	items, err := s.service.ListTenantVenueImages(ctx, actor, request.GetVenueId())
	if err != nil {
		return nil, catalogException.GRPCMapper.Map(err)
	}

	return &catalogV2.VenueImageListResponse{Items: mapImages(items)}, nil
}

func (s *ImageServer) GetVenueImageContent(
	ctx context.Context,
	request *catalogV2.GetVenueImageRequest,
) (*catalogV2.VenueImageContentResponse, error) {
	if s.service == nil {
		return nil, catalogException.ErrGRPCImageStorageUnavailable
	}

	item, content, err := s.service.GetVenueImageContent(ctx, request.GetImageId())
	if err != nil {
		return nil, catalogException.GRPCMapper.Map(err)
	}

	return &catalogV2.VenueImageContentResponse{ContentType: item.ContentType, Content: content, VenueId: item.VenueID}, nil
}

func (s *ImageServer) GetTenantVenueImage(
	ctx context.Context,
	request *catalogV2.GetVenueImageRequest,
) (*catalogV2.VenueImageContentResponse, error) {
	// Verify the authenticated actor.
	actor, err := s.authorizer.RequireTenantActor(ctx)
	if err != nil {
		return nil, err
	}

	if s.service == nil {
		return nil, catalogException.ErrGRPCImageStorageUnavailable
	}

	item, content, err := s.service.GetTenantVenueImage(ctx, actor, request.GetImageId())
	if err != nil {
		return nil, catalogException.GRPCMapper.Map(err)
	}

	return &catalogV2.VenueImageContentResponse{ContentType: item.ContentType, Content: content, VenueId: item.VenueID}, nil
}
