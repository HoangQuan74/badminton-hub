package test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	paymentDomain "github.com/kainguyen/badminton-hub/be/services/payment/internal/domain/payment"
	paymentException "github.com/kainguyen/badminton-hub/be/services/payment/internal/exception"
	"github.com/kainguyen/badminton-hub/be/services/payment/internal/model"
)

var timeZero time.Time

func testSecret(name string) string { return strings.Repeat(name, 32/len(name)+1) }

var (
	paymentNow = time.Date(2026, 12, 2, 2, 0, 0, 0, time.UTC)
	pngImage   = append([]byte("\x89PNG\r\n\x1a\n"), bytes.Repeat([]byte{0}, 32)...)
	owner      = model.Actor{ID: "owner", VenueScopes: []model.VenueScope{{VenueID: "venue", OrganizationID: "org", Role: "tenant_owner"}}}
	staff      = model.Actor{ID: "staff", VenueScopes: []model.VenueScope{{VenueID: "venue", OrganizationID: "org", Role: "venue_staff"}}}
	outsider   = model.Actor{ID: "outsider", VenueScopes: []model.VenueScope{{VenueID: "other", OrganizationID: "org2", Role: "tenant_owner"}}}
	customer   = model.Actor{ID: "customer"}
)

// memoryRepository is an in-memory PaymentRepository with the same
// conditional updates as the SQL.
type memoryRepository struct {
	account     *model.PaymentAccount
	files       map[string]model.File
	payments    []model.Payment
	syncFailure string
}

func newMemoryRepository() *memoryRepository {
	return &memoryRepository{files: map[string]model.File{}}
}

func (r *memoryRepository) GetAccount(_ context.Context, venueID string) (model.PaymentAccount, error) {
	if r.account == nil || r.account.VenueID != venueID {
		return model.PaymentAccount{}, paymentException.ErrNotFound
	}
	return *r.account, nil
}
func (r *memoryRepository) CreateAccount(_ context.Context, account model.PaymentAccount, _ string) (model.PaymentAccount, error) {
	if r.account != nil {
		return model.PaymentAccount{}, paymentException.ErrVersionConflict
	}
	account.Version = 1
	r.account = &account
	return account, nil
}
func (r *memoryRepository) UpdateAccount(_ context.Context, account model.PaymentAccount, expected int64, _ string) (model.PaymentAccount, error) {
	if r.account == nil || r.account.Version != expected {
		return model.PaymentAccount{}, paymentException.ErrVersionConflict
	}
	account.Version, account.QRFileID = expected+1, r.account.QRFileID
	r.account = &account
	return account, nil
}
func (r *memoryRepository) SetAccountQR(_ context.Context, venueID, _ string, file model.File, _ string) (model.PaymentAccount, error) {
	if r.account == nil || r.account.VenueID != venueID {
		return model.PaymentAccount{}, paymentException.ErrPaymentAccountNotConfigured
	}
	r.files[file.ID] = file
	r.account.QRFileID = file.ID
	r.account.Version++
	return *r.account, nil
}
func (r *memoryRepository) GetFile(_ context.Context, id string) (model.File, error) {
	file, ok := r.files[id]
	if !ok {
		return model.File{}, paymentException.ErrNotFound
	}
	return file, nil
}
func (r *memoryRepository) CreatePayment(_ context.Context, payment model.Payment) (bool, error) {
	for _, existing := range r.payments {
		if existing.BookingID == payment.BookingID && (existing.Status == "AWAITING_TRANSFER" || existing.Status == "PENDING_REVIEW") {
			return false, nil
		}
	}
	payment.BookingSync, payment.CreatedAt = "NONE", paymentNow
	r.payments = append(r.payments, payment)
	return true, nil
}
func (r *memoryRepository) find(id string) *model.Payment {
	for index := range r.payments {
		if r.payments[index].ID == id {
			return &r.payments[index]
		}
	}
	return nil
}
func (r *memoryRepository) GetPayment(_ context.Context, id string) (model.Payment, error) {
	if payment := r.find(id); payment != nil {
		return *payment, nil
	}
	return model.Payment{}, paymentException.ErrNotFound
}
func (r *memoryRepository) GetLatestBookingPayment(_ context.Context, bookingID string) (model.Payment, error) {
	for index := len(r.payments) - 1; index >= 0; index-- {
		if r.payments[index].BookingID == bookingID {
			return r.payments[index], nil
		}
	}
	return model.Payment{}, paymentException.ErrNotFound
}
func (r *memoryRepository) ListVenuePayments(_ context.Context, venueID, organizationID, status string, _ int32) ([]model.Payment, error) {
	var items []model.Payment
	for _, payment := range r.payments {
		if payment.VenueID == venueID && payment.OrganizationID == organizationID && (status == "" || payment.Status == status) {
			items = append(items, payment)
		}
	}
	return items, nil
}
func (r *memoryRepository) SubmitEvidence(_ context.Context, id string, file model.File, _ string) (bool, error) {
	payment := r.find(id)
	if payment == nil || payment.Status != "AWAITING_TRANSFER" {
		return false, nil
	}
	r.files[file.ID] = file
	submitted := paymentNow
	payment.Status, payment.EvidenceFileID, payment.SubmittedAt = "PENDING_REVIEW", file.ID, &submitted
	return true, nil
}
func (r *memoryRepository) RecordDecision(_ context.Context, id, status, reviewer, note string) (bool, error) {
	payment := r.find(id)
	if payment == nil || payment.Status != "PENDING_REVIEW" {
		return false, nil
	}
	reviewed := paymentNow
	payment.Status, payment.ReviewedBy, payment.ReviewNote, payment.ReviewedAt, payment.BookingSync = status, reviewer, note, &reviewed, "PENDING"
	return true, nil
}
func (r *memoryRepository) ExpirePayment(_ context.Context, id string, from []string) error {
	payment := r.find(id)
	for _, status := range from {
		if payment != nil && payment.Status == status {
			payment.Status = "EXPIRED"
			if payment.BookingSync == "PENDING" {
				payment.BookingSync = "DONE"
			}
		}
	}
	return nil
}
func (r *memoryRepository) MarkBookingSynced(_ context.Context, id string) error {
	if payment := r.find(id); payment != nil && payment.BookingSync == "PENDING" {
		payment.BookingSync = "DONE"
	}
	return nil
}
func (r *memoryRepository) MarkBookingSyncFailed(_ context.Context, _ string, message string) error {
	r.syncFailure = message
	return nil
}
func (r *memoryRepository) ListPendingBookingSync(context.Context, int32) ([]string, error) {
	var ids []string
	for _, payment := range r.payments {
		if payment.BookingSync == "PENDING" {
			ids = append(ids, payment.ID)
		}
	}
	return ids, nil
}

