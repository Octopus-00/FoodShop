package schedule

import (
	"regexp"
	"strconv"
	"strings"
	"time"
)

var storedTimePattern = regexp.MustCompile(`^(\d{2}):(\d{2})(?::(\d{2})(?:\.(\d{1,6}))?)?$`)

// IsOpenAt évalue un instant absolu dans le fuseau du planning. Les plages
// restent des heures civiles PostgreSQL et suivent la convention [début, fin).
// Une fin 24:00 représente la borne exclusive de la journée locale.
func IsOpenAt(logicalNow time.Time, timezone string, ranges []Range) (bool, error) {
	location, err := time.LoadLocation(timezone)
	if err != nil {
		return false, ErrInvalidSchedule
	}
	localNow := logicalNow.In(location)
	current := int64(localNow.Hour()*60*60+localNow.Minute()*60+localNow.Second())*1_000_000 +
		int64(localNow.Nanosecond()/int(time.Microsecond))

	open := false
	for _, value := range ranges {
		start, validStart := parseStoredTime(value.Start, false)
		end, validEnd := parseStoredTime(value.End, true)
		if !validStart || !validEnd || start >= end {
			return false, ErrInvalidSchedule
		}
		if current >= start && current < end {
			open = true
		}
	}
	return open, nil
}

func parseStoredTime(value string, allowMidnightEnd bool) (int64, bool) {
	parts := storedTimePattern.FindStringSubmatch(value)
	if parts == nil {
		return 0, false
	}
	hour, _ := strconv.Atoi(parts[1])
	minute, _ := strconv.Atoi(parts[2])
	second := 0
	if parts[3] != "" {
		second, _ = strconv.Atoi(parts[3])
	}
	fraction := parts[4]
	if fraction != "" {
		fraction += strings.Repeat("0", 6-len(fraction))
	}
	microseconds := 0
	if fraction != "" {
		microseconds, _ = strconv.Atoi(fraction)
	}
	if hour == 24 {
		if allowMidnightEnd && minute == 0 && second == 0 && microseconds == 0 {
			return 24 * 60 * 60 * 1_000_000, true
		}
		return 0, false
	}
	if hour > 23 || minute > 59 || second > 59 {
		return 0, false
	}
	return int64(hour*60*60+minute*60+second)*1_000_000 + int64(microseconds), true
}
