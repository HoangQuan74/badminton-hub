package paymentpostgres

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	paymentDomain "github.com/kainguyen/badminton-hub/be/services/payment/internal/domain/payment"
	paymentException "github.com/kainguyen/badminton-hub/be/services/payment/internal/exception"
	"github.com/kainguyen/badminton-hub/be/services/payment/internal/model"
	db "github.com/kainguyen/badminton-hub/be/services/payment/internal/storage/postgres/generated/sqlc"
	"github.com/kainguyen/badminton-hub/be/services/payment/internal/storage/postgres/transaction"
)

const localDateLayout = "2006-01-02"

type Repository struct {
	pool    *pgxpool.Pool
	queries *db.Queries
}

func NewRepository(pool *pgxpool.Pool) *Repository {
	return &Repository{pool: pool, queries: db.New(pool)}
}

var _ paymentDomain.PaymentRepository = (*Repository)(nil)

func (r *Repository) GetAccount(ctx context.Context, venueID string) (model.PaymentAccount, error) {
	id, err := uuid.Parse(venueID)
	if err != nil {
		return model.PaymentAccount{}, paymentException.ErrNotFound
	}
	row, err := r.queries.GetVenuePaymentAccount(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return model.PaymentAccount{}, paymentException.ErrNotFound
	}
	if err != nil {
		return model.PaymentAccount{}, fmt.Errorf("get payment account: %w", err)
	}
	return accountModel(row), nil
}

func (r *Repository) CreateAccount(ctx context.Context, account model.PaymentAccount, actorID string) (model.PaymentAccount, error) {
	ids, err := parseIDs(account.VenueID, account.OrganizationID, actorID)
	if err != nil {
		return model.PaymentAccount{}, err
	}
	var result model.PaymentAccount
	err = transaction.WithinTransaction(ctx, r.pool, func(tx pgx.Tx) error {
		queries := db.New(tx)
		row, err := queries.InsertVenuePaymentAccount(ctx, db.InsertVenuePaymentAccountParams{
			VenueID: ids[0], OrganizationID: ids[1], BankName: account.BankName, AccountNumber: account.AccountNumber,
			AccountName: account.AccountName, UpdatedBy: ids[2],
		})
		if errors.Is(err, pgx.ErrNoRows) {
			return paymentException.ErrVersionConflict
		}
		if err != nil {
			return fmt.Errorf("insert payment account: %w", err)
		}
		result = accountModel(db.GetVenuePaymentAccountRow(row))
		return recordAccountChange(ctx, queries, ids[0])
	})
	return result, err
}

func (r *Repository) UpdateAccount(ctx context.Context, account model.PaymentAccount, expectedVersion int64, actorID string) (model.PaymentAccount, error) {
	ids, err := parseIDs(account.VenueID, account.OrganizationID, actorID)
	if err != nil {
		return model.PaymentAccount{}, err
	}
	var result model.PaymentAccount
	err = transaction.WithinTransaction(ctx, r.pool, func(tx pgx.Tx) error {
		queries := db.New(tx)
		row, err := queries.UpdateVenuePaymentAccount(ctx, db.UpdateVenuePaymentAccountParams{
			VenueID: ids[0], OrganizationID: ids[1], BankName: account.BankName, AccountNumber: account.AccountNumber,
			AccountName: account.AccountName, UpdatedBy: ids[2], ExpectedVersion: expectedVersion,
		})
		if errors.Is(err, pgx.ErrNoRows) {
			return paymentException.ErrVersionConflict
		}
		if err != nil {
			return fmt.Errorf("update payment account: %w", err)
		}
		result = accountModel(db.GetVenuePaymentAccountRow(row))
		return recordAccountChange(ctx, queries, ids[0])
	})
	return result, err
}

