// Package payment owns venue receiving accounts and manual-transfer payments.
package payment

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/kainguyen/badminton-hub/be/services/payment/internal/constant"
	"github.com/kainguyen/badminton-hub/be/services/payment/internal/domain/access"
	paymentException "github.com/kainguyen/badminton-hub/be/services/payment/internal/exception"
	"github.com/kainguyen/badminton-hub/be/services/payment/internal/model"
)

var accountNumberPattern = regexp.MustCompile(`^[0-9A-Za-z]{4,30}$`)

type Service struct {
	repository   PaymentRepository
	booking      BookingGateway
	now          func() time.Time
	newID        func() string
	newReference func() string
}

func NewService(repository PaymentRepository, booking BookingGateway, newID func() string) *Service {
	return &Service{repository: repository, booking: booking, now: time.Now, newID: newID, newReference: NewTransferReference}
}

// WithClock replaces the clock in tests.
func (s *Service) WithClock(now func() time.Time) *Service {
	s.now = now
	return s
}

// WithReferences replaces the transfer reference generator in tests.
func (s *Service) WithReferences(next func() string) *Service {
	s.newReference = next
	return s
}

// GetAccount lets anyone with venue access read the account; configured is
// false when the venue has none yet.
func (s *Service) GetAccount(ctx context.Context, actor model.Actor, venueID string) (model.PaymentAccount, bool, error) {
	scope, err := access.RequireVenue(actor, strings.TrimSpace(venueID), false)
	if err != nil {
		return model.PaymentAccount{}, false, err
	}
	account, err := s.repository.GetAccount(ctx, scope.VenueID)
	if errors.Is(err, paymentException.ErrNotFound) || (err == nil && account.OrganizationID != scope.OrganizationID) {
		return model.PaymentAccount{VenueID: scope.VenueID}, false, nil
	}
	if err != nil {
		return model.PaymentAccount{}, false, err
	}
	return account, true, nil
}

type AccountInput struct {
	VenueID       string
	BankName      string
	AccountNumber string
	AccountName   string
	Version       int64
}

// UpsertAccount creates (version 0) or replaces the venue account. Only the
// venue owner may change where customers send money; every version is kept.
func (s *Service) UpsertAccount(ctx context.Context, actor model.Actor, input AccountInput) (model.PaymentAccount, error) {
	scope, err := access.RequireVenue(actor, strings.TrimSpace(input.VenueID), true)
	if err != nil {
		return model.PaymentAccount{}, err
	}
	account := model.PaymentAccount{
		VenueID: scope.VenueID, OrganizationID: scope.OrganizationID,
		BankName:      strings.Join(strings.Fields(input.BankName), " "),
		AccountNumber: strings.Join(strings.Fields(input.AccountNumber), ""),
		AccountName:   strings.Join(strings.Fields(input.AccountName), " "),
	}
	if account.BankName == "" || len([]rune(account.BankName)) > constant.BankNameMaxLength ||
		account.AccountName == "" || len([]rune(account.AccountName)) > constant.AccountNameMaxLength ||
		!accountNumberPattern.MatchString(account.AccountNumber) || input.Version < 0 {
		return model.PaymentAccount{}, paymentException.ErrInvalidInput
	}
	if input.Version == 0 {
		return s.repository.CreateAccount(ctx, account, actor.ID)
	}
	return s.repository.UpdateAccount(ctx, account, input.Version, actor.ID)
}

// UploadAccountQR replaces the QR image of an existing account (owner only).
func (s *Service) UploadAccountQR(ctx context.Context, actor model.Actor, venueID string, content []byte) (model.PaymentAccount, error) {
	scope, err := access.RequireVenue(actor, strings.TrimSpace(venueID), true)
	if err != nil {
		return model.PaymentAccount{}, err
	}
	file, err := s.newFile(scope.OrganizationID, constant.FilePurposeQR, content)
	if err != nil {
		return model.PaymentAccount{}, err
	}
	return s.repository.SetAccountQR(ctx, scope.VenueID, scope.OrganizationID, file, actor.ID)
}

// GetAccountQR returns the current QR image for anyone with venue access.
func (s *Service) GetAccountQR(ctx context.Context, actor model.Actor, venueID string) (model.File, error) {
	account, configured, err := s.GetAccount(ctx, actor, venueID)
	if err != nil {
		return model.File{}, err
	}
	if !configured || account.QRFileID == "" {
		return model.File{}, paymentException.ErrNotFound
	}
	return s.file(ctx, account.QRFileID, account.OrganizationID)
}

func (s *Service) file(ctx context.Context, fileID, organizationID string) (model.File, error) {
	file, err := s.repository.GetFile(ctx, fileID)
	if err != nil {
		return model.File{}, err
	}
	if file.OrganizationID != organizationID {
		return model.File{}, paymentException.ErrNotFound
	}
	return file, nil
}

// newFile accepts JPEG, PNG and WebP by content, never by a client-sent type.
func (s *Service) newFile(organizationID, purpose string, content []byte) (model.File, error) {
	if len(content) == 0 || len(content) > constant.MaxImageBytes {
		return model.File{}, paymentException.ErrImageInvalid
	}
	contentType := http.DetectContentType(content)
	switch contentType {
	case "image/jpeg", "image/png", "image/webp":
	default:
		return model.File{}, paymentException.ErrImageInvalid
	}
	return model.File{ID: s.newID(), OrganizationID: organizationID, Purpose: purpose, ContentType: contentType, Content: content}, nil
}

// FileDigest is the hex SHA-256 stored with each file.
func FileDigest(content []byte) string {
	sum := sha256.Sum256(content)
	return hex.EncodeToString(sum[:])
}

const referenceAlphabet = "ABCDEFGHJKLMNPQRSTUVWXYZ23456789"

// NewTransferReference returns a short code without look-alike characters,
// for example BH7K2M9QXA.
func NewTransferReference() string {
	buffer := make([]byte, constant.TransferReferenceLength)
	if _, err := rand.Read(buffer); err != nil {
		panic(err)
	}
	for index, value := range buffer {
		buffer[index] = referenceAlphabet[int(value)%len(referenceAlphabet)]
	}
	return constant.TransferReferencePrefix + string(buffer)
}
