package model

// OutboxMessage is one pending integration event ready for a broker.
type OutboxMessage struct {
	ID        string
	Topic     string
	Key       string
	EventType string
	Payload   []byte
	Attempts  int32
}
