package schedule

import (
	"strings"
	"time"
	_ "time/tzdata"

	"github.com/kainguyen/badminton-hub/be/services/catalog/internal/constant"
	catalogException "github.com/kainguyen/badminton-hub/be/services/catalog/internal/exception"
	"github.com/kainguyen/badminton-hub/be/services/catalog/internal/model"
)

const localDateLayout = "2006-01-02"

// ValidMinuteRange reports a non-empty [start, end) range of whole 15-minute steps within one day.
func ValidMinuteRange(start, end int32) bool {
	return start >= 0 && end <= constant.ScheduleMinutesPerDay && start < end &&
		start%constant.ScheduleMinuteStep == 0 && end%constant.ScheduleMinuteStep == 0
}

// NormalizeOperatingDays validates a full weekly set and returns it sorted by weekday.
func NormalizeOperatingDays(days []model.OperatingDay) ([]model.OperatingDay, error) {
	if len(days) > 7 {
		return nil, catalogException.ErrInvalidOperatingHours
	}
	var byDay [7]*model.OperatingDay
	for index := range days {
		day := days[index]
		if day.DayOfWeek < 0 || day.DayOfWeek > 6 || byDay[day.DayOfWeek] != nil || !ValidMinuteRange(day.OpensMinute, day.ClosesMinute) {
			return nil, catalogException.ErrInvalidOperatingHours
		}
		byDay[day.DayOfWeek] = &day
	}
	result := make([]model.OperatingDay, 0, len(days))
	for _, day := range byDay {
		if day != nil {
			result = append(result, *day)
		}
	}
	return result, nil
}

// LoadLocation accepts IANA names only; "Local" would depend on the host.
func LoadLocation(name string) (*time.Location, error) {
	if strings.TrimSpace(name) == "" || name == "Local" {
		return nil, catalogException.ErrInvalidInput
	}
	location, err := time.LoadLocation(name)
	if err != nil {
		return nil, catalogException.ErrInvalidInput
	}
	return location, nil
}

// ParseLocalDate parses YYYY-MM-DD as midnight in the venue location.
func ParseLocalDate(value string, location *time.Location) (time.Time, error) {
	date, err := time.ParseInLocation(localDateLayout, strings.TrimSpace(value), location)
	if err != nil {
		return time.Time{}, catalogException.ErrInvalidInput
	}
	return date, nil
}

// LocalInstant converts a venue-local date and minute of day to an instant;
// minute 1440 is midnight of the next day.
func LocalInstant(date time.Time, minute int32) time.Time {
	return time.Date(date.Year(), date.Month(), date.Day(), int(minute/60), int(minute%60), 0, 0, date.Location())
}

// FormatLocalDate renders a date in the canonical YYYY-MM-DD form.
func FormatLocalDate(date time.Time) string {
	return date.Format(localDateLayout)
}

// HoursForDate resolves the opening range for one local date; ok is false when closed.
func HoursForDate(schedule model.VenueSchedule, date time.Time) (opens, closes int32, ok bool) {
	key := FormatLocalDate(date)
	for _, exception := range schedule.Exceptions {
		if exception.LocalDate == key {
			if exception.IsClosed {
				return 0, 0, false
			}
			return exception.OpensMinute, exception.ClosesMinute, true
		}
	}
	weekday := int32(date.Weekday())
	for _, day := range schedule.Days {
		if day.DayOfWeek == weekday {
			return day.OpensMinute, day.ClosesMinute, true
		}
	}
	return 0, 0, false
}

// DayType classifies a date for pricing; Saturday and Sunday are weekend.
func DayType(date time.Time) string {
	switch date.Weekday() {
	case time.Saturday, time.Sunday:
		return constant.DayTypeWeekend
	default:
		return constant.DayTypeWeekday
	}
}
