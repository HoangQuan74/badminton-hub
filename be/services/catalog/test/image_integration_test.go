package test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net"
	"os"
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	awsConfig "github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/credentials"
	awsS3 "github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/kainguyen/badminton-hub/be/platform/grpc/authcontext"
	courtDomain "github.com/kainguyen/badminton-hub/be/services/catalog/internal/domain/court"
	imageDomain "github.com/kainguyen/badminton-hub/be/services/catalog/internal/domain/image"
	catalogException "github.com/kainguyen/badminton-hub/be/services/catalog/internal/exception"
	"github.com/kainguyen/badminton-hub/be/services/catalog/internal/model"
	s3store "github.com/kainguyen/badminton-hub/be/services/catalog/internal/repository/objectstore/s3"
	courtPostgres "github.com/kainguyen/badminton-hub/be/services/catalog/internal/repository/postgres/court"
	imagePostgres "github.com/kainguyen/badminton-hub/be/services/catalog/internal/repository/postgres/image"
	courtGRPC "github.com/kainguyen/badminton-hub/be/services/catalog/internal/transport/grpc/court"
	grpcHelper "github.com/kainguyen/badminton-hub/be/services/catalog/internal/transport/grpc/helper"
	imageGRPC "github.com/kainguyen/badminton-hub/be/services/catalog/internal/transport/grpc/image"
	authV1 "github.com/kainguyen/badminton-hub/contracts/auth/v1"
	catalogV2 "github.com/kainguyen/badminton-hub/contracts/gen/catalog/v2"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/test/bufconn"
)

