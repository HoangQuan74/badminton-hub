package paymentgrpc

import (
	"context"
	"time"

	platformService "github.com/kainguyen/badminton-hub/be/platform/service"
	paymentDomain "github.com/kainguyen/badminton-hub/be/services/payment/internal/domain/payment"
	paymentException "github.com/kainguyen/badminton-hub/be/services/payment/internal/exception"
	"github.com/kainguyen/badminton-hub/be/services/payment/internal/model"
	paymentV1 "github.com/kainguyen/badminton-hub/contracts/gen/payment/v1"
)

type PaymentService interface {
	GetAccount(ctx context.Context, actor model.Actor, venueID string) (model.PaymentAccount, bool, error)
	UpsertAccount(ctx context.Context, actor model.Actor, input paymentDomain.AccountInput) (model.PaymentAccount, error)
	UploadAccountQR(ctx context.Context, actor model.Actor, venueID string, content []byte) (model.PaymentAccount, error)
	GetAccountQR(ctx context.Context, actor model.Actor, venueID string) (model.File, error)
	StartBookingPayment(ctx context.Context, actor model.Actor, bookingID string) (model.Payment, error)
	GetBookingPayment(ctx context.Context, actor model.Actor, bookingID string) (model.Payment, error)
	SubmitEvidence(ctx context.Context, actor model.Actor, bookingID string, content []byte) (model.Payment, error)
	GetBookingPaymentFile(ctx context.Context, actor model.Actor, bookingID string, kind paymentDomain.FileKind) (model.File, error)
	ListVenuePayments(ctx context.Context, actor model.Actor, venueID, status string, limit int32) ([]model.Payment, error)
	GetTenantEvidence(ctx context.Context, actor model.Actor, paymentID string) (model.File, error)
	ReviewPayment(ctx context.Context, actor model.Actor, input paymentDomain.ReviewInput) (model.Payment, error)
	SyncBookingDecisions(ctx context.Context, limit int32) (int, int, error)
}

type Authorizer interface {
	RequireTenantActor(ctx context.Context) (model.Actor, error)
	RequireCustomer(ctx context.Context) (model.Actor, error)
	RequireServiceCaller(ctx context.Context, service string) error
}

type PaymentServer struct {
	paymentV1.UnimplementedPaymentServiceServer
	service    PaymentService
	authorizer Authorizer
	now        func() time.Time
}

func NewPaymentServer(service PaymentService, authorizer Authorizer) *PaymentServer {
	return &PaymentServer{service: service, authorizer: authorizer, now: time.Now}
}

func (s *PaymentServer) StartBookingPayment(ctx context.Context, request *paymentV1.BookingPaymentRequest) (*paymentV1.PaymentResponse, error) {
	return s.customerPayment(ctx, func(actor model.Actor) (model.Payment, error) {
		return s.service.StartBookingPayment(ctx, actor, request.GetBookingId())
	})
}

func (s *PaymentServer) GetBookingPayment(ctx context.Context, request *paymentV1.BookingPaymentRequest) (*paymentV1.PaymentResponse, error) {
	return s.customerPayment(ctx, func(actor model.Actor) (model.Payment, error) {
		return s.service.GetBookingPayment(ctx, actor, request.GetBookingId())
	})
}

func (s *PaymentServer) SubmitTransferEvidence(ctx context.Context, request *paymentV1.SubmitTransferEvidenceRequest) (*paymentV1.PaymentResponse, error) {
	return s.customerPayment(ctx, func(actor model.Actor) (model.Payment, error) {
		return s.service.SubmitEvidence(ctx, actor, request.GetBookingId(), request.GetContent())
	})
}

func (s *PaymentServer) customerPayment(ctx context.Context, work func(model.Actor) (model.Payment, error)) (*paymentV1.PaymentResponse, error) {
	actor, err := s.authorizer.RequireCustomer(ctx)
	if err != nil {
		return nil, err
	}
	payment, err := work(actor)
	if err != nil {
		return nil, paymentException.MapError(err)
	}
	return &paymentV1.PaymentResponse{Payment: s.paymentMessage(payment)}, nil
}