type bookingStub struct {
	payable     model.PayableBooking
	payableErr  error
	submitErr   error
	decisionErr error
	submitted   []string
	decisions   []bool
}

func (b *bookingStub) GetPayableBooking(context.Context, string) (model.PayableBooking, error) {
	return b.payable, b.payableErr
}
func (b *bookingStub) SubmitPayment(_ context.Context, _, _, paymentID string) error {
	b.submitted = append(b.submitted, paymentID)
	return b.submitErr
}
func (b *bookingStub) ApplyPaymentDecision(_ context.Context, _, _ string, approved bool, _, _ string) error {
	b.decisions = append(b.decisions, approved)
	return b.decisionErr
}

func livePayable() model.PayableBooking {
	expires := paymentNow.Add(15 * time.Minute)
	return model.PayableBooking{
		BookingID: "booking", CustomerID: "customer", OrganizationID: "org", VenueID: "venue", CourtID: "court", Status: "PENDING_PAYMENT",
		LocalDate: "2026-12-02", StartMinute: 600, EndMinute: 660, StartsAt: paymentNow.Add(3 * time.Hour), HoldExpiresAt: &expires,
		TotalAmountVND: 120_000, Payable: true,
	}
}

func newPaymentService(repository *memoryRepository, booking *bookingStub) *paymentDomain.Service {
	sequence := 0
	return paymentDomain.NewService(repository, booking, func() string {
		sequence++
		return fmt.Sprintf("id-%d", sequence)
	}).WithClock(func() time.Time { return paymentNow })
}

func configuredRepository() *memoryRepository {
	repository := newMemoryRepository()
	repository.account = &model.PaymentAccount{VenueID: "venue", OrganizationID: "org", BankName: "Vietcombank", AccountNumber: "0123456789", AccountName: "SAN CAU LONG", QRFileID: "qr", Version: 2}
	repository.files["qr"] = model.File{ID: "qr", OrganizationID: "org", ContentType: "image/png", Content: pngImage}
	return repository
}