// Both services must be disposable: this test inserts venue and image records.
func TestImagePostgresS3Integration(t *testing.T) {
	databaseURL, endpoint := os.Getenv("TEST_CATALOG_DATABASE_URL"), os.Getenv("TEST_CATALOG_S3_ENDPOINT")
	if databaseURL == "" || endpoint == "" {
		t.Skip("dedicated Catalog PostgreSQL and S3 test services are required")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	pool, err := pgxpool.New(ctx, databaseURL)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	provisionTestBucket(t, ctx, endpoint)
	courtRepository := courtPostgres.NewRepository(pool)
	imageRepository := imagePostgres.NewRepository(pool)
	store, err := s3store.New(ctx, s3store.Config{Bucket: "catalog-test", Region: "us-east-1", Endpoint: endpoint, AccessKey: "catalogtest", SecretKey: "catalogtest"})
	if err != nil {
		t.Fatal(err)
	}
	service := imageDomain.NewService(imageRepository, store)
	owner := ownerActor("20000000-0000-4000-8000-000000000001", "10000000-0000-4000-8000-000000000001")
	staff := ownerActor("20000000-0000-4000-8000-000000000001", "10000000-0000-4000-8000-000000000001")
	staff.VenueScopes[0].Role = "tenant_staff"
	outsider := model.Actor{ID: "outsider"}
	published := "20000000-0000-4000-8000-000000000001"
	content := samplePNG(t)
	ownerCtx := metadata.NewIncomingContext(ctx, metadata.Pairs("authorization", "Bearer owner"))
	staffCtx := metadata.NewIncomingContext(ctx, metadata.Pairs("authorization", "Bearer staff"))
	outsiderCtx := metadata.NewIncomingContext(ctx, metadata.Pairs("authorization", "Bearer outsider"))
	if _, err := service.UploadVenueImage(staffCtx, staff, published, content); !errors.Is(err, catalogException.ErrForbidden) {
		t.Fatalf("staff upload error = %v", err)
	}
	uploaded, err := service.UploadVenueImage(ownerCtx, owner, published, content)
	if err != nil {
		t.Fatalf("upload published image: %v", err)
	}
	item, actual, err := service.GetVenueImageContent(ctx, uploaded.ID)
	if err != nil || item.ContentType != "image/png" || !bytes.Equal(actual, content) {
		t.Fatalf("get public image: %#v, %v", item, err)
	}
	if _, _, err := service.GetTenantVenueImage(outsiderCtx, outsider, uploaded.ID); !errors.Is(err, catalogException.ErrNotFound) {
		t.Fatalf("outsider get = %v", err)
	}
	privateVenueID := uuid.NewString()
	privateOwner := ownerActor(privateVenueID, "10000000-0000-4000-8000-000000000001")
	privateImage, err := service.UploadVenueImage(ownerCtx, privateOwner, privateVenueID, content)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := service.GetTenantVenueImage(ownerCtx, owner, privateImage.ID); !errors.Is(err, catalogException.ErrNotFound) {
		t.Fatalf("image outside actor scope: %v", err)
	}

	// Exercise actual gRPC serialization and authorization metadata with real PostgreSQL and S3.
	listener := bufconn.Listen(4 * 1024 * 1024)
	codec, err := authcontext.NewCodec(testContextSecret, "user-gateway", "catalog")
	if err != nil {
		t.Fatal(err)
	}
	grpcServer := grpc.NewServer(grpc.ChainUnaryInterceptor(codec.UnaryServerInterceptor()))
	catalogV2.RegisterCatalogCourtServiceServer(grpcServer, courtGRPC.NewCourtServer(courtDomain.NewService(courtRepository), grpcHelper.NewAuthorizer()))
	catalogV2.RegisterCatalogImageServiceServer(grpcServer, imageGRPC.NewImageServer(service, grpcHelper.NewAuthorizer()))
	go func() { _ = grpcServer.Serve(listener) }()
	defer grpcServer.Stop()
	connection, err := grpc.NewClient("passthrough:///catalog-test", grpc.WithTransportCredentials(insecure.NewCredentials()), grpc.WithContextDialer(func(context.Context, string) (net.Conn, error) { return listener.Dial() }))
	if err != nil {
		t.Fatal(err)
	}
	defer connection.Close()
	client := catalogV2.NewCatalogImageServiceClient(connection)
	payload, err := json.Marshal(authV1.Snapshot{Version: authV1.SnapshotVersion, VenueScopes: []authV1.VenueScope{{VenueID: published, OrganizationID: "10000000-0000-4000-8000-000000000001", Role: "tenant_owner"}}})
	if err != nil {
		t.Fatal(err)
	}
	authCtx, err := codec.OutgoingContext(ctx, owner.ID, payload, time.Time{})
	if err != nil {
		t.Fatal(err)
	}
	response, err := client.UploadVenueImage(authCtx, &catalogV2.UploadVenueImageRequest{VenueId: published, Content: content})
	if err != nil {
		t.Fatalf("gRPC upload: %v", err)
	}
	read, err := client.GetVenueImageContent(authCtx, &catalogV2.GetVenueImageRequest{ImageId: response.GetImage().GetId()})
	if err != nil || read.GetContentType() != "image/png" || !bytes.Equal(read.GetContent(), content) {
		t.Fatalf("gRPC public image: %v", err)
	}
}

func provisionTestBucket(t *testing.T, ctx context.Context, endpoint string) {
	t.Helper()
	if os.Getenv("TEST_CATALOG_S3_ALLOW_BUCKET_CREATE") != "1" {
		return
	}

	configuration, err := awsConfig.LoadDefaultConfig(ctx,
		awsConfig.WithRegion("us-east-1"),
		awsConfig.WithCredentialsProvider(credentials.NewStaticCredentialsProvider("catalogtest", "catalogtest", "")),
	)
	if err != nil {
		t.Fatal(err)
	}
	client := awsS3.NewFromConfig(configuration, func(options *awsS3.Options) {
		options.BaseEndpoint = aws.String(endpoint)
		options.UsePathStyle = true
	})
	if _, err := client.HeadBucket(ctx, &awsS3.HeadBucketInput{Bucket: aws.String("catalog-test")}); err == nil {
		return
	}
	if _, err := client.CreateBucket(ctx, &awsS3.CreateBucketInput{Bucket: aws.String("catalog-test")}); err != nil {
		t.Fatalf("provision disposable test bucket: %v", err)
	}
}
