package agent

import (
	"bytes"
	"context"
	"strings"
	"testing"
)

func TestLowPriority(t *testing.T) {
	for _, tc := range []struct {
		low  bool
		nice string
		idle bool
	}{{false, "0", false}, {true, "10", true}} {
		var out bytes.Buffer
		if _, err := runProc(context.Background(), Proc{Name: "sh", Args: []string{"-c", `ps -o ni= -p $$; ionice -p $$`}, Stdout: &out, UID: -1, Low: tc.low}); err != nil {
			t.Fatal(err)
		}
		lines := strings.Split(strings.TrimSpace(out.String()), "\n")
		if len(lines) != 2 || strings.TrimSpace(lines[0]) != tc.nice || (lines[1] == "idle") != tc.idle {
			t.Errorf("low=%v: %q", tc.low, out.String())
		}
	}
}
