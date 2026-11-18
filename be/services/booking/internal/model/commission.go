package model

import "time"

// CommissionRule is the platform's cut for online bookings of one target:
// the whole platform, one organization or one venue.
type CommissionRule struct {
	ID             string
	Scope          string
	OrganizationID string
	VenueID        string
	RateBPS        int32
	FixedFeeVND    int64
	MinFeeVND      int64
	MaxFeeVND      *int64
	Note           string
	Version        int32
	UpdatedBy      string
	UpdatedAt      time.Time
}

// CommissionSnapshot is stored on the booking so later rule changes never
// apply to it.
type CommissionSnapshot struct {
	RuleID      string `json:"rule_id"`
	Scope       string `json:"scope"`
	Version     int32  `json:"version"`
	RateBPS     int32  `json:"rate_bps"`
	FixedFeeVND int64  `json:"fixed_fee_vnd"`
	MinFeeVND   int64  `json:"min_fee_vnd"`
	MaxFeeVND   *int64 `json:"max_fee_vnd,omitempty"`
}

// Fee splits amount into the platform fee and the venue receivable:
// round_half_up(amount * rate / 10000) + fixed, capped by MaxFeeVND, raised to
// MinFeeVND and never above amount.
func (r CommissionRule) Fee(amount int64) (platformFee, venueReceivable int64) {
	if amount <= 0 {
		return 0, 0
	}
	fee := (amount*int64(r.RateBPS)+5000)/10000 + r.FixedFeeVND
	if r.MaxFeeVND != nil && fee > *r.MaxFeeVND {
		fee = *r.MaxFeeVND
	}
	if fee < r.MinFeeVND {
		fee = r.MinFeeVND
	}
	if fee > amount {
		fee = amount
	}
	return fee, amount - fee
}

func (r CommissionRule) Snapshot() CommissionSnapshot {
	return CommissionSnapshot{
		RuleID: r.ID, Scope: r.Scope, Version: r.Version, RateBPS: r.RateBPS,
		FixedFeeVND: r.FixedFeeVND, MinFeeVND: r.MinFeeVND, MaxFeeVND: r.MaxFeeVND,
	}
}
