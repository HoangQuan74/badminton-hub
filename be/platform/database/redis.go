package database

import (
	"context"
	"fmt"
	"time"

	redisClient "github.com/redis/go-redis/v9"
)

func OpenRedis(ctx context.Context, rawURL string, timeout time.Duration) (*redisClient.Client, error) {
	options, err := redisClient.ParseURL(rawURL)
	if err != nil {
		return nil, fmt.Errorf("parse Redis URL: %w", err)
	}
	client := redisClient.NewClient(options)
	ping := func(ctx context.Context) error { return client.Ping(ctx).Err() }
	closeClient := func() { _ = client.Close() }
	if err := pingOrClose(ctx, timeout, "Redis", ping, closeClient); err != nil {
		return nil, err
	}
	return client, nil
}
