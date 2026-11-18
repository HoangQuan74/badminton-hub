// Package model holds Payment's domain types.
package model

import "time"

type Actor struct {
	ID          string
	IsAdmin     bool
	VenueScopes []VenueScope
}

type VenueScope struct {
	OrganizationID string
	VenueID        string
	Role           string
}

// PaymentAccount is a venue's receiving bank account.
type PaymentAccount struct {
	VenueID        string    `json:"venue_id"`
	OrganizationID string    `json:"organization_id"`
	BankName       string    `json:"bank_name"`
	AccountNumber  string    `json:"account_number"`
	AccountName    string    `json:"account_name"`
	QRFileID       string    `json:"qr_file_id,omitempty"`
	Version        int64     `json:"version"`
	UpdatedAt      time.Time `json:"updated_at"`
}

// PayableBooking is Booking's view of what may be paid.
type PayableBooking struct {
	BookingID      string
	CustomerID     string
	OrganizationID string
	VenueID        string
	CourtID        string
	Status         string
	LocalDate      string
	StartMinute    int32
	EndMinute      int32
	StartsAt       time.Time
	HoldExpiresAt  *time.Time
	TotalAmountVND int64
	Payable        bool
}

type Payment struct {
	ID                string
	BookingID         string
	CustomerID        string
	OrganizationID    string
	VenueID           string
	CourtID           string
	LocalDate         string
	StartMinute       int32
	EndMinute         int32
	StartsAt          time.Time
	AmountVND         int64
	Status            string
	Method            string
	Payee             PaymentAccount
	TransferReference string
	EvidenceFileID    string
	ExpiresAt         time.Time
	SubmittedAt       *time.Time
	ReviewedBy        string
	ReviewedAt        *time.Time
	ReviewNote        string
	BookingSync       string
	CreatedAt         time.Time
}

// EffectiveStatus reports an unpaid payment past its deadline as EXPIRED even
// before anything rewrites the row.
func (p Payment) EffectiveStatus(now time.Time) string {
	if p.Status == "AWAITING_TRANSFER" && !p.ExpiresAt.After(now) {
		return "EXPIRED"
	}
	return p.Status
}

type File struct {
	ID             string
	OrganizationID string
	Purpose        string
	ContentType    string
	Content        []byte
}
