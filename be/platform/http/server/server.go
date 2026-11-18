package httpServer

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"github.com/kainguyen/badminton-hub/be/platform/lifecycle"
	platformLogger "github.com/kainguyen/badminton-hub/be/platform/logger"
)

func Run(ctx context.Context, address string, handler http.Handler, shutdownTimeout time.Duration, logger *slog.Logger) error {
	return RunWithOptions(ctx, address, handler, shutdownTimeout, Options{
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      15 * time.Second,
		IdleTimeout:       60 * time.Second,
	}, logger)
}

// Options controls server timeouts for protocols with different connection
// lifecycles. Long-lived WebSocket gateways should leave read/write/idle
// timeouts at zero after the upgrade handshake.
type Options struct {
	ReadHeaderTimeout time.Duration
	ReadTimeout       time.Duration
	WriteTimeout      time.Duration
	IdleTimeout       time.Duration
}

// RunWithOptions serves until ctx is cancelled, then shuts down gracefully.
// If in-flight requests outlast shutdownTimeout, the server is closed hard.
func RunWithOptions(ctx context.Context, address string, handler http.Handler, shutdownTimeout time.Duration, options Options, logger *slog.Logger) error {
	logger = platformLogger.OrDefault(logger)
	server := &http.Server{
		Addr:              address,
		Handler:           handler,
		ReadHeaderTimeout: options.ReadHeaderTimeout,
		ReadTimeout:       options.ReadTimeout,
		WriteTimeout:      options.WriteTimeout,
		IdleTimeout:       options.IdleTimeout,
	}

	logger.InfoContext(ctx, "http server started", "address", address)
	return lifecycle.Run(ctx, logger, lifecycle.Server{
		Name:      "http",
		Serve:     server.ListenAndServe,
		Shutdown:  func() error { return shutdown(server, shutdownTimeout) },
		ErrClosed: http.ErrServerClosed,
	})
}

// shutdown waits for in-flight requests; after timeout it closes the rest.
func shutdown(server *http.Server, timeout time.Duration) error {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	if err := server.Shutdown(ctx); err != nil {
		_ = server.Close()
		return err
	}
	return nil
}
