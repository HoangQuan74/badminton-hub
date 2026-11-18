package handler

import (
	"io"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/kainguyen/badminton-hub/be/gateways/user/transport/exception"
	request "github.com/kainguyen/badminton-hub/be/platform/http/request"
	platformService "github.com/kainguyen/badminton-hub/be/platform/service"
	catalogV2 "github.com/kainguyen/badminton-hub/contracts/gen/catalog/v2"
	identityV1 "github.com/kainguyen/badminton-hub/contracts/gen/identity/v1"
)

const maxImageBytes = 2 * 1024 * 1024
const maxMultipartBytes = maxImageBytes + 64*1024

func (h *CatalogHandler) UploadVenueImage(c *gin.Context) {
	ctx, err := h.rpcContext(c)
	if err != nil {
		exception.WriteGRPC(c, nil, err, http.StatusOK, exception.ImageErrors)
		return
	}

	c.Request.Body = http.MaxBytesReader(
		c.Writer,
		c.Request.Body,
		maxMultipartBytes,
	)
	file, _, err := c.Request.FormFile("file")
	if err != nil {
		exception.WriteImageRequired(c)
		return
	}

	defer file.Close()
	content, err := io.ReadAll(io.LimitReader(file, maxImageBytes+1))
	if err != nil || len(content) == 0 || len(content) > maxImageBytes {
		exception.WriteImageInvalid(c)
		return
	}

	result, err := h.images.UploadVenueImage(ctx, &catalogV2.UploadVenueImageRequest{
		VenueId: c.Param("venue_id"),
		Content: content,
	})
	if err != nil {
		exception.WriteGRPC(
			c,
			nil,
			err,
			http.StatusCreated,
			exception.ImageErrors,
		)
		return
	}

	c.JSON(http.StatusCreated, gin.H{"image": imageResponse(result.GetImage(), true)})
}

func (h *CatalogHandler) ListPublicVenueImages(c *gin.Context) {
	_, err := h.venues.GetPublicVenueByID(request.RPCContext(c, platformService.UserGateway), &identityV1.TenantGetPublicVenueByIDRequest{VenueId: c.Param("venue_id")})
	if err != nil {
		exception.WriteGRPC(c, nil, err, http.StatusOK, exception.ImageErrors)
		return
	}

	ctx, err := h.rpcContext(c)
	if err != nil {
		exception.WriteGRPC(c, nil, err, http.StatusOK, exception.ImageErrors)
		return
	}

	result, err := h.images.ListVenueImages(ctx, &catalogV2.ListVenueImagesRequest{VenueId: c.Param("venue_id")})
	if err != nil {
		exception.WriteGRPC(c, nil, err, http.StatusOK, exception.ImageErrors)
		return
	}

	c.JSON(http.StatusOK, gin.H{"items": imageResponses(result.GetItems(), false)})
}

func (h *CatalogHandler) ListTenantVenueImages(c *gin.Context) {
	ctx, err := h.rpcContext(c)
	if err != nil {
		exception.WriteGRPC(c, nil, err, http.StatusOK, exception.ImageErrors)
		return
	}

	result, err := h.images.ListTenantVenueImages(ctx, &catalogV2.ListTenantVenueImagesRequest{VenueId: c.Param("venue_id")})
	if err != nil {
		exception.WriteGRPC(
			c,
			nil,
			err,
			http.StatusOK,
			exception.ImageErrors,
		)
		return
	}

	c.JSON(http.StatusOK, gin.H{"items": imageResponses(result.GetItems(), true)})
}

func (h *CatalogHandler) GetPublicVenueImage(c *gin.Context) {
	ctx, err := h.rpcContext(c)
	if err != nil {
		exception.WriteGRPC(c, nil, err, http.StatusOK, exception.ImageErrors)
		return
	}

	requestImage := &catalogV2.GetVenueImageRequest{ImageId: c.Param("image_id")}
	metadata, err := h.images.GetVenueImageMetadata(ctx, requestImage)
	if err != nil {
		writeImage(c, nil, err)
		return
	}

	_, err = h.venues.GetPublicVenueByID(request.RPCContext(c, platformService.UserGateway), &identityV1.TenantGetPublicVenueByIDRequest{VenueId: metadata.GetImage().GetVenueId()})
	if err != nil {
		writeImage(c, nil, err)
		return
	}

	// Fetch content only after the owner confirms current public visibility.
	result, err := h.images.GetVenueImageContent(ctx, requestImage)
	writeImage(c, result, err)
}

func (h *CatalogHandler) GetTenantVenueImage(c *gin.Context) {
	ctx, err := h.rpcContext(c)
	if err != nil {
		exception.WriteGRPC(c, nil, err, http.StatusOK, exception.ImageErrors)
		return
	}

	result, err := h.images.GetTenantVenueImage(ctx, &catalogV2.GetVenueImageRequest{ImageId: c.Param("image_id")})
	writeImage(
		c,
		result,
		err,
	)
}

func writeImage(c *gin.Context, result *catalogV2.VenueImageContentResponse, err error) {
	c.Header("X-Content-Type-Options", "nosniff")
	c.Header("Cache-Control", "no-store")
	if err != nil {
		exception.WriteGRPC(
			c,
			nil,
			err,
			http.StatusOK,
			exception.ImageErrors,
		)
		return
	}

	c.Data(
		http.StatusOK,
		result.GetContentType(),
		result.GetContent(),
	)
}

func imageResponses(items []*catalogV2.VenueImage, tenant bool) []gin.H {
	result := make([]gin.H, 0, len(items))
	for _, item := range items {
		result = append(result, imageResponse(item, tenant))
	}

	return result
}

func imageResponse(item *catalogV2.VenueImage, tenant bool) gin.H {
	prefix := "/api/v1/venue-images/"
	if tenant {
		prefix = "/api/v1/tenant/venue-images/"
	}

	return gin.H{
		"id":           item.GetId(),
		"venue_id":     item.GetVenueId(),
		"content_type": item.GetContentType(),
		"size_bytes":   item.GetSizeBytes(),
		"created_at":   item.GetCreatedAt(),
		"url":          prefix + item.GetId(),
	}
}
