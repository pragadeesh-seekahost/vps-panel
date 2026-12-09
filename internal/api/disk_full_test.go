package api

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
)

// When the disk is full, the answer says so instead of "Something went wrong".
func TestFullDiskIsNamed(t *testing.T) {
	e := newEnv(t, &fakeAgent{})
	ctx := context.Background()
	var pages int
	if err := e.db.QueryRowContext(ctx, `PRAGMA page_count`).Scan(&pages); err != nil {
		t.Fatal(err)
	}
	if _, err := e.db.ExecContext(ctx, `PRAGMA max_page_count = `+strconv.Itoa(pages+2)); err != nil {
		t.Fatal(err)
	}
	var full error
	for i := 0; full == nil; i++ {
		_, full = e.db.ExecContext(ctx, `INSERT INTO settings (key, value) VALUES (?, ?)`, "filler"+strconv.Itoa(i), strings.Repeat("x", 1000))
	}
	rec := httptest.NewRecorder()
	e.server.fail(rec, full)
	if rec.Code != http.StatusInsufficientStorage || !strings.Contains(rec.Body.String(), "disk is full") {
		t.Fatalf("%v: %d %s", full, rec.Code, rec.Body)
	}
}
