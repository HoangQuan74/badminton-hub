// Package pricing owns pricing rules and the server-side price calculation.
package pricing

import (
	"sort"

	"github.com/kainguyen/badminton-hub/be/services/catalog/internal/constant"
	"github.com/kainguyen/badminton-hub/be/services/catalog/internal/domain/schedule"
	catalogException "github.com/kainguyen/badminton-hub/be/services/catalog/internal/exception"
	"github.com/kainguyen/badminton-hub/be/services/catalog/internal/model"
)

// ValidateRules checks each rule and rejects two rules with the same court
// scope, day type and priority whose ranges overlap, because neither would win.
func ValidateRules(rules []model.PricingRule, venueCourtIDs map[string]bool) error {
	if len(rules) > constant.PricingRulesMax {
		return catalogException.ErrInvalidInput
	}
	for _, rule := range rules {
		if rule.DayType != constant.DayTypeWeekday && rule.DayType != constant.DayTypeWeekend {
			return catalogException.ErrInvalidInput
		}
		if !schedule.ValidMinuteRange(rule.StartMinute, rule.EndMinute) {
			return catalogException.ErrInvalidInput
		}
		if rule.PricePerHourVND <= 0 || rule.PricePerHourVND > constant.PricingMaxPricePerHourVND {
			return catalogException.ErrInvalidInput
		}
		if rule.Priority < 0 || rule.Priority > constant.PricingPriorityMax {
			return catalogException.ErrInvalidInput
		}
		if rule.CourtID != "" && !venueCourtIDs[rule.CourtID] {
			return catalogException.ErrInvalidInput
		}
	}
	for left := range rules {
		for right := left + 1; right < len(rules); right++ {
			a, b := rules[left], rules[right]
			if a.CourtID == b.CourtID && a.DayType == b.DayType && a.Priority == b.Priority &&
				a.StartMinute < b.EndMinute && b.StartMinute < a.EndMinute {
				return catalogException.ErrPricingRuleConflict
			}
		}
	}
	return nil
}

// winningRule picks the rule for one 15-minute segment: court-specific rules
// beat venue-wide rules, then higher priority, then the lowest ID for stability.
func winningRule(rules []model.PricingRule, courtID, dayType string, minute int32) (model.PricingRule, bool) {
	var best model.PricingRule
	found := false
	for _, rule := range rules {
		if rule.DayType != dayType || (rule.CourtID != "" && rule.CourtID != courtID) {
			continue
		}
		if minute < rule.StartMinute || minute+constant.ScheduleMinuteStep > rule.EndMinute {
			continue
		}
		if !found || better(rule, best) {
			best, found = rule, true
		}
	}
	return best, found
}

func better(candidate, current model.PricingRule) bool {
	candidateSpecific, currentSpecific := candidate.CourtID != "", current.CourtID != ""
	if candidateSpecific != currentSpecific {
		return candidateSpecific
	}
	if candidate.Priority != current.Priority {
		return candidate.Priority > current.Priority
	}
	return candidate.ID < current.ID
}

// PriceRange prices [start, end) for one court and day type. Consecutive
// segments won by the same rule form one line; amounts round half up per line.
func PriceRange(rules []model.PricingRule, courtID, dayType string, start, end int32) ([]model.PriceLine, int64, error) {
	if !schedule.ValidMinuteRange(start, end) {
		return nil, 0, catalogException.ErrInvalidInput
	}
	var lines []model.PriceLine
	for minute := start; minute < end; minute += constant.ScheduleMinuteStep {
		rule, ok := winningRule(rules, courtID, dayType, minute)
		if !ok {
			return nil, 0, catalogException.ErrPriceNotConfigured
		}
		last := len(lines) - 1
		if last >= 0 && lines[last].RuleID == rule.ID && lines[last].EndMinute == minute {
			lines[last].EndMinute = minute + constant.ScheduleMinuteStep
			continue
		}
		lines = append(lines, model.PriceLine{
			RuleID:          rule.ID,
			StartMinute:     minute,
			EndMinute:       minute + constant.ScheduleMinuteStep,
			PricePerHourVND: rule.PricePerHourVND,
		})
	}

	var total int64
	for index := range lines {
		minutes := int64(lines[index].EndMinute - lines[index].StartMinute)
		lines[index].AmountVND = (lines[index].PricePerHourVND*minutes + 30) / 60
		total += lines[index].AmountVND
	}
	return lines, total, nil
}

// Uncovered lists open weekly ranges that have no applicable rule. When every
// court has the same gaps they are reported once without a court ID.
func Uncovered(days []model.OperatingDay, rules []model.PricingRule, courtIDs []string) []model.UncoveredRange {
	scopes := courtIDs
	if len(scopes) == 0 {
		scopes = []string{""}
	}

	perCourt := make([][]model.UncoveredRange, 0, len(scopes))
	for _, courtID := range scopes {
		var ranges []model.UncoveredRange
		for _, dayType := range []string{constant.DayTypeWeekday, constant.DayTypeWeekend} {
			for _, open := range openRanges(days, dayType) {
				ranges = append(ranges, gaps(rules, courtID, dayType, open[0], open[1])...)
			}
		}
		perCourt = append(perCourt, ranges)
	}

	if sameRanges(perCourt) {
		result := perCourt[0]
		for index := range result {
			result[index].CourtID = ""
		}
		return nonNil(result)
	}
	var result []model.UncoveredRange
	for index, ranges := range perCourt {
		for _, item := range ranges {
			item.CourtID = scopes[index]
			result = append(result, item)
		}
	}
	return nonNil(result)
}

// openRanges merges the opening hours of every weekday of a day type.
func openRanges(days []model.OperatingDay, dayType string) [][2]int32 {
	var ranges [][2]int32
	for _, day := range days {
		isWeekend := day.DayOfWeek == 0 || day.DayOfWeek == 6
		if (dayType == constant.DayTypeWeekend) != isWeekend {
			continue
		}
		ranges = append(ranges, [2]int32{day.OpensMinute, day.ClosesMinute})
	}
	sort.Slice(ranges, func(i, j int) bool { return ranges[i][0] < ranges[j][0] })
	var merged [][2]int32
	for _, item := range ranges {
		last := len(merged) - 1
		if last >= 0 && item[0] <= merged[last][1] {
			merged[last][1] = max(merged[last][1], item[1])
			continue
		}
		merged = append(merged, item)
	}
	return merged
}

func gaps(rules []model.PricingRule, courtID, dayType string, start, end int32) []model.UncoveredRange {
	var result []model.UncoveredRange
	for minute := start; minute < end; minute += constant.ScheduleMinuteStep {
		if _, ok := winningRule(rules, courtID, dayType, minute); ok {
			continue
		}
		last := len(result) - 1
		if last >= 0 && result[last].EndMinute == minute {
			result[last].EndMinute = minute + constant.ScheduleMinuteStep
			continue
		}
		result = append(result, model.UncoveredRange{DayType: dayType, StartMinute: minute, EndMinute: minute + constant.ScheduleMinuteStep})
	}
	return result
}

func sameRanges(perCourt [][]model.UncoveredRange) bool {
	for _, ranges := range perCourt[1:] {
		if len(ranges) != len(perCourt[0]) {
			return false
		}
		for index := range ranges {
			a, b := ranges[index], perCourt[0][index]
			if a.DayType != b.DayType || a.StartMinute != b.StartMinute || a.EndMinute != b.EndMinute {
				return false
			}
		}
	}
	return true
}

func nonNil(ranges []model.UncoveredRange) []model.UncoveredRange {
	if ranges == nil {
		return []model.UncoveredRange{}
	}
	return ranges
}
