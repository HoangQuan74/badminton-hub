package database

import (
	"context"
	"fmt"
	"time"
)

// pingOrClose checks a new connection within timeout. On failure it closes the
// connection so a failed Open never leaks one.
func pingOrClose(ctx context.Context, timeout time.Duration, name string, ping func(context.Context) error, close func()) error {
	pingCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	if err := ping(pingCtx); err != nil {
		close()
		return fmt.Errorf("ping %s: %w", name, err)
	}
	return nil
}
