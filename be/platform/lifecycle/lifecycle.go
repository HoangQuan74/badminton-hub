// Package lifecycle runs a blocking server until its context is cancelled,
// so gRPC and HTTP servers share one start/stop flow.
package lifecycle

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
)

// Server adapts a concrete server to Run.
type Server struct {
	// Name prefixes logs and errors, such as "grpc" or "http".
	Name string
	// Serve blocks until the server stops.
	Serve func() error
	// Shutdown stops the server gracefully, bounded by its own timeout.
	Shutdown func() error
	// ErrClosed is what Serve returns after a normal stop.
	ErrClosed error
}

// Run serves until ctx is cancelled, then shuts down and waits for Serve to
// return. It returns early only if Serve fails on its own.
func Run(ctx context.Context, logger *slog.Logger, server Server) error {
	serveErr := make(chan error, 1)
	go func() { serveErr <- server.Serve() }()

	select {
	case err := <-serveErr:
		if err := ignoreClosed(err, server.ErrClosed); err != nil {
			return fmt.Errorf("serve %s: %w", server.Name, err)
		}
		return nil
	case <-ctx.Done():
		logger.InfoContext(ctx, server.Name+" shutdown signal received")
	}

	if err := server.Shutdown(); err != nil {
		return fmt.Errorf("shut down %s: %w", server.Name, err)
	}
	if err := ignoreClosed(<-serveErr, server.ErrClosed); err != nil {
		return fmt.Errorf("stop %s: %w", server.Name, err)
	}
	logger.InfoContext(ctx, server.Name+" server stopped")
	return nil
}

func ignoreClosed(err, closed error) error {
	if errors.Is(err, closed) {
		return nil
	}
	return err
}
