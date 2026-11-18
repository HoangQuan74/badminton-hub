package test

import (
	"context"
	"errors"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	paymentDomain "github.com/kainguyen/badminton-hub/be/services/payment/internal/domain/payment"
	paymentException "github.com/kainguyen/badminton-hub/be/services/payment/internal/exception"
	"github.com/kainguyen/badminton-hub/be/services/payment/internal/model"
	paymentPostgres "github.com/kainguyen/badminton-hub/be/services/payment/internal/repository/postgres/payment"
)

// The domain flow against the real SQL, with Booking stubbed.
func TestManualTransferInPostgres(t *testing.T) {
	databaseURL := os.Getenv("TEST_PAYMENT_DATABASE_URL")
	if databaseURL == "" {
		t.Skip("TEST_PAYMENT_DATABASE_URL must point to a disposable migrated database")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, databaseURL)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	venue, organization, bookingID := uuid.NewString(), uuid.NewString(), uuid.NewString()
	t.Cleanup(func() {
		_, _ = pool.Exec(ctx, `DELETE FROM payment.payment_intents WHERE venue_id = $1`, venue)
		_, _ = pool.Exec(ctx, `DELETE FROM payment.venue_payment_account_changes WHERE venue_id = $1`, venue)
		_, _ = pool.Exec(ctx, `DELETE FROM payment.venue_payment_accounts WHERE venue_id = $1`, venue)
		_, _ = pool.Exec(ctx, `DELETE FROM payment.files WHERE organization_id = $1`, organization)
	})
	ownerActor := model.Actor{ID: uuid.NewString(), VenueScopes: []model.VenueScope{{VenueID: venue, OrganizationID: organization, Role: "tenant_owner"}}}
	staffActor := model.Actor{ID: uuid.NewString(), VenueScopes: []model.VenueScope{{VenueID: venue, OrganizationID: organization, Role: "tenant_staff"}}}
	customerActor := model.Actor{ID: uuid.NewString()}
	payable := livePayable()
	payable.BookingID, payable.CustomerID, payable.OrganizationID, payable.VenueID, payable.CourtID = bookingID, customerActor.ID, organization, venue, uuid.NewString()
	expires := time.Now().Add(15 * time.Minute).UTC().Truncate(time.Second)
	payable.HoldExpiresAt = &expires
	booking := &bookingStub{payable: payable}
	service := paymentDomain.NewService(paymentPostgres.NewRepository(pool), booking, uuid.NewString)

	if _, err := service.StartBookingPayment(ctx, customerActor, bookingID); !errors.Is(err, paymentException.ErrPaymentAccountNotConfigured) {
		t.Fatalf("no account err=%v", err)
	}
	account, err := service.UpsertAccount(ctx, ownerActor, paymentDomain.AccountInput{VenueID: venue, BankName: "ACB", AccountNumber: "12345678", AccountName: "OWNER"})
	if err != nil || account.Version != 1 {
		t.Fatalf("account=%+v err=%v", account, err)
	}
	if _, err := service.UpsertAccount(ctx, ownerActor, paymentDomain.AccountInput{VenueID: venue, BankName: "ACB", AccountNumber: "87654321", AccountName: "OWNER", Version: 7}); !errors.Is(err, paymentException.ErrVersionConflict) {
		t.Fatalf("stale err=%v", err)
	}
	if account, err = service.UploadAccountQR(ctx, ownerActor, venue, pngImage); err != nil || account.Version != 2 || account.QRFileID == "" {
		t.Fatalf("QR account=%+v err=%v", account, err)
	}
	var changes int
	if err := pool.QueryRow(ctx, `SELECT COUNT(*) FROM payment.venue_payment_account_changes WHERE venue_id = $1`, venue).Scan(&changes); err != nil || changes != 2 {
		t.Fatalf("account history=%d err=%v", changes, err)
	}

	// Concurrent starts produce one open payment.
	var group sync.WaitGroup
	ids := make([]string, 6)
	for index := range ids {
		group.Add(1)
		go func() {
			defer group.Done()
			payment, err := service.StartBookingPayment(ctx, customerActor, bookingID)
			if err != nil {
				t.Errorf("start err=%v", err)
				return
			}
			ids[index] = payment.ID
		}()
	}
	group.Wait()
	for _, id := range ids {
		if id != ids[0] {
			t.Fatalf("payments=%v", ids)
		}
	}
	started, err := service.GetBookingPayment(ctx, customerActor, bookingID)
	if err != nil || started.Payee.QRFileID != account.QRFileID || started.Payee.AccountNumber != "12345678" || started.LocalDate != payable.LocalDate {
		t.Fatalf("started=%+v err=%v", started, err)
	}

	submitted, err := service.SubmitEvidence(ctx, customerActor, bookingID, pngImage)
	if err != nil || submitted.Status != "PENDING_REVIEW" || submitted.SubmittedAt == nil {
		t.Fatalf("submitted=%+v err=%v", submitted, err)
	}
	queue, err := service.ListVenuePayments(ctx, staffActor, venue, "PENDING_REVIEW", 10)
	if err != nil || len(queue) != 1 || queue[0].ID != started.ID {
		t.Fatalf("queue=%+v err=%v", queue, err)
	}
	if file, err := service.GetTenantEvidence(ctx, staffActor, started.ID); err != nil || len(file.Content) != len(pngImage) {
		t.Fatalf("evidence err=%v", err)
	}

	// Booking is down: the approval is recorded and Cron finishes it later.
	booking.decisionErr = paymentException.ErrDependencyUnavailable
	approved, err := service.ReviewPayment(ctx, staffActor, paymentDomain.ReviewInput{PaymentID: started.ID, Approve: true, Note: "seen on statement"})
	if err != nil || approved.Status != "SUCCEEDED" || approved.BookingSync != "PENDING" || approved.ReviewedBy != staffActor.ID {
		t.Fatalf("approved=%+v err=%v", approved, err)
	}
	booking.decisionErr = nil
	if synced, pending, err := service.SyncBookingDecisions(ctx, 500); err != nil || synced < 1 || pending != 0 {
		t.Fatalf("sync synced=%d pending=%d err=%v", synced, pending, err)
	}
	final, err := service.GetBookingPayment(ctx, customerActor, bookingID)
	if err != nil || final.Status != "SUCCEEDED" || final.BookingSync != "DONE" {
		t.Fatalf("final=%+v err=%v", final, err)
	}
	if _, err := service.ReviewPayment(ctx, ownerActor, paymentDomain.ReviewInput{PaymentID: started.ID, Note: "no"}); !errors.Is(err, paymentException.ErrPaymentNotReviewable) {
		t.Fatalf("second decision err=%v", err)
	}
}
