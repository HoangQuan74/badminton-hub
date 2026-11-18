package handler

import (
	bookingV1 "github.com/kainguyen/badminton-hub/contracts/gen/booking/v1"
	catalogV2 "github.com/kainguyen/badminton-hub/contracts/gen/catalog/v2"
)

type operatingDayJSON struct {
	DayOfWeek int32  `json:"day_of_week"`
	Opens     string `json:"opens"`
	Closes    string `json:"closes"`
}

type scheduleExceptionJSON struct {
	ID       string  `json:"id"`
	Date     string  `json:"date"`
	IsClosed bool    `json:"is_closed"`
	Opens    *string `json:"opens,omitempty"`
	Closes   *string `json:"closes,omitempty"`
	Reason   string  `json:"reason"`
}

type cancellationPolicyJSON struct {
	Code string `json:"code"`
}

type venueScheduleJSON struct {
	VenueID            string                  `json:"venue_id"`
	Timezone           string                  `json:"timezone"`
	Version            int32                   `json:"version"`
	Days               []operatingDayJSON      `json:"days"`
	Exceptions         []scheduleExceptionJSON `json:"exceptions"`
	CancellationPolicy cancellationPolicyJSON  `json:"cancellation_policy"`
}

type pricingRuleJSON struct {
	ID              string  `json:"id,omitempty"`
	CourtID         *string `json:"court_id"`
	DayType         string  `json:"day_type"`
	Start           string  `json:"start"`
	End             string  `json:"end"`
	PricePerHourVND int64   `json:"price_per_hour_vnd"`
	Priority        int32   `json:"priority"`
}

type uncoveredRangeJSON struct {
	CourtID *string `json:"court_id"`
	DayType string  `json:"day_type"`
	Start   string  `json:"start"`
	End     string  `json:"end"`
}

type pricingRulesJSON struct {
	VenueID   string               `json:"venue_id"`
	Version   int32                `json:"version"`
	Rules     []pricingRuleJSON    `json:"rules"`
	Uncovered []uncoveredRangeJSON `json:"uncovered"`
}

type priceLineJSON struct {
	RuleID          string `json:"rule_id"`
	Start           string `json:"start"`
	End             string `json:"end"`
	PricePerHourVND int64  `json:"price_per_hour_vnd"`
	AmountVND       int64  `json:"amount_vnd"`
}

type priceQuoteJSON struct {
	CourtID  string          `json:"court_id"`
	Date     string          `json:"date"`
	Start    string          `json:"start"`
	End      string          `json:"end"`
	StartsAt string          `json:"starts_at"`
	EndsAt   string          `json:"ends_at"`
	TotalVND int64           `json:"total_vnd"`
	Lines    []priceLineJSON `json:"lines"`
}

type courtBlockJSON struct {
	ID         string  `json:"id"`
	CourtID    string  `json:"court_id"`
	VenueID    string  `json:"venue_id"`
	Date       string  `json:"date"`
	Start      string  `json:"start"`
	End        string  `json:"end"`
	StartsAt   string  `json:"starts_at"`
	EndsAt     string  `json:"ends_at"`
	Reason     string  `json:"reason"`
	Note       string  `json:"note"`
	Active     bool    `json:"active"`
	CreatedBy  string  `json:"created_by"`
	CreatedAt  string  `json:"created_at"`
	ReleasedAt *string `json:"released_at"`
}

func optionalString(value string) *string {
	if value == "" {
		return nil
	}
	return &value
}

