package agent

import (
	"strings"
	"testing"
	"unicode/utf8"
)

func TestUpdateErrorIsTheLastLine(t *testing.T) {
	if got := lastLine([]byte("downloading\nskpanel: the signature does not match\n")); got != "the signature does not match" {
		t.Errorf("got %q", got)
	}
	long := lastLine([]byte("skpanel: x" + strings.Repeat("é", 400)))
	if !utf8.ValidString(long) || len(long) > 300 {
		t.Errorf("long line: %d bytes, valid UTF-8 %v", len(long), utf8.ValidString(long))
	}
}
