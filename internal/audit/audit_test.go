package audit

import (
	"context"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/pragadeesh-seekahost/vps-panel/internal/store"
)

func newLog(t *testing.T) (*Log, *store.DB, string) {
	t.Helper()
	dir := t.TempDir()
	db, err := store.Open(context.Background(), filepath.Join(dir, "state.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	mirror := filepath.Join(dir, "audit.log")
	return New(db, slog.New(slog.NewTextHandler(io.Discard, nil)), mirror), db, mirror
}

func TestChainVerifiesAndDetectsTampering(t *testing.T) {
	ctx := context.Background()
	l, db, mirror := newLog(t)
	for _, a := range []string{"panel.claim", "auth.login", "service.restart"} {
		if err := l.Record(ctx, Entry{Actor: "owner@example.com", ActorID: 1, IP: "203.0.113.9", Action: a, Target: "nginx", Result: ResultOK, Details: map[string]string{"k": "v"}}); err != nil {
			t.Fatal(err)
		}
	}
	res, err := l.Verify(ctx)
	if err != nil || !res.OK || res.Entries != 3 {
		t.Fatalf("intact chain: %+v %v", res, err)
	}

	list, err := l.List(ctx, 0, 10)
	if err != nil || len(list) != 3 || list[0].Action != "service.restart" || list[0].Details["k"] != "v" {
		t.Fatalf("list: %+v %v", list, err)
	}
	if older, _ := l.List(ctx, list[0].ID, 10); len(older) != 2 {
		t.Fatalf("pagination returned %d", len(older))
	}

	raw, _ := os.ReadFile(mirror)
	if strings.Count(string(raw), "\n") != 3 {
		t.Fatalf("mirror has %q", raw)
	}

	if _, err := db.Exec(`UPDATE audit_log SET target = 'mariadb' WHERE id = 2`); err != nil {
		t.Fatal(err)
	}
	res, _ = l.Verify(ctx)
	if res.OK || res.BrokenAt != 2 {
		t.Fatalf("edit not detected: %+v", res)
	}

	l2, db2, _ := newLog(t)
	for i := 0; i < 3; i++ {
		l2.Record(ctx, Entry{Actor: "a", Action: "x", Result: ResultOK})
	}
	db2.Exec(`DELETE FROM audit_log WHERE id = 2`)
	if res, _ := l2.Verify(ctx); res.OK || res.BrokenAt != 3 {
		t.Fatalf("deletion not detected: %+v", res)
	}
}
