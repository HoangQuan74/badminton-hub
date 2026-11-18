package block

import (
	"context"

	"github.com/kainguyen/badminton-hub/be/services/booking/internal/model"
)

type CreateBlockParams struct {
	Block          model.CourtBlock
	ActorID        string
	IdempotencyKey string
	RequestHash    string
}

type BlockRepository interface {
	// CreateBlock stores the block and its occupancy atomically. A repeated
	// idempotency key returns the first block (replayed=true) or
	// ErrIdempotencyKeyReused when the request hash differs. An overlap returns
	// *CourtTimeConflictError with the conflicting ranges.
	CreateBlock(ctx context.Context, params CreateBlockParams) (block model.CourtBlock, replayed bool, err error)
	GetBlock(ctx context.Context, blockID string) (model.CourtBlock, error)
	ListBlocks(ctx context.Context, venueID, organizationID, localDate string) ([]model.CourtBlock, error)
	// ReleaseBlock returns ErrBlockAlreadyReleased when the block is inactive.
	ReleaseBlock(ctx context.Context, blockID, organizationID, actorID string) (model.CourtBlock, error)
}

// CourtDirectory resolves court ownership from Catalog.
type CourtDirectory interface {
	GetCourtPlacement(ctx context.Context, courtID string) (model.CourtPlacement, error)
}
