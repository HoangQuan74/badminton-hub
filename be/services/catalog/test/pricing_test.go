package test

import (
	"errors"
	"reflect"
	"testing"

	"github.com/kainguyen/badminton-hub/be/services/catalog/internal/domain/pricing"
	catalogException "github.com/kainguyen/badminton-hub/be/services/catalog/internal/exception"
	"github.com/kainguyen/badminton-hub/be/services/catalog/internal/model"
)

const (
	courtA = "court-a"
	courtB = "court-b"
)

func hhmm(hours, minutes int32) int32 { return hours*60 + minutes }

var standardRules = []model.PricingRule{
	{ID: "weekday", DayType: "WEEKDAY", StartMinute: hhmm(6, 0), EndMinute: hhmm(22, 0), PricePerHourVND: 100_000},
	{ID: "weekday-peak", DayType: "WEEKDAY", StartMinute: hhmm(17, 0), EndMinute: hhmm(21, 0), PricePerHourVND: 150_000, Priority: 10},
	{ID: "weekend", DayType: "WEEKEND", StartMinute: hhmm(6, 0), EndMinute: hhmm(22, 0), PricePerHourVND: 120_000},
	{ID: "court-b-weekday", CourtID: courtB, DayType: "WEEKDAY", StartMinute: hhmm(6, 0), EndMinute: hhmm(22, 0), PricePerHourVND: 200_000},
}

func TestPriceRange(t *testing.T) {
	tests := []struct {
		name      string
		rules     []model.PricingRule
		courtID   string
		dayType   string
		start     int32
		end       int32
		wantTotal int64
		wantLines []model.PriceLine
		wantErr   error
	}{
		{
			name: "weekday off-peak one hour", rules: standardRules, courtID: courtA, dayType: "WEEKDAY",
			start: hhmm(8, 0), end: hhmm(9, 0), wantTotal: 100_000,
			wantLines: []model.PriceLine{{RuleID: "weekday", StartMinute: hhmm(8, 0), EndMinute: hhmm(9, 0), PricePerHourVND: 100_000, AmountVND: 100_000}},
		},
		{
			name: "range crossing into peak splits lines", rules: standardRules, courtID: courtA, dayType: "WEEKDAY",
			start: hhmm(16, 30), end: hhmm(18, 30), wantTotal: 50_000 + 225_000,
			wantLines: []model.PriceLine{
				{RuleID: "weekday", StartMinute: hhmm(16, 30), EndMinute: hhmm(17, 0), PricePerHourVND: 100_000, AmountVND: 50_000},
				{RuleID: "weekday-peak", StartMinute: hhmm(17, 0), EndMinute: hhmm(18, 30), PricePerHourVND: 150_000, AmountVND: 225_000},
			},
		},
		{
			name: "weekend uses weekend rule even at weekday peak time", rules: standardRules, courtID: courtA, dayType: "WEEKEND",
			start: hhmm(18, 0), end: hhmm(19, 0), wantTotal: 120_000,
			wantLines: []model.PriceLine{{RuleID: "weekend", StartMinute: hhmm(18, 0), EndMinute: hhmm(19, 0), PricePerHourVND: 120_000, AmountVND: 120_000}},
		},
		{
			name: "court specific rule beats venue peak with higher priority", rules: standardRules, courtID: courtB, dayType: "WEEKDAY",
			start: hhmm(18, 0), end: hhmm(19, 0), wantTotal: 200_000,
			wantLines: []model.PriceLine{{RuleID: "court-b-weekday", StartMinute: hhmm(18, 0), EndMinute: hhmm(19, 0), PricePerHourVND: 200_000, AmountVND: 200_000}},
		},
		{
			name:    "fractional amount rounds half up per line",
			rules:   []model.PricingRule{{ID: "odd", DayType: "WEEKDAY", StartMinute: 0, EndMinute: hhmm(24, 0), PricePerHourVND: 100_002}},
			courtID: courtA, dayType: "WEEKDAY", start: hhmm(10, 0), end: hhmm(10, 15), wantTotal: 25_001,
			wantLines: []model.PriceLine{{RuleID: "odd", StartMinute: hhmm(10, 0), EndMinute: hhmm(10, 15), PricePerHourVND: 100_002, AmountVND: 25_001}},
		},
		{name: "gap before opening price", rules: standardRules, courtID: courtA, dayType: "WEEKDAY", start: hhmm(5, 30), end: hhmm(6, 30), wantErr: catalogException.ErrPriceNotConfigured},
		{name: "no rules", courtID: courtA, dayType: "WEEKDAY", start: hhmm(8, 0), end: hhmm(9, 0), wantErr: catalogException.ErrPriceNotConfigured},
		{name: "misaligned range", rules: standardRules, courtID: courtA, dayType: "WEEKDAY", start: hhmm(8, 10), end: hhmm(9, 0), wantErr: catalogException.ErrInvalidInput},
		{name: "empty range", rules: standardRules, courtID: courtA, dayType: "WEEKDAY", start: hhmm(8, 0), end: hhmm(8, 0), wantErr: catalogException.ErrInvalidInput},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			lines, total, err := pricing.PriceRange(test.rules, test.courtID, test.dayType, test.start, test.end)
			if !errors.Is(err, test.wantErr) {
				t.Fatalf("err=%v want %v", err, test.wantErr)
			}
			if total != test.wantTotal || !reflect.DeepEqual(lines, test.wantLines) {
				t.Fatalf("total=%d lines=%+v", total, lines)
			}
		})
	}
}

