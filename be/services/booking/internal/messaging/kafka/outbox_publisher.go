// Package kafkamessaging publishes Booking integration events to Kafka.
package kafkamessaging

import (
	"context"
	"fmt"
	"sync"

	platformKafka "github.com/kainguyen/badminton-hub/be/platform/kafka"
	"github.com/kainguyen/badminton-hub/be/services/booking/internal/model"
	kafkaClient "github.com/segmentio/kafka-go"
)

// Publisher connects lazily so Booking keeps serving bookings when Kafka is down;
// pending events stay in the outbox and are retried by the relay.
type Publisher struct {
	config  platformKafka.Config
	mu      sync.Mutex
	client  *platformKafka.Client
	writers map[string]*kafkaClient.Writer
}

func NewPublisher(config platformKafka.Config) *Publisher {
	return &Publisher{config: config, writers: map[string]*kafkaClient.Writer{}}
}

func (p *Publisher) Publish(ctx context.Context, messages []model.OutboxMessage) error {
	byTopic := map[string][]kafkaClient.Message{}
	order := []string{}
	for _, message := range messages {
		if _, ok := byTopic[message.Topic]; !ok {
			order = append(order, message.Topic)
		}
		byTopic[message.Topic] = append(byTopic[message.Topic], kafkaClient.Message{
			Key:   []byte(message.Key),
			Value: message.Payload,
			Headers: []kafkaClient.Header{
				{Key: "event_id", Value: []byte(message.ID)},
				{Key: "event_type", Value: []byte(message.EventType)},
			},
		})
	}

	for _, topic := range order {
		writer, err := p.writer(ctx, topic)
		if err != nil {
			return err
		}
		if err := writer.WriteMessages(ctx, byTopic[topic]...); err != nil {
			return fmt.Errorf("write %s: %w", topic, err)
		}
	}
	return nil
}

func (p *Publisher) writer(ctx context.Context, topic string) (*kafkaClient.Writer, error) {
	p.mu.Lock()
	defer p.mu.Unlock()

	if p.client == nil {
		client, err := platformKafka.Open(ctx, p.config)
		if err != nil {
			return nil, err
		}
		p.client = client
	}
	if writer, ok := p.writers[topic]; ok {
		return writer, nil
	}
	writer, err := p.client.NewWriter(topic)
	if err != nil {
		return nil, err
	}
	p.writers[topic] = writer
	return writer, nil
}

func (p *Publisher) Close() error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.client == nil {
		return nil
	}
	return p.client.Close()
}
