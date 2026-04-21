package dateutil

import (
	"strings"
	"time"
)

// DefaultLocale matches ccusage's DEFAULT_LOCALE — en-CA gives ISO YYYY-MM-DD.
const DefaultLocale = "en-CA"

// LoadLocation resolves an IANA timezone. Empty string → Local.
func LoadLocation(tz string) (*time.Location, error) {
	if tz == "" {
		return time.Local, nil
	}
	return time.LoadLocation(tz)
}

// FormatDate renders the timestamp in the given timezone as YYYY-MM-DD.
func FormatDate(t time.Time, loc *time.Location) string {
	if loc == nil {
		loc = time.Local
	}
	return t.In(loc).Format("2006-01-02")
}

// FormatMonth renders as YYYY-MM.
func FormatMonth(t time.Time, loc *time.Location) string {
	if loc == nil {
		loc = time.Local
	}
	return t.In(loc).Format("2006-01")
}

// FormatWeek returns YYYY-MM-DD of the first day of the week containing t,
// where startDay is 0=Sun..6=Sat.
func FormatWeek(t time.Time, loc *time.Location, startDay int) string {
	if loc == nil {
		loc = time.Local
	}
	local := t.In(loc)
	shift := (int(local.Weekday()) - startDay + 7) % 7
	first := local.AddDate(0, 0, -shift)
	return first.Format("2006-01-02")
}

// ToFilterKey converts YYYY-MM-DD to YYYYMMDD.
func ToFilterKey(ymd string) string {
	return strings.ReplaceAll(ymd, "-", "")
}

// InDateRange reports whether ymd (YYYY-MM-DD) is within the inclusive [since, until] range,
// where since/until are optional YYYYMMDD strings. Empty means unbounded.
func InDateRange(ymd, since, until string) bool {
	key := ToFilterKey(ymd)
	if since != "" && key < since {
		return false
	}
	if until != "" && key > until {
		return false
	}
	return true
}

// NormalizeFilterDate accepts YYYY-MM-DD or YYYYMMDD and returns YYYYMMDD.
func NormalizeFilterDate(s string) string {
	return strings.ReplaceAll(s, "-", "")
}
