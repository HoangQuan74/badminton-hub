package constant

import "time"

const (
	MaxVenueImageBytes  = 2 * 1024 * 1024
	MaxVenueImagePixels = 16_000_000
	ImageStoreTimeout   = 15 * time.Second
	ImageCleanupTimeout = 5 * time.Second
)