func TestPriceRangeTieBreaksByLowestID(t *testing.T) {
	rules := []model.PricingRule{
		{ID: "b", DayType: "WEEKDAY", StartMinute: 0, EndMinute: hhmm(12, 0), PricePerHourVND: 2},
		{ID: "a", DayType: "WEEKDAY", StartMinute: hhmm(6, 0), EndMinute: hhmm(24, 0), PricePerHourVND: 1, Priority: 0},
	}
	lines, _, err := pricing.PriceRange(rules, courtA, "WEEKDAY", hhmm(7, 0), hhmm(8, 0))
	if err != nil || len(lines) != 1 || lines[0].RuleID != "a" {
		t.Fatalf("lines=%+v err=%v", lines, err)
	}
}

func TestValidateRules(t *testing.T) {
	courts := map[string]bool{courtA: true, courtB: true}
	valid := model.PricingRule{DayType: "WEEKDAY", StartMinute: hhmm(6, 0), EndMinute: hhmm(22, 0), PricePerHourVND: 100_000}
	with := func(change func(*model.PricingRule)) model.PricingRule {
		rule := valid
		change(&rule)
		return rule
	}
	tests := []struct {
		name  string
		rules []model.PricingRule
		want  error
	}{
		{name: "empty set", rules: nil},
		{name: "standard set", rules: []model.PricingRule{valid, with(func(r *model.PricingRule) { r.StartMinute, r.EndMinute, r.Priority = hhmm(17, 0), hhmm(21, 0), 10 })}},
		{name: "same range different court scope", rules: []model.PricingRule{valid, with(func(r *model.PricingRule) { r.CourtID = courtA })}},
		{name: "same range different day type", rules: []model.PricingRule{valid, with(func(r *model.PricingRule) { r.DayType = "WEEKEND" })}},
		{name: "touching ranges same priority", rules: []model.PricingRule{
			with(func(r *model.PricingRule) { r.EndMinute = hhmm(12, 0) }),
			with(func(r *model.PricingRule) { r.StartMinute = hhmm(12, 0) }),
		}},
		{name: "overlap same scope and priority", rules: []model.PricingRule{valid, with(func(r *model.PricingRule) { r.StartMinute = hhmm(21, 0); r.EndMinute = hhmm(23, 0) })}, want: catalogException.ErrPricingRuleConflict},
		{name: "unknown day type", rules: []model.PricingRule{with(func(r *model.PricingRule) { r.DayType = "HOLIDAY" })}, want: catalogException.ErrInvalidInput},
		{name: "zero price", rules: []model.PricingRule{with(func(r *model.PricingRule) { r.PricePerHourVND = 0 })}, want: catalogException.ErrInvalidInput},
		{name: "too expensive", rules: []model.PricingRule{with(func(r *model.PricingRule) { r.PricePerHourVND = 100_000_001 })}, want: catalogException.ErrInvalidInput},
		{name: "priority out of range", rules: []model.PricingRule{with(func(r *model.PricingRule) { r.Priority = 101 })}, want: catalogException.ErrInvalidInput},
		{name: "court of another venue", rules: []model.PricingRule{with(func(r *model.PricingRule) { r.CourtID = "court-x" })}, want: catalogException.ErrInvalidInput},
		{name: "end past midnight", rules: []model.PricingRule{with(func(r *model.PricingRule) { r.EndMinute = hhmm(24, 15) })}, want: catalogException.ErrInvalidInput},
		{name: "not 15 minute aligned", rules: []model.PricingRule{with(func(r *model.PricingRule) { r.StartMinute = hhmm(6, 5) })}, want: catalogException.ErrInvalidInput},
		{name: "too many rules", rules: make([]model.PricingRule, 201), want: catalogException.ErrInvalidInput},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if err := pricing.ValidateRules(test.rules, courts); !errors.Is(err, test.want) {
				t.Fatalf("err=%v want %v", err, test.want)
			}
		})
	}
}

