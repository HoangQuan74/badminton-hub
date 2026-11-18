package helper

import (
	"github.com/google/uuid"
	catalogException "github.com/kainguyen/badminton-hub/be/services/catalog/internal/exception"
)

func ParseID(value string) (uuid.UUID, error) {
	id, err := uuid.Parse(value)
	if err != nil {
		return uuid.Nil, catalogException.ErrInvalidInput
	}

	return id, nil
}
