package stack

import (
	"testing"
	"time"
)

func TestPHPSecurityUntil(t *testing.T) {
	for _, v := range PHPVersions {
		if PHPSecurityUntil(v).IsZero() {
			t.Errorf("PHP %s has no end of security fixes", v)
		}
	}
	last := time.Date(2026, 12, 31, 23, 59, 0, 0, time.UTC)
	if PHPEnded("8.2", last) || !PHPEnded("8.2", last.Add(time.Minute)) || !PHPEnded("8.1", last) || PHPEnded("9.9", last) {
		t.Fatal("PHP 8.2 gets fixes through 31 Dec 2026, 8.1 no longer, and an unknown version is not judged")
	}
}