func TestAccountRequiresOwnerToChangeAndVenueAccessToRead(t *testing.T) {
	repository := newMemoryRepository()
	service := newPaymentService(repository, &bookingStub{})
	ctx := context.Background()

	if _, configured, err := service.GetAccount(ctx, staff, "venue"); err != nil || configured {
		t.Fatalf("empty account configured=%v err=%v", configured, err)
	}
	input := paymentDomain.AccountInput{VenueID: "venue", BankName: " Vietcombank ", AccountNumber: "0123 4567 89", AccountName: "SAN  CAU LONG"}
	if _, err := service.UpsertAccount(ctx, staff, input); !errors.Is(err, paymentException.ErrForbidden) {
		t.Fatalf("staff upsert err=%v", err)
	}
	created, err := service.UpsertAccount(ctx, owner, input)
	if err != nil || created.AccountNumber != "0123456789" || created.BankName != "Vietcombank" || created.AccountName != "SAN CAU LONG" || created.Version != 1 {
		t.Fatalf("created=%+v err=%v", created, err)
	}
	if _, err := service.UpsertAccount(ctx, owner, input); !errors.Is(err, paymentException.ErrVersionConflict) {
		t.Fatalf("second create err=%v", err)
	}
	input.Version = 1
	input.AccountNumber = "12-34"
	if _, err := service.UpsertAccount(ctx, owner, input); !errors.Is(err, paymentException.ErrInvalidInput) {
		t.Fatalf("bad number err=%v", err)
	}
	if _, err := service.UploadAccountQR(ctx, owner, "venue", []byte("not an image")); !errors.Is(err, paymentException.ErrImageInvalid) {
		t.Fatalf("bad QR err=%v", err)
	}
	if _, err := service.UploadAccountQR(ctx, staff, "venue", pngImage); !errors.Is(err, paymentException.ErrForbidden) {
		t.Fatalf("staff QR err=%v", err)
	}
	withQR, err := service.UploadAccountQR(ctx, owner, "venue", pngImage)
	if err != nil || withQR.QRFileID == "" {
		t.Fatalf("withQR=%+v err=%v", withQR, err)
	}
	if file, err := service.GetAccountQR(ctx, staff, "venue"); err != nil || file.ContentType != "image/png" {
		t.Fatalf("staff QR read file=%+v err=%v", file.ContentType, err)
	}
	if _, _, err := service.GetAccount(ctx, outsider, "venue"); !errors.Is(err, paymentException.ErrForbidden) {
		t.Fatalf("outsider err=%v", err)
	}
}

func TestStartBookingPaymentSnapshotsAccount(t *testing.T) {
	ctx := context.Background()
	repository := configuredRepository()
	booking := &bookingStub{payable: livePayable()}
	service := newPaymentService(repository, booking)

	if _, err := service.StartBookingPayment(ctx, model.Actor{ID: "intruder"}, "booking"); !errors.Is(err, paymentException.ErrNotFound) {
		t.Fatalf("intruder err=%v", err)
	}
	started, err := service.StartBookingPayment(ctx, customer, "booking")
	if err != nil || started.Status != "AWAITING_TRANSFER" || started.AmountVND != 120_000 || started.Payee.AccountNumber != "0123456789" ||
		!strings.HasPrefix(started.TransferReference, "BH") || len(started.TransferReference) != 10 || !started.ExpiresAt.Equal(*booking.payable.HoldExpiresAt) {
		t.Fatalf("started=%+v err=%v", started, err)
	}
	// The account changing later does not change what the customer was shown.
	repository.account.AccountNumber = "9999999999"
	again, err := service.StartBookingPayment(ctx, customer, "booking")
	if err != nil || again.ID != started.ID || again.Payee.AccountNumber != "0123456789" {
		t.Fatalf("again=%+v err=%v", again, err)
	}
	if file, err := service.GetBookingPaymentFile(ctx, customer, "booking", paymentDomain.FileKindQR); err != nil || file.ID != "qr" {
		t.Fatalf("QR=%+v err=%v", file.ID, err)
	}

	for name, test := range map[string]struct {
		repository *memoryRepository
		booking    *bookingStub
		want       error
	}{
		"no account":   {newMemoryRepository(), &bookingStub{payable: livePayable()}, paymentException.ErrPaymentAccountNotConfigured},
		"hold expired": {configuredRepository(), &bookingStub{payable: model.PayableBooking{BookingID: "booking", CustomerID: "customer"}}, paymentException.ErrBookingNotPayable},
		"booking down": {configuredRepository(), &bookingStub{payableErr: paymentException.ErrDependencyUnavailable}, paymentException.ErrDependencyUnavailable},
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := newPaymentService(test.repository, test.booking).StartBookingPayment(ctx, customer, "booking"); !errors.Is(err, test.want) {
				t.Fatalf("err=%v want %v", err, test.want)
			}
		})
	}
}

