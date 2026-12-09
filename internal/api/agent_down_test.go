package api

import (
	"fmt"
	"net/http"
	"strings"
	"syscall"
	"testing"

	"github.com/pragadeesh-seekahost/vps-panel/internal/agentclient"
)

// With the agent stopped, every request gets an answer that says so, never "Something went wrong".
func TestEveryRouteWithTheAgentDown(t *testing.T) {
	e, owner := permissionWorld(t, "owner")
	if rec := owner.do("POST", "/api/v1/auth/confirm", map[string]string{"password": password}); rec.Code != http.StatusOK {
		t.Fatalf("confirm: %d %s", rec.Code, rec.Body)
	}
	e.agent.err = fmt.Errorf("%w (dial: %w)", agentclient.ErrUnavailable, syscall.ECONNREFUSED)
	said := 0
	for _, k := range apiRoutes(t, e.h) {
		if streams[k.String()] || k.String() == "POST /api/v1/auth/logout" {
			continue
		}
		rec := owner.do(k.method, samplePath(k.route), sampleBody(k.method))
		e.server.jobs.Wait()
		if rec.Code == http.StatusInternalServerError || strings.Contains(rec.Body.String(), `"internal"`) {
			t.Errorf("%s: %d %s", k, rec.Code, rec.Body)
		}
		if strings.Contains(rec.Body.String(), "agent_unavailable") {
			said++
		}
	}
	t.Logf("%d routes said the agent is not responding", said)
	if said < 30 {
		t.Errorf("only %d routes reached the stopped agent", said)
	}
}
