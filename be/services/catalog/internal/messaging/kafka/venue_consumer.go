// Package kafkamessaging consumes integration events that Catalog projects locally.
package kafkamessaging

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"time"

	platformKafka "github.com/kainguyen/badminton-hub/be/platform/kafka"
	"github.com/kainguyen/badminton-hub/be/services/catalog/internal/constant"
	catalogException "github.com/kainguyen/badminton-hub/be/services/catalog/internal/exception"
	"github.com/kainguyen/badminton-hub/be/services/catalog/internal/model"
	kafkaClient "github.com/segmentio/kafka-go"
)

type VenueProjector interface {
	ApplyVenueProjection(ctx context.Context, venue model.VenueProjection) (bool, error)
}

type envelope struct {
	EventID   string          `json:"event_id"`
	EventType string          `json:"event_type"`
	Payload   json.RawMessage `json:"payload"`
}

type venuePayload struct {
	VenueID        string `json:"venue_id"`
	OrganizationID string `json:"organization_id"`
	Timezone       string `json:"timezone"`
	Status         string `json:"status"`
	Version        int64  `json:"version"`
}

// ErrPoisonMessage marks a message that can never be applied; it is skipped.
var ErrPoisonMessage = errors.New("unprocessable event")

// HandleMessage applies one event. Unknown event types are ignored; malformed
// payloads return ErrPoisonMessage; storage failures are returned for retry.
func HandleMessage(ctx context.Context, projector VenueProjector, value []byte) error {
	var event envelope
	if err := json.Unmarshal(value, &event); err != nil {
		return ErrPoisonMessage
	}
	if event.EventType != constant.VenueUpsertedEventType {
		return nil
	}
	var payload venuePayload
	if err := json.Unmarshal(event.Payload, &payload); err != nil {
		return ErrPoisonMessage
	}
	_, err := projector.ApplyVenueProjection(ctx, model.VenueProjection{
		VenueID:        payload.VenueID,
		OrganizationID: payload.OrganizationID,
		Timezone:       payload.Timezone,
		Status:         payload.Status,
		Version:        payload.Version,
	})
	if errors.Is(err, catalogException.ErrInvalidInput) {
		return ErrPoisonMessage
	}
	return err
}

type Consumer struct {
	config    platformKafka.Config
	topic     string
	groupID   string
	projector VenueProjector
	logger    *slog.Logger
}

func NewConsumer(config platformKafka.Config, groupID string, projector VenueProjector, logger *slog.Logger) *Consumer {
	return &Consumer{config: config, topic: constant.IdentityEventsTopic, groupID: groupID, projector: projector, logger: logger}
}

// Run commits an offset only after the event is applied or skipped as poison,
// so storage outages replay the event. It reconnects with backoff until ctx ends.
func (c *Consumer) Run(ctx context.Context) {
	delay := time.Second
	for ctx.Err() == nil {
		err := c.consume(ctx)
		if ctx.Err() != nil {
			return
		}
		c.logger.Warn("venue event consumer stopped; retrying", "error", err, "retry_in", delay)
		select {
		case <-ctx.Done():
			return
		case <-time.After(delay):
		}
		delay = min(delay*2, 30*time.Second)
	}
}

func (c *Consumer) consume(ctx context.Context) error {
	client, err := platformKafka.Open(ctx, c.config)
	if err != nil {
		return err
	}
	defer func() { _ = client.Close() }()
	reader, err := client.NewReader(c.topic, c.groupID)
	if err != nil {
		return err
	}

	for {
		message, err := reader.FetchMessage(ctx)
		if err != nil {
			return err
		}
		if err := c.apply(ctx, message); err != nil {
			return err
		}
		if err := reader.CommitMessages(ctx, message); err != nil {
			return err
		}
	}
}

func (c *Consumer) apply(ctx context.Context, message kafkaClient.Message) error {
	backoff := 200 * time.Millisecond
	for {
		err := HandleMessage(ctx, c.projector, message.Value)
		switch {
		case err == nil:
			return nil
		case errors.Is(err, ErrPoisonMessage):
			c.logger.Error("skipping unprocessable venue event", "partition", message.Partition, "offset", message.Offset)
			return nil
		}
		c.logger.Warn("venue event apply failed; retrying", "error", err, "offset", message.Offset)
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(backoff):
		}
		backoff = min(backoff*2, 10*time.Second)
	}
}
