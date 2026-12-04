package api

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/pragadeesh-seekahost/vps-panel/internal/agentclient"
	"github.com/pragadeesh-seekahost/vps-panel/internal/agentproto"
	"github.com/pragadeesh-seekahost/vps-panel/internal/auth"
	"github.com/pragadeesh-seekahost/vps-panel/internal/fault"
	"github.com/pragadeesh-seekahost/vps-panel/internal/jobs"
	"github.com/pragadeesh-seekahost/vps-panel/internal/sites"
)

func TestFail(t *testing.T) {
	s := &Server{log: slog.New(slog.DiscardHandler)}
	for _, tc := range []struct {
		err    error
		status int
		code   string
		msg    string
	}{
		{fmt.Errorf("site 3: %w", fault.ErrNotFound), 404, "not_found", "Not found."},
		{sql.ErrNoRows, 404, "not_found", "Not found."},
		{jobs.ErrBusy, 409, "busy", jobs.ErrBusy.Error()},
		{fault.Invalid("pick a PHP version"), 422, "invalid", "pick a PHP version"},
		{&agentproto.Error{Code: agentproto.CodeNoSpace, Message: "disk full"}, 507, agentproto.CodeNoSpace, "disk full"},
		{&agentproto.Error{Code: "odd", Message: "x"}, 500, "odd", "x"},
		{fmt.Errorf("%w (connect: refused)", agentclient.ErrUnavailable), 502, "agent_unavailable", agentclient.ErrUnavailable.Error()},
		{&sites.WPError{}, 422, "wordpress", ""},
		{auth.ErrTicketExpired, 401, "expired", auth.ErrTicketExpired.Error()},
		{&auth.ErrRateLimited{RetryAfter: 1500 * time.Millisecond}, 429, "rate_limited", ""},
		{errors.New("disk I/O error"), 500, "internal", "Something went wrong. Please try again."},
	} {
		w := httptest.NewRecorder()
		s.fail(w, tc.err)
		var body errorBody
		json.Unmarshal(w.Body.Bytes(), &body)
		if w.Code != tc.status || body.Error.Code != tc.code || (tc.msg != "" && body.Error.Message != tc.msg) {
			t.Errorf("%v: %d %+v, want %d %s %q", tc.err, w.Code, body.Error, tc.status, tc.code, tc.msg)
		}
	}
}