func TestSubmitEvidenceMovesBookingIntoReview(t *testing.T) {
	ctx := context.Background()
	repository := configuredRepository()
	booking := &bookingStub{payable: livePayable()}
	service := newPaymentService(repository, booking)
	started, err := service.StartBookingPayment(ctx, customer, "booking")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.SubmitEvidence(ctx, customer, "booking", []byte("text")); !errors.Is(err, paymentException.ErrImageInvalid) || len(booking.submitted) != 0 {
		t.Fatalf("bad image err=%v submitted=%v", err, booking.submitted)
	}
	submitted, err := service.SubmitEvidence(ctx, customer, "booking", pngImage)
	if err != nil || submitted.Status != "PENDING_REVIEW" || submitted.EvidenceFileID == "" || len(booking.submitted) != 1 || booking.submitted[0] != started.ID {
		t.Fatalf("submitted=%+v booking=%v err=%v", submitted, booking.submitted, err)
	}
	if _, err := service.SubmitEvidence(ctx, customer, "booking", pngImage); !errors.Is(err, paymentException.ErrEvidenceAlreadySubmitted) {
		t.Fatalf("second evidence err=%v", err)
	}
	if file, err := service.GetBookingPaymentFile(ctx, customer, "booking", paymentDomain.FileKindEvidence); err != nil || file.ID != submitted.EvidenceFileID {
		t.Fatalf("evidence err=%v", err)
	}

	// Booking refusing (the hold just expired) closes the payment.
	repository = configuredRepository()
	booking = &bookingStub{payable: livePayable(), submitErr: paymentException.ErrBookingNotPayable}
	service = newPaymentService(repository, booking)
	if _, err := service.StartBookingPayment(ctx, customer, "booking"); err != nil {
		t.Fatal(err)
	}
	if _, err := service.SubmitEvidence(ctx, customer, "booking", pngImage); !errors.Is(err, paymentException.ErrBookingNotPayable) {
		t.Fatalf("refused err=%v", err)
	}
	if current, _ := service.GetBookingPayment(ctx, customer, "booking"); current.Status != "EXPIRED" || current.EvidenceFileID != "" {
		t.Fatalf("refused payment=%+v", current)
	}
}

func reviewFixture(t *testing.T, booking *bookingStub) (*paymentDomain.Service, *memoryRepository, model.Payment) {
	t.Helper()
	repository := configuredRepository()
	booking.payable = livePayable()
	service := newPaymentService(repository, booking)
	if _, err := service.StartBookingPayment(context.Background(), customer, "booking"); err != nil {
		t.Fatal(err)
	}
	submitted, err := service.SubmitEvidence(context.Background(), customer, "booking", pngImage)
	if err != nil {
		t.Fatal(err)
	}
	return service, repository, submitted
}

func TestReviewPaymentAppliesDecisionToBooking(t *testing.T) {
	ctx := context.Background()
	booking := &bookingStub{}
	service, _, submitted := reviewFixture(t, booking)

	if _, err := service.ReviewPayment(ctx, outsider, paymentDomain.ReviewInput{PaymentID: submitted.ID, Approve: true}); !errors.Is(err, paymentException.ErrNotFound) {
		t.Fatalf("outsider err=%v", err)
	}
	if _, err := service.ReviewPayment(ctx, staff, paymentDomain.ReviewInput{PaymentID: submitted.ID}); !errors.Is(err, paymentException.ErrInvalidInput) {
		t.Fatalf("reject without note err=%v", err)
	}
	if file, err := service.GetTenantEvidence(ctx, staff, submitted.ID); err != nil || file.ID != submitted.EvidenceFileID {
		t.Fatalf("staff evidence err=%v", err)
	}
	approved, err := service.ReviewPayment(ctx, staff, paymentDomain.ReviewInput{PaymentID: submitted.ID, Approve: true})
	if err != nil || approved.Status != "SUCCEEDED" || approved.BookingSync != "DONE" || approved.ReviewedBy != "staff" || len(booking.decisions) != 1 || !booking.decisions[0] {
		t.Fatalf("approved=%+v decisions=%v err=%v", approved, booking.decisions, err)
	}
	if again, err := service.ReviewPayment(ctx, owner, paymentDomain.ReviewInput{PaymentID: submitted.ID, Approve: true}); err != nil || again.Status != "SUCCEEDED" || len(booking.decisions) != 1 {
		t.Fatalf("repeat=%+v err=%v", again, err)
	}
	if _, err := service.ReviewPayment(ctx, owner, paymentDomain.ReviewInput{PaymentID: submitted.ID, Note: "changed my mind"}); !errors.Is(err, paymentException.ErrPaymentNotReviewable) {
		t.Fatalf("opposite decision err=%v", err)
	}
}