func (r *Repository) SetAccountQR(ctx context.Context, venueID, organizationID string, file model.File, actorID string) (model.PaymentAccount, error) {
	ids, err := parseIDs(venueID, organizationID, actorID)
	if err != nil {
		return model.PaymentAccount{}, err
	}
	var result model.PaymentAccount
	err = transaction.WithinTransaction(ctx, r.pool, func(tx pgx.Tx) error {
		queries := db.New(tx)
		fileID, err := insertFile(ctx, queries, file, ids[2])
		if err != nil {
			return err
		}
		row, err := queries.SetVenuePaymentQR(ctx, db.SetVenuePaymentQRParams{
			VenueID: ids[0], OrganizationID: ids[1], QrFileID: pgtype.UUID{Bytes: fileID, Valid: true}, UpdatedBy: ids[2],
		})
		if errors.Is(err, pgx.ErrNoRows) {
			return paymentException.ErrPaymentAccountNotConfigured
		}
		if err != nil {
			return fmt.Errorf("set payment QR: %w", err)
		}
		result = accountModel(db.GetVenuePaymentAccountRow(row))
		return recordAccountChange(ctx, queries, ids[0])
	})
	return result, err
}

func recordAccountChange(ctx context.Context, queries *db.Queries, venueID uuid.UUID) error {
	if err := queries.InsertVenuePaymentAccountChange(ctx, db.InsertVenuePaymentAccountChangeParams{ID: uuid.New(), VenueID: venueID}); err != nil {
		return fmt.Errorf("record payment account change: %w", err)
	}
	return nil
}

func insertFile(ctx context.Context, queries *db.Queries, file model.File, createdBy uuid.UUID) (uuid.UUID, error) {
	ids, err := parseIDs(file.ID, file.OrganizationID)
	if err != nil {
		return uuid.Nil, err
	}
	if err := queries.InsertPaymentFile(ctx, db.InsertPaymentFileParams{
		ID: ids[0], OrganizationID: ids[1], Purpose: file.Purpose, ContentType: file.ContentType, SizeBytes: int32(len(file.Content)),
		Sha256: paymentDomain.FileDigest(file.Content), Content: file.Content, CreatedBy: createdBy,
	}); err != nil {
		return uuid.Nil, fmt.Errorf("insert payment file: %w", err)
	}
	return ids[0], nil
}

func (r *Repository) GetFile(ctx context.Context, fileID string) (model.File, error) {
	id, err := uuid.Parse(fileID)
	if err != nil {
		return model.File{}, paymentException.ErrNotFound
	}
	row, err := r.queries.GetPaymentFile(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return model.File{}, paymentException.ErrNotFound
	}
	if err != nil {
		return model.File{}, fmt.Errorf("get payment file: %w", err)
	}
	return model.File{ID: row.ID.String(), OrganizationID: row.OrganizationID.String(), Purpose: row.Purpose, ContentType: row.ContentType, Content: row.Content}, nil
}

func (r *Repository) CreatePayment(ctx context.Context, value model.Payment) (bool, error) {
	ids, err := parseIDs(value.ID, value.BookingID, value.CustomerID, value.OrganizationID, value.VenueID, value.CourtID)
	if err != nil {
		return false, err
	}
	date, err := time.Parse(localDateLayout, value.LocalDate)
	if err != nil {
		return false, paymentException.ErrInvalidInput
	}
	payee, err := json.Marshal(value.Payee)
	if err != nil {
		return false, err
	}
	inserted, err := r.queries.InsertPaymentIntent(ctx, db.InsertPaymentIntentParams{
		ID: ids[0], BookingID: ids[1], CustomerID: ids[2], OrganizationID: ids[3], VenueID: ids[4], CourtID: ids[5],
		LocalDate: pgtype.Date{Time: date, Valid: true}, StartMinute: int16(value.StartMinute), EndMinute: int16(value.EndMinute),
		StartsAt: value.StartsAt, AmountVnd: value.AmountVND, Payee: payee, TransferReference: value.TransferReference, ExpiresAt: value.ExpiresAt,
	})
	if err != nil {
		return false, fmt.Errorf("insert payment: %w", err)
	}
	return inserted == 1, nil
}