func (s *PaymentServer) GetBookingPaymentFile(ctx context.Context, request *paymentV1.GetBookingPaymentFileRequest) (*paymentV1.FileContentResponse, error) {
	actor, err := s.authorizer.RequireCustomer(ctx)
	if err != nil {
		return nil, err
	}
	kind := paymentDomain.FileKind(0)
	switch request.GetKind() {
	case paymentV1.PaymentFileKind_PAYMENT_FILE_KIND_QR:
		kind = paymentDomain.FileKindQR
	case paymentV1.PaymentFileKind_PAYMENT_FILE_KIND_EVIDENCE:
		kind = paymentDomain.FileKindEvidence
	}
	return fileResponse(s.service.GetBookingPaymentFile(ctx, actor, request.GetBookingId(), kind))
}

func (s *PaymentServer) GetVenuePaymentAccount(ctx context.Context, request *paymentV1.VenueRequest) (*paymentV1.PaymentAccountResponse, error) {
	actor, err := s.authorizer.RequireTenantActor(ctx)
	if err != nil {
		return nil, err
	}
	account, configured, err := s.service.GetAccount(ctx, actor, request.GetVenueId())
	if err != nil {
		return nil, paymentException.MapError(err)
	}
	return &paymentV1.PaymentAccountResponse{Account: accountMessage(account), Configured: configured}, nil
}

func (s *PaymentServer) UpsertVenuePaymentAccount(ctx context.Context, request *paymentV1.UpsertVenuePaymentAccountRequest) (*paymentV1.PaymentAccountResponse, error) {
	actor, err := s.authorizer.RequireTenantActor(ctx)
	if err != nil {
		return nil, err
	}
	account, err := s.service.UpsertAccount(ctx, actor, paymentDomain.AccountInput{
		VenueID: request.GetVenueId(), BankName: request.GetBankName(), AccountNumber: request.GetAccountNumber(),
		AccountName: request.GetAccountName(), Version: request.GetVersion(),
	})
	if err != nil {
		return nil, paymentException.MapError(err)
	}
	return &paymentV1.PaymentAccountResponse{Account: accountMessage(account), Configured: true}, nil
}

func (s *PaymentServer) UploadVenuePaymentQR(ctx context.Context, request *paymentV1.UploadVenuePaymentQRRequest) (*paymentV1.PaymentAccountResponse, error) {
	actor, err := s.authorizer.RequireTenantActor(ctx)
	if err != nil {
		return nil, err
	}
	account, err := s.service.UploadAccountQR(ctx, actor, request.GetVenueId(), request.GetContent())
	if err != nil {
		return nil, paymentException.MapError(err)
	}
	return &paymentV1.PaymentAccountResponse{Account: accountMessage(account), Configured: true}, nil
}

func (s *PaymentServer) GetVenuePaymentQR(ctx context.Context, request *paymentV1.VenueRequest) (*paymentV1.FileContentResponse, error) {
	actor, err := s.authorizer.RequireTenantActor(ctx)
	if err != nil {
		return nil, err
	}
	return fileResponse(s.service.GetAccountQR(ctx, actor, request.GetVenueId()))
}

func (s *PaymentServer) ListVenuePayments(ctx context.Context, request *paymentV1.ListVenuePaymentsRequest) (*paymentV1.ListPaymentsResponse, error) {
	actor, err := s.authorizer.RequireTenantActor(ctx)
	if err != nil {
		return nil, err
	}
	items, err := s.service.ListVenuePayments(ctx, actor, request.GetVenueId(), request.GetStatus(), request.GetLimit())
	if err != nil {
		return nil, paymentException.MapError(err)
	}
	response := &paymentV1.ListPaymentsResponse{Items: make([]*paymentV1.Payment, 0, len(items))}
	for _, item := range items {
		response.Items = append(response.Items, s.paymentMessage(item))
	}
	return response, nil
}

