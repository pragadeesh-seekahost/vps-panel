package stack

import "time"

// PHPVersions are the PHP versions the panel offers, oldest first.
var PHPVersions = []string{"8.1", "8.2", "8.3", "8.4", "8.5"}

// phpSecurityUntil is the last day PHP's developers fix security problems in each version, as
// php.net/supported-versions lists them.
var phpSecurityUntil = map[string]time.Time{
	"8.1": time.Date(2025, 12, 31, 0, 0, 0, 0, time.UTC),
	"8.2": time.Date(2026, 12, 31, 0, 0, 0, 0, time.UTC),
	"8.3": time.Date(2027, 12, 31, 0, 0, 0, 0, time.UTC),
	"8.4": time.Date(2028, 12, 31, 0, 0, 0, 0, time.UTC),
	"8.5": time.Date(2029, 12, 31, 0, 0, 0, 0, time.UTC),
}

// PHPSecurityUntil is the last day PHP version v gets security fixes.
func PHPSecurityUntil(v string) time.Time { return phpSecurityUntil[v] }

// PHPEnded says whether PHP version v no longer gets security fixes at now.
func PHPEnded(v string, now time.Time) bool {
	until, ok := phpSecurityUntil[v]
	return ok && !now.Before(until.AddDate(0, 0, 1))
}
