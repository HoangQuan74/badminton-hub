package constant

import "time"

const (
	RoleTenantOwner = "tenant_owner"
	RoleTenantStaff = "tenant_staff"
	RoleVenueStaff  = "venue_staff"

	PaymentStatusAwaitingTransfer = "AWAITING_TRANSFER"
	PaymentStatusPendingReview    = "PENDING_REVIEW"
	PaymentStatusSucceeded        = "SUCCEEDED"
	PaymentStatusFailed           = "FAILED"
	PaymentStatusExpired          = "EXPIRED"

	PaymentMethodManualTransfer = "MANUAL_TRANSFER"

	BookingSyncNone    = "NONE"
	BookingSyncPending = "PENDING"
	BookingSyncDone    = "DONE"

	FilePurposeQR       = "PAYMENT_QR"
	FilePurposeEvidence = "TRANSFER_EVIDENCE"
	MaxImageBytes       = 5 * 1024 * 1024
	MaxMessageBytes     = MaxImageBytes + 1024*1024

	BankNameMaxLength    = 100
	AccountNameMaxLength = 100
	ReviewNoteMaxLength  = 500

	// TransferReferencePrefix starts the code customers write in the transfer
	// note so the venue can match the bank statement line.
	TransferReferencePrefix = "BH"
	TransferReferenceLength = 8

	ListPaymentsDefaultLimit = 50
	ListPaymentsMaxLimit     = 100
	SyncDefaultLimit         = 50
	SyncMaxLimit             = 500
	SyncErrorMaxLength       = 500

	DefaultDependencyTimeout = 3 * time.Second
)
