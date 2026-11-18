package schedulegrpc

import (
	"time"

	"github.com/kainguyen/badminton-hub/be/services/catalog/internal/constant"
	"github.com/kainguyen/badminton-hub/be/services/catalog/internal/model"
	catalogV2 "github.com/kainguyen/badminton-hub/contracts/gen/catalog/v2"
)

func scheduleResponse(value model.VenueSchedule) *catalogV2.VenueScheduleResponse {
	days := make([]*catalogV2.OperatingDay, 0, len(value.Days))
	for _, day := range value.Days {
		days = append(days, &catalogV2.OperatingDay{DayOfWeek: day.DayOfWeek, OpensMinute: day.OpensMinute, ClosesMinute: day.ClosesMinute})
	}
	exceptions := make([]*catalogV2.ScheduleException, 0, len(value.Exceptions))
	for _, exception := range value.Exceptions {
		exceptions = append(exceptions, exceptionMessage(exception))
	}
	return &catalogV2.VenueScheduleResponse{Schedule: &catalogV2.VenueSchedule{
		VenueId:                value.VenueID,
		OrganizationId:         value.OrganizationID,
		Timezone:               value.Timezone,
		HoursVersion:           value.HoursVersion,
		Days:                   days,
		Exceptions:             exceptions,
		CancellationPolicyCode: constant.CancellationPolicyDefault,
	}}
}

func exceptionMessage(value model.ScheduleException) *catalogV2.ScheduleException {
	return &catalogV2.ScheduleException{
		Id:           value.ID,
		VenueId:      value.VenueID,
		LocalDate:    value.LocalDate,
		IsClosed:     value.IsClosed,
		OpensMinute:  value.OpensMinute,
		ClosesMinute: value.ClosesMinute,
		Reason:       value.Reason,
		CreatedAt:    formatTime(value.CreatedAt),
	}
}

func pricingResponse(value model.PricingRules) *catalogV2.PricingRulesResponse {
	rules := make([]*catalogV2.PricingRule, 0, len(value.Rules))
	for _, rule := range value.Rules {
		rules = append(rules, &catalogV2.PricingRule{
			Id:              rule.ID,
			CourtId:         rule.CourtID,
			DayType:         rule.DayType,
			StartMinute:     rule.StartMinute,
			EndMinute:       rule.EndMinute,
			PricePerHourVnd: rule.PricePerHourVND,
			Priority:        rule.Priority,
		})
	}
	uncovered := make([]*catalogV2.UncoveredRange, 0, len(value.Uncovered))
	for _, item := range value.Uncovered {
		uncovered = append(uncovered, &catalogV2.UncoveredRange{CourtId: item.CourtID, DayType: item.DayType, StartMinute: item.StartMinute, EndMinute: item.EndMinute})
	}
	return &catalogV2.PricingRulesResponse{VenueId: value.VenueID, PricingVersion: value.Version, Rules: rules, Uncovered: uncovered}
}

func quoteResponse(value model.PriceQuote) *catalogV2.PriceQuoteResponse {
	lines := make([]*catalogV2.PriceLine, 0, len(value.Lines))
	for _, line := range value.Lines {
		lines = append(lines, &catalogV2.PriceLine{
			RuleId:          line.RuleID,
			StartMinute:     line.StartMinute,
			EndMinute:       line.EndMinute,
			PricePerHourVnd: line.PricePerHourVND,
			AmountVnd:       line.AmountVND,
		})
	}
	return &catalogV2.PriceQuoteResponse{
		CourtId:        value.CourtID,
		VenueId:        value.VenueID,
		OrganizationId: value.OrganizationID,
		Timezone:       value.Timezone,
		LocalDate:      value.LocalDate,
		StartMinute:    value.StartMinute,
		EndMinute:      value.EndMinute,
		StartsAt:       formatTime(value.StartsAt),
		EndsAt:         formatTime(value.EndsAt),
		TotalVnd:       value.TotalVND,
		Lines:          lines,
		PricingVersion: value.PricingVersion,
	}
}

func formatTime(value time.Time) string {
	if value.IsZero() {
		return ""
	}
	return value.UTC().Format(time.RFC3339)
}