func TestReviewPaymentWhenBookingIsDownOrRefuses(t *testing.T) {
	ctx := context.Background()
	booking := &bookingStub{}
	service, repository, submitted := reviewFixture(t, booking)

	booking.decisionErr = paymentException.ErrDependencyUnavailable
	rejected, err := service.ReviewPayment(ctx, staff, paymentDomain.ReviewInput{PaymentID: submitted.ID, Note: "not received"})
	if err != nil || rejected.Status != "FAILED" || rejected.BookingSync != "PENDING" || repository.syncFailure == "" {
		t.Fatalf("rejected=%+v err=%v", rejected, err)
	}
	synced, pending, err := service.SyncBookingDecisions(ctx, 10)
	if err != nil || synced != 0 || pending != 1 {
		t.Fatalf("still down synced=%d pending=%d err=%v", synced, pending, err)
	}
	booking.decisionErr = nil
	synced, pending, err = service.SyncBookingDecisions(ctx, 10)
	if err != nil || synced != 1 || pending != 0 || len(booking.decisions) != 3 || booking.decisions[2] {
		t.Fatalf("recovered synced=%d pending=%d decisions=%v err=%v", synced, pending, booking.decisions, err)
	}

	// The review expired at the start time: Booking refuses and the payment closes.
	booking = &bookingStub{}
	service, _, submitted = reviewFixture(t, booking)
	booking.decisionErr = paymentException.ErrBookingNotPayable
	closed, err := service.ReviewPayment(ctx, staff, paymentDomain.ReviewInput{PaymentID: submitted.ID, Approve: true})
	if !errors.Is(err, paymentException.ErrBookingNotPayable) || closed.Status != "EXPIRED" || closed.BookingSync != "DONE" {
		t.Fatalf("closed=%+v err=%v", closed, err)
	}
}

func TestListVenuePaymentsChecksScopeAndStatus(t *testing.T) {
	ctx := context.Background()
	service, _, _ := reviewFixture(t, &bookingStub{})
	items, err := service.ListVenuePayments(ctx, staff, "venue", "pending_review", 0)
	if err != nil || len(items) != 1 {
		t.Fatalf("items=%d err=%v", len(items), err)
	}
	if _, err := service.ListVenuePayments(ctx, staff, "venue", "WHATEVER", 0); !errors.Is(err, paymentException.ErrInvalidInput) {
		t.Fatalf("bad status err=%v", err)
	}
	if _, err := service.ListVenuePayments(ctx, outsider, "venue", "", 0); !errors.Is(err, paymentException.ErrForbidden) {
		t.Fatalf("outsider err=%v", err)
	}
}

func TestPaymentEffectiveStatusAndReference(t *testing.T) {
	payment := model.Payment{Status: "AWAITING_TRANSFER", ExpiresAt: paymentNow}
	if payment.EffectiveStatus(paymentNow) != "EXPIRED" || payment.EffectiveStatus(paymentNow.Add(-time.Second)) != "AWAITING_TRANSFER" {
		t.Fatal("effective status")
	}
	seen := map[string]bool{}
	for range 200 {
		reference := paymentDomain.NewTransferReference()
		if len(reference) != 10 || strings.ContainsAny(reference[2:], "01IO") {
			t.Fatalf("reference %q", reference)
		}
		seen[reference] = true
	}
	if len(seen) < 199 {
		t.Fatalf("references repeat: %d unique", len(seen))
	}
}
