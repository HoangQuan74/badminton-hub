package app

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"
	catalogConfig "github.com/kainguyen/badminton-hub/be/services/catalog/config"
	courtDomain "github.com/kainguyen/badminton-hub/be/services/catalog/internal/domain/court"
	imageDomain "github.com/kainguyen/badminton-hub/be/services/catalog/internal/domain/image"
	pricingDomain "github.com/kainguyen/badminton-hub/be/services/catalog/internal/domain/pricing"
	scheduleDomain "github.com/kainguyen/badminton-hub/be/services/catalog/internal/domain/schedule"
	s3store "github.com/kainguyen/badminton-hub/be/services/catalog/internal/repository/objectstore/s3"
	courtPostgres "github.com/kainguyen/badminton-hub/be/services/catalog/internal/repository/postgres/court"
	imagePostgres "github.com/kainguyen/badminton-hub/be/services/catalog/internal/repository/postgres/image"
	schedulePostgres "github.com/kainguyen/badminton-hub/be/services/catalog/internal/repository/postgres/schedule"
	courtGRPC "github.com/kainguyen/badminton-hub/be/services/catalog/internal/transport/grpc/court"
	grpcHelper "github.com/kainguyen/badminton-hub/be/services/catalog/internal/transport/grpc/helper"
	imageGRPC "github.com/kainguyen/badminton-hub/be/services/catalog/internal/transport/grpc/image"
	scheduleGRPC "github.com/kainguyen/badminton-hub/be/services/catalog/internal/transport/grpc/schedule"
	catalogV2 "github.com/kainguyen/badminton-hub/contracts/gen/catalog/v2"
	"google.golang.org/grpc"
)

func newGRPCServices(ctx context.Context, cfg catalogConfig.Config, pool *pgxpool.Pool) (func(*grpc.Server), error) {
	courtRepository := courtPostgres.NewRepository(pool)
	courtService := courtDomain.NewService(courtRepository)

	// A nil interface represents disabled image storage at the transport boundary.
	var imageService imageGRPC.ImageService
	if cfg.S3Enabled {
		objectStore, err := s3store.New(ctx, s3store.Config{
			Bucket:    cfg.S3Bucket,
			Region:    cfg.S3Region,
			Endpoint:  cfg.S3Endpoint,
			AccessKey: cfg.S3AccessKey,
			SecretKey: cfg.S3SecretKey,
		})
		if err != nil {
			return nil, err
		}

		imageRepository := imagePostgres.NewRepository(pool)
		imageService = imageDomain.NewService(imageRepository, objectStore)
	}

	scheduleRepository := schedulePostgres.NewRepository(pool)
	scheduleService := scheduleDomain.NewService(scheduleRepository)
	pricingService := pricingDomain.NewService(scheduleRepository, courtRepository)

	authorizer := grpcHelper.NewAuthorizer()
	courtServer := courtGRPC.NewCourtServer(courtService, authorizer)
	imageServer := imageGRPC.NewImageServer(imageService, authorizer)
	scheduleServer := scheduleGRPC.NewScheduleServer(scheduleService, pricingService, authorizer)

	return func(server *grpc.Server) {
		catalogV2.RegisterCatalogCourtServiceServer(server, courtServer)
		catalogV2.RegisterCatalogImageServiceServer(server, imageServer)
		catalogV2.RegisterCatalogScheduleServiceServer(server, scheduleServer)
	}, nil
}