func (r *Repository) GetPayment(ctx context.Context, paymentID string) (model.Payment, error) {
	id, err := uuid.Parse(paymentID)
	if err != nil {
		return model.Payment{}, paymentException.ErrNotFound
	}
	row, err := r.queries.GetPaymentIntent(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return model.Payment{}, paymentException.ErrNotFound
	}
	if err != nil {
		return model.Payment{}, fmt.Errorf("get payment: %w", err)
	}
	return paymentModel(row)
}

func (r *Repository) GetLatestBookingPayment(ctx context.Context, bookingID string) (model.Payment, error) {
	id, err := uuid.Parse(bookingID)
	if err != nil {
		return model.Payment{}, paymentException.ErrNotFound
	}
	row, err := r.queries.GetLatestBookingPayment(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return model.Payment{}, paymentException.ErrNotFound
	}
	if err != nil {
		return model.Payment{}, fmt.Errorf("get booking payment: %w", err)
	}
	return paymentModel(db.GetPaymentIntentRow(row))
}

func (r *Repository) ListVenuePayments(ctx context.Context, venueID, organizationID, status string, limit int32) ([]model.Payment, error) {
	ids, err := parseIDs(venueID, organizationID)
	if err != nil {
		return nil, err
	}
	params := db.ListVenuePaymentsParams{VenueID: ids[0], OrganizationID: ids[1], RowLimit: limit}
	if status != "" {
		params.Status = pgtype.Text{String: status, Valid: true}
	}
	rows, err := r.queries.ListVenuePayments(ctx, params)
	if err != nil {
		return nil, fmt.Errorf("list venue payments: %w", err)
	}
	items := make([]model.Payment, 0, len(rows))
	for _, row := range rows {
		item, err := paymentModel(db.GetPaymentIntentRow(row))
		if err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, nil
}

func (r *Repository) SubmitEvidence(ctx context.Context, paymentID string, file model.File, actorID string) (bool, error) {
	ids, err := parseIDs(paymentID, actorID)
	if err != nil {
		return false, err
	}
	submitted := false
	err = transaction.WithinTransaction(ctx, r.pool, func(tx pgx.Tx) error {
		queries := db.New(tx)
		fileID, err := insertFile(ctx, queries, file, ids[1])
		if err != nil {
			return err
		}
		updated, err := queries.SubmitPaymentEvidence(ctx, db.SubmitPaymentEvidenceParams{ID: ids[0], EvidenceFileID: pgtype.UUID{Bytes: fileID, Valid: true}})
		if err != nil {
			return fmt.Errorf("submit evidence: %w", err)
		}
		submitted = updated == 1
		if !submitted {
			// Roll the orphan file back with the transaction.
			return errNotSubmitted
		}
		return nil
	})
	if errors.Is(err, errNotSubmitted) {
		return false, nil
	}
	return submitted, err
}

var errNotSubmitted = errors.New("payment no longer awaits transfer")

func (r *Repository) RecordDecision(ctx context.Context, paymentID, status, reviewerID, note string) (bool, error) {
	ids, err := parseIDs(paymentID, reviewerID)
	if err != nil {
		return false, err
	}
	updated, err := r.queries.RecordPaymentDecision(ctx, db.RecordPaymentDecisionParams{
		ID: ids[0], Status: status, ReviewedBy: pgtype.UUID{Bytes: ids[1], Valid: true}, ReviewNote: note,
	})
	if err != nil {
		return false, fmt.Errorf("record payment decision: %w", err)
	}
	return updated == 1, nil
}

func (r *Repository) ExpirePayment(ctx context.Context, paymentID string, fromStatuses []string) error {
	id, err := uuid.Parse(paymentID)
	if err != nil {
		return paymentException.ErrNotFound
	}
	if _, err := r.queries.ExpirePaymentIntent(ctx, db.ExpirePaymentIntentParams{ID: id, FromStatuses: fromStatuses}); err != nil {
		return fmt.Errorf("expire payment: %w", err)
	}
	return nil
}

func (r *Repository) MarkBookingSynced(ctx context.Context, paymentID string) error {
	id, err := uuid.Parse(paymentID)
	if err != nil {
		return paymentException.ErrNotFound
	}
	if err := r.queries.MarkBookingSynced(ctx, id); err != nil {
		return fmt.Errorf("mark booking synced: %w", err)
	}
	return nil
}

func (r *Repository) MarkBookingSyncFailed(ctx context.Context, paymentID, message string) error {
	id, err := uuid.Parse(paymentID)
	if err != nil {
		return paymentException.ErrNotFound
	}
	if err := r.queries.MarkBookingSyncFailed(ctx, db.MarkBookingSyncFailedParams{ID: id, Error: pgtype.Text{String: message, Valid: true}}); err != nil {
		return fmt.Errorf("mark booking sync failed: %w", err)
	}
	return nil
}

func (r *Repository) ListPendingBookingSync(ctx context.Context, limit int32) ([]string, error) {
	rows, err := r.queries.ListPendingBookingSync(ctx, limit)
	if err != nil {
		return nil, fmt.Errorf("list pending booking sync: %w", err)
	}
	ids := make([]string, 0, len(rows))
	for _, row := range rows {
		ids = append(ids, row.String())
	}
	return ids, nil
}

func accountModel(row db.GetVenuePaymentAccountRow) model.PaymentAccount {
	account := model.PaymentAccount{
		VenueID: row.VenueID.String(), OrganizationID: row.OrganizationID.String(), BankName: row.BankName,
		AccountNumber: row.AccountNumber, AccountName: row.AccountName, Version: row.Version, UpdatedAt: row.UpdatedAt.UTC(),
	}
	if row.QrFileID.Valid {
		account.QRFileID = uuid.UUID(row.QrFileID.Bytes).String()
	}
	return account
}

func paymentModel(row db.GetPaymentIntentRow) (model.Payment, error) {
	var payee model.PaymentAccount
	if err := json.Unmarshal(row.Payee, &payee); err != nil {
		return model.Payment{}, fmt.Errorf("decode payee: %w", err)
	}
	result := model.Payment{
		ID: row.ID.String(), BookingID: row.BookingID.String(), CustomerID: row.CustomerID.String(), OrganizationID: row.OrganizationID.String(),
		VenueID: row.VenueID.String(), CourtID: row.CourtID.String(), LocalDate: row.LocalDate.Time.Format(localDateLayout),
		StartMinute: int32(row.StartMinute), EndMinute: int32(row.EndMinute), StartsAt: row.StartsAt.UTC(), AmountVND: row.AmountVnd,
		Status: row.Status, Method: row.Provider, Payee: payee, TransferReference: row.TransferReference, ExpiresAt: row.ExpiresAt.UTC(),
		ReviewNote: row.ReviewNote, BookingSync: row.BookingSync, CreatedAt: row.CreatedAt.UTC(),
	}
	if row.EvidenceFileID.Valid {
		result.EvidenceFileID = uuid.UUID(row.EvidenceFileID.Bytes).String()
	}
	if row.SubmittedAt.Valid {
		value := row.SubmittedAt.Time.UTC()
		result.SubmittedAt = &value
	}
	if row.ReviewedBy.Valid {
		result.ReviewedBy = uuid.UUID(row.ReviewedBy.Bytes).String()
	}
	if row.ReviewedAt.Valid {
		value := row.ReviewedAt.Time.UTC()
		result.ReviewedAt = &value
	}
	return result, nil
}

func parseIDs(values ...string) ([]uuid.UUID, error) {
	ids := make([]uuid.UUID, 0, len(values))
	for _, value := range values {
		id, err := uuid.Parse(value)
		if err != nil {
			return nil, paymentException.ErrInvalidInput
		}
		ids = append(ids, id)
	}
	return ids, nil
}
