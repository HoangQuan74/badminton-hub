package handler

import (
	"fmt"
	"regexp"
	"strconv"
)

var localTimePattern = regexp.MustCompile(`^([01][0-9]|2[0-4]):([0-5][0-9])$`)

// parseLocalTime converts venue-local "HH:MM" to minutes of day; "24:00" is
// accepted only as a closing time and is validated by the owning service.
func parseLocalTime(value string) (int32, error) {
	match := localTimePattern.FindStringSubmatch(value)
	if match == nil {
		return 0, fmt.Errorf("invalid time %q", value)
	}
	hours, _ := strconv.Atoi(match[1])
	minutes, _ := strconv.Atoi(match[2])
	if hours == 24 && minutes != 0 {
		return 0, fmt.Errorf("invalid time %q", value)
	}
	return int32(hours*60 + minutes), nil
}

func formatLocalTime(minute int32) string {
	return fmt.Sprintf("%02d:%02d", minute/60, minute%60)
}