func TestUncovered(t *testing.T) {
	weekdays := []model.OperatingDay{}
	for day := int32(1); day <= 5; day++ {
		weekdays = append(weekdays, model.OperatingDay{DayOfWeek: day, OpensMinute: hhmm(6, 0), ClosesMinute: hhmm(22, 0)})
	}
	allWeek := append([]model.OperatingDay{
		{DayOfWeek: 0, OpensMinute: hhmm(7, 0), ClosesMinute: hhmm(21, 0)},
		{DayOfWeek: 6, OpensMinute: hhmm(5, 0), ClosesMinute: hhmm(23, 0)},
	}, weekdays...)

	tests := []struct {
		name   string
		days   []model.OperatingDay
		rules  []model.PricingRule
		courts []string
		want   []model.UncoveredRange
	}{
		{name: "fully covered", days: weekdays, rules: standardRules, courts: []string{courtA, courtB}, want: []model.UncoveredRange{}},
		{name: "closed venue", rules: standardRules, courts: []string{courtA}, want: []model.UncoveredRange{}},
		{
			name: "weekend hours wider than weekend rule; merged across Saturday and Sunday",
			days: allWeek, rules: standardRules[:3], courts: []string{courtA, courtB},
			want: []model.UncoveredRange{
				{DayType: "WEEKEND", StartMinute: hhmm(5, 0), EndMinute: hhmm(6, 0)},
				{DayType: "WEEKEND", StartMinute: hhmm(22, 0), EndMinute: hhmm(23, 0)},
			},
		},
		{
			name: "only one court has a rule; gaps are reported per court",
			days: weekdays, rules: []model.PricingRule{standardRules[3]}, courts: []string{courtA, courtB},
			want: []model.UncoveredRange{{CourtID: courtA, DayType: "WEEKDAY", StartMinute: hhmm(6, 0), EndMinute: hhmm(22, 0)}},
		},
		{
			name: "no courts yet uses venue-wide rules",
			days: weekdays, courts: nil,
			want: []model.UncoveredRange{{DayType: "WEEKDAY", StartMinute: hhmm(6, 0), EndMinute: hhmm(22, 0)}},
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := pricing.Uncovered(test.days, test.rules, test.courts); !reflect.DeepEqual(got, test.want) {
				t.Fatalf("got=%+v want=%+v", got, test.want)
			}
		})
	}
}
