package agent

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/pragadeesh-seekahost/vps-panel/internal/agentproto"
)

func TestRequireFree(t *testing.T) {
	w := &WebStack{OS: testOS}
	free := uint64(0)
	var asked string
	w.FreeBytes = func(p string) (uint64, error) { asked = p; return free, nil }

	free = spaceReserve + 600<<20
	if err := w.requireFree("/var/lib/mysql", 500<<20, "import this database"); err != nil {
		t.Fatalf("enough space refused: %v", err)
	}
	if asked != "/var/lib/mysql" {
		t.Fatalf("checked %q", asked)
	}
	free = spaceReserve + 100<<20
	err := w.requireFree("/", 500<<20, "install mariadb")
	var ae *agentproto.Error
	if !errors.As(err, &ae) || ae.Code != agentproto.CodeNoSpace ||
		!strings.Contains(ae.Message, "install mariadb: it needs about 500.0 MB") || !strings.Contains(ae.Message, "only 1.1 GB is free") {
		t.Fatalf("not enough space: %v", err)
	}
	// If the space cannot be read, the job goes ahead.
	w.FreeBytes = func(string) (uint64, error) { return 0, errors.New("statfs failed") }
	if err := w.requireFree("/", 1<<40, "anything"); err != nil {
		t.Fatalf("unreadable space blocked the job: %v", err)
	}
	// The real reading works on this machine.
	w.FreeBytes = nil
	w.Root = t.TempDir()
	if n, err := w.freeBytes("/does/not/exist/yet"); err != nil || n == 0 {
		t.Fatalf("free bytes of a path still to be created: %d %v", n, err)
	}
}

// Jobs refuse before they change anything when the disk is nearly full.
func TestJobsCheckSpace(t *testing.T) {
	w, fs := newTestStack(t)
	w.FreeBytes = func(string) (uint64, error) { return spaceReserve, nil }
	ctx := context.Background()
	_, err := w.Install(ctx, agentproto.StackInstallParams{Component: "mariadb"})
	var ae *agentproto.Error
	if !errors.As(err, &ae) || ae.Code != agentproto.CodeNoSpace {
		t.Fatalf("stack install: %v", err)
	}
	for _, c := range fs.cmds {
		if strings.Contains(c, "apt-get") {
			t.Fatalf("installed anyway: %v", fs.cmds)
		}
	}
	sec := &SecurityOps{Stack: w}
	if _, err := sec.Install(ctx, "clamav"); !errors.As(err, &ae) || ae.Code != agentproto.CodeNoSpace {
		t.Fatalf("security install: %v", err)
	}
}
