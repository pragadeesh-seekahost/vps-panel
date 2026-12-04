// Package format writes values for people: sizes and shortened text.
package format

import (
	"fmt"
	"unicode/utf8"
)

// Bytes writes a size the way the web app does: "512 B", "1.5 KB", "3.0 GB".
func Bytes[T int64 | uint64](n T) string {
	if n < 1024 {
		return fmt.Sprintf("%d B", n)
	}
	v, unit := float64(n)/1024, 0
	for v >= 1024 && unit < 5 {
		v /= 1024
		unit++
	}
	return fmt.Sprintf("%.1f %cB", v, "KMGTPE"[unit])
}

// Truncate shortens s to at most n bytes, "…" included, without splitting
// a character.
func Truncate(s string, n int) string {
	const mark = "…"
	if len(s) <= n {
		return s
	}
	cut := max(n-len(mark), 0)
	for cut > 0 && !utf8.RuneStart(s[cut]) {
		cut--
	}
	return s[:cut] + mark
}