func (s *PaymentServer) GetTenantPaymentEvidence(ctx context.Context, request *paymentV1.PaymentRequest) (*paymentV1.FileContentResponse, error) {
	actor, err := s.authorizer.RequireTenantActor(ctx)
	if err != nil {
		return nil, err
	}
	return fileResponse(s.service.GetTenantEvidence(ctx, actor, request.GetPaymentId()))
}

func (s *PaymentServer) ReviewPayment(ctx context.Context, request *paymentV1.ReviewPaymentRequest) (*paymentV1.PaymentResponse, error) {
	actor, err := s.authorizer.RequireTenantActor(ctx)
	if err != nil {
		return nil, err
	}
	payment, err := s.service.ReviewPayment(ctx, actor, paymentDomain.ReviewInput{PaymentID: request.GetPaymentId(), Approve: request.GetApprove(), Note: request.GetNote()})
	if err != nil {
		return nil, paymentException.MapError(err)
	}
	return &paymentV1.PaymentResponse{Payment: s.paymentMessage(payment)}, nil
}

func (s *PaymentServer) SyncBookingDecisions(ctx context.Context, request *paymentV1.SyncBookingDecisionsRequest) (*paymentV1.SyncBookingDecisionsResponse, error) {
	if err := s.authorizer.RequireServiceCaller(ctx, platformService.Cron); err != nil {
		return nil, err
	}
	synced, pending, err := s.service.SyncBookingDecisions(ctx, request.GetLimit())
	if err != nil {
		return nil, paymentException.MapError(err)
	}
	return &paymentV1.SyncBookingDecisionsResponse{Synced: int32(synced), Pending: int32(pending)}, nil
}

func fileResponse(file model.File, err error) (*paymentV1.FileContentResponse, error) {
	if err != nil {
		return nil, paymentException.MapError(err)
	}
	return &paymentV1.FileContentResponse{ContentType: file.ContentType, Content: file.Content}, nil
}

func accountMessage(account model.PaymentAccount) *paymentV1.PaymentAccount {
	message := &paymentV1.PaymentAccount{
		VenueId: account.VenueID, BankName: account.BankName, AccountNumber: account.AccountNumber, AccountName: account.AccountName,
		HasQr: account.QRFileID != "", Version: account.Version,
	}
	if !account.UpdatedAt.IsZero() {
		message.UpdatedAt = formatTime(account.UpdatedAt)
	}
	return message
}

func (s *PaymentServer) paymentMessage(value model.Payment) *paymentV1.Payment {
	message := &paymentV1.Payment{
		Id: value.ID, BookingId: value.BookingID, VenueId: value.VenueID, OrganizationId: value.OrganizationID, CustomerId: value.CustomerID,
		Status: value.EffectiveStatus(s.now()), Method: value.Method, AmountVnd: value.AmountVND, TransferReference: value.TransferReference,
		Payee: accountMessage(value.Payee), HasEvidence: value.EvidenceFileID != "", ExpiresAt: formatTime(value.ExpiresAt),
		ReviewNote: value.ReviewNote, BookingSynced: value.BookingSync != "PENDING", CreatedAt: formatTime(value.CreatedAt),
		CourtId: value.CourtID, LocalDate: value.LocalDate, StartMinute: value.StartMinute, EndMinute: value.EndMinute, StartsAt: formatTime(value.StartsAt),
	}
	if value.SubmittedAt != nil {
		message.SubmittedAt = formatTime(*value.SubmittedAt)
	}
	if value.ReviewedAt != nil {
		message.ReviewedAt = formatTime(*value.ReviewedAt)
	}
	return message
}

func formatTime(value time.Time) string {
	return value.UTC().Format(time.RFC3339)
}