func mapSchedule(value *catalogV2.VenueSchedule) venueScheduleJSON {
	result := venueScheduleJSON{
		VenueID:            value.GetVenueId(),
		Timezone:           value.GetTimezone(),
		Version:            value.GetHoursVersion(),
		Days:               []operatingDayJSON{},
		Exceptions:         []scheduleExceptionJSON{},
		CancellationPolicy: cancellationPolicyJSON{Code: value.GetCancellationPolicyCode()},
	}
	for _, day := range value.GetDays() {
		result.Days = append(result.Days, operatingDayJSON{DayOfWeek: day.GetDayOfWeek(), Opens: formatLocalTime(day.GetOpensMinute()), Closes: formatLocalTime(day.GetClosesMinute())})
	}
	for _, exception := range value.GetExceptions() {
		result.Exceptions = append(result.Exceptions, mapException(exception))
	}
	return result
}

func mapException(value *catalogV2.ScheduleException) scheduleExceptionJSON {
	result := scheduleExceptionJSON{ID: value.GetId(), Date: value.GetLocalDate(), IsClosed: value.GetIsClosed(), Reason: value.GetReason()}
	if !value.GetIsClosed() {
		opens, closes := formatLocalTime(value.GetOpensMinute()), formatLocalTime(value.GetClosesMinute())
		result.Opens, result.Closes = &opens, &closes
	}
	return result
}

func mapPricingRules(value *catalogV2.PricingRulesResponse) pricingRulesJSON {
	result := pricingRulesJSON{VenueID: value.GetVenueId(), Version: value.GetPricingVersion(), Rules: []pricingRuleJSON{}, Uncovered: []uncoveredRangeJSON{}}
	for _, rule := range value.GetRules() {
		result.Rules = append(result.Rules, pricingRuleJSON{
			ID:              rule.GetId(),
			CourtID:         optionalString(rule.GetCourtId()),
			DayType:         rule.GetDayType(),
			Start:           formatLocalTime(rule.GetStartMinute()),
			End:             formatLocalTime(rule.GetEndMinute()),
			PricePerHourVND: rule.GetPricePerHourVnd(),
			Priority:        rule.GetPriority(),
		})
	}
	for _, item := range value.GetUncovered() {
		result.Uncovered = append(result.Uncovered, uncoveredRangeJSON{
			CourtID: optionalString(item.GetCourtId()),
			DayType: item.GetDayType(),
			Start:   formatLocalTime(item.GetStartMinute()),
			End:     formatLocalTime(item.GetEndMinute()),
		})
	}
	return result
}

func mapPriceQuote(value *catalogV2.PriceQuoteResponse) priceQuoteJSON {
	result := priceQuoteJSON{
		CourtID:  value.GetCourtId(),
		Date:     value.GetLocalDate(),
		Start:    formatLocalTime(value.GetStartMinute()),
		End:      formatLocalTime(value.GetEndMinute()),
		StartsAt: value.GetStartsAt(),
		EndsAt:   value.GetEndsAt(),
		TotalVND: value.GetTotalVnd(),
		Lines:    []priceLineJSON{},
	}
	for _, line := range value.GetLines() {
		result.Lines = append(result.Lines, priceLineJSON{
			RuleID:          line.GetRuleId(),
			Start:           formatLocalTime(line.GetStartMinute()),
			End:             formatLocalTime(line.GetEndMinute()),
			PricePerHourVND: line.GetPricePerHourVnd(),
			AmountVND:       line.GetAmountVnd(),
		})
	}
	return result
}

func mapCourtBlock(value *bookingV1.CourtBlock) courtBlockJSON {
	return courtBlockJSON{
		ID:         value.GetId(),
		CourtID:    value.GetCourtId(),
		VenueID:    value.GetVenueId(),
		Date:       value.GetLocalDate(),
		Start:      formatLocalTime(value.GetStartMinute()),
		End:        formatLocalTime(value.GetEndMinute()),
		StartsAt:   value.GetStartsAt(),
		EndsAt:     value.GetEndsAt(),
		Reason:     value.GetReason(),
		Note:       value.GetNote(),
		Active:     value.GetActive(),
		CreatedBy:  value.GetCreatedBy(),
		CreatedAt:  value.GetCreatedAt(),
		ReleasedAt: optionalString(value.GetReleasedAt()),
	}
}
