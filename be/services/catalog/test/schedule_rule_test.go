package test

import (
	"errors"
	"testing"
	"time"

	"github.com/kainguyen/badminton-hub/be/services/catalog/internal/domain/schedule"
	catalogException "github.com/kainguyen/badminton-hub/be/services/catalog/internal/exception"
	"github.com/kainguyen/badminton-hub/be/services/catalog/internal/model"
)

func TestNormalizeOperatingDays(t *testing.T) {
	day := func(weekday, opens, closes int32) model.OperatingDay {
		return model.OperatingDay{DayOfWeek: weekday, OpensMinute: opens, ClosesMinute: closes}
	}
	tests := []struct {
		name    string
		days    []model.OperatingDay
		want    []int32
		wantErr error
	}{
		{name: "all closed", days: nil, want: []int32{}},
		{name: "sorted output", days: []model.OperatingDay{day(6, 0, 1440), day(1, 360, 1320)}, want: []int32{1, 6}},
		{name: "duplicate weekday", days: []model.OperatingDay{day(1, 360, 600), day(1, 700, 800)}, wantErr: catalogException.ErrInvalidOperatingHours},
		{name: "weekday out of range", days: []model.OperatingDay{day(7, 360, 600)}, wantErr: catalogException.ErrInvalidOperatingHours},
		{name: "closes before opens", days: []model.OperatingDay{day(1, 600, 360)}, wantErr: catalogException.ErrInvalidOperatingHours},
		{name: "overnight not supported", days: []model.OperatingDay{day(1, 1080, 1500)}, wantErr: catalogException.ErrInvalidOperatingHours},
		{name: "not 15 minute step", days: []model.OperatingDay{day(1, 365, 600)}, wantErr: catalogException.ErrInvalidOperatingHours},
		{name: "more than 7 days", days: make([]model.OperatingDay, 8), wantErr: catalogException.ErrInvalidOperatingHours},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got, err := schedule.NormalizeOperatingDays(test.days)
			if !errors.Is(err, test.wantErr) {
				t.Fatalf("err=%v", err)
			}
			if err != nil {
				return
			}
			if len(got) != len(test.want) {
				t.Fatalf("got=%+v", got)
			}
			for index := range got {
				if got[index].DayOfWeek != test.want[index] {
					t.Fatalf("got=%+v", got)
				}
			}
		})
	}
}

func TestHoursForDateAndDayType(t *testing.T) {
	location, err := schedule.LoadLocation("Asia/Ho_Chi_Minh")
	if err != nil {
		t.Fatal(err)
	}
	current := model.VenueSchedule{
		Days: []model.OperatingDay{{DayOfWeek: 1, OpensMinute: 360, ClosesMinute: 1320}, {DayOfWeek: 6, OpensMinute: 300, ClosesMinute: 1380}},
		Exceptions: []model.ScheduleException{
			{LocalDate: "2026-12-07", IsClosed: true},
			{LocalDate: "2026-12-14", OpensMinute: 600, ClosesMinute: 900},
		},
	}
	tests := []struct {
		date          string
		opens, closes int32
		open          bool
		dayType       string
	}{
		{date: "2026-11-30", opens: 360, closes: 1320, open: true, dayType: "WEEKDAY"}, // Monday
		{date: "2026-12-01", open: false, dayType: "WEEKDAY"},                          // Tuesday: no weekly hours
		{date: "2026-12-05", opens: 300, closes: 1380, open: true, dayType: "WEEKEND"}, // Saturday
		{date: "2026-12-06", open: false, dayType: "WEEKEND"},                          // Sunday
		{date: "2026-12-07", open: false, dayType: "WEEKDAY"},                          // Monday closed by exception
		{date: "2026-12-14", opens: 600, closes: 900, open: true, dayType: "WEEKDAY"},  // Monday with special hours
	}
	for _, test := range tests {
		t.Run(test.date, func(t *testing.T) {
			date, err := schedule.ParseLocalDate(test.date, location)
			if err != nil {
				t.Fatal(err)
			}
			opens, closes, open := schedule.HoursForDate(current, date)
			if opens != test.opens || closes != test.closes || open != test.open || schedule.DayType(date) != test.dayType {
				t.Fatalf("opens=%d closes=%d open=%v dayType=%s", opens, closes, open, schedule.DayType(date))
			}
		})
	}
}

func TestLocalInstantConvertsVenueTimeToUTC(t *testing.T) {
	tests := []struct {
		timezone string
		date     string
		minute   int32
		want     string
	}{
		{timezone: "Asia/Ho_Chi_Minh", date: "2026-12-01", minute: 18 * 60, want: "2026-12-01T11:00:00Z"},
		{timezone: "Asia/Ho_Chi_Minh", date: "2026-12-01", minute: 1440, want: "2026-12-01T17:00:00Z"},
		{timezone: "Asia/Bangkok", date: "2026-12-01", minute: 6 * 60, want: "2026-11-30T23:00:00Z"},
		// New York switches to daylight time on 2026-03-08; minutes stay wall-clock.
		{timezone: "America/New_York", date: "2026-03-07", minute: 9 * 60, want: "2026-03-07T14:00:00Z"},
		{timezone: "America/New_York", date: "2026-03-08", minute: 9 * 60, want: "2026-03-08T13:00:00Z"},
	}
	for _, test := range tests {
		t.Run(test.timezone+" "+test.date, func(t *testing.T) {
			location, err := schedule.LoadLocation(test.timezone)
			if err != nil {
				t.Fatal(err)
			}
			date, err := schedule.ParseLocalDate(test.date, location)
			if err != nil {
				t.Fatal(err)
			}
			if got := schedule.LocalInstant(date, test.minute).UTC().Format(time.RFC3339); got != test.want {
				t.Fatalf("got=%s want=%s", got, test.want)
			}
		})
	}
	for _, name := range []string{"", "Local", "Mars/Olympus"} {
		if _, err := schedule.LoadLocation(name); !errors.Is(err, catalogException.ErrInvalidInput) {
			t.Fatalf("timezone %q accepted", name)
		}
	}
}
