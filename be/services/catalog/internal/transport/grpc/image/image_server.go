package imagegrpc

import (
	"context"

	"github.com/kainguyen/badminton-hub/be/services/catalog/internal/model"
	grpcHelper "github.com/kainguyen/badminton-hub/be/services/catalog/internal/transport/grpc/helper"
	catalogV2 "github.com/kainguyen/badminton-hub/contracts/gen/catalog/v2"
)

type ImageService interface {
	GetVenueImageMetadata(ctx context.Context, imageID string) (model.VenueImage, error)
	UploadVenueImage(ctx context.Context, actor model.Actor, venueID string, content []byte) (model.VenueImage, error)
	ListVenueImages(ctx context.Context, venueID string) ([]model.VenueImage, error)
	ListTenantVenueImages(ctx context.Context, actor model.Actor, venueID string) ([]model.VenueImage, error)
	GetVenueImageContent(ctx context.Context, imageID string) (model.VenueImage, []byte, error)
	GetTenantVenueImage(ctx context.Context, actor model.Actor, imageID string) (model.VenueImage, []byte, error)
}

type ImageServer struct {
	catalogV2.UnimplementedCatalogImageServiceServer
	service    ImageService
	authorizer grpcHelper.TenantAuthorizer
}

func NewImageServer(service ImageService, authorizer grpcHelper.TenantAuthorizer) *ImageServer {
	return &ImageServer{service: service, authorizer: authorizer}
}
