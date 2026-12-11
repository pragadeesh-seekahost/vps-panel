package sites

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/pragadeesh-seekahost/vps-panel/internal/agentproto"
	"github.com/pragadeesh-seekahost/vps-panel/internal/jobs"
)

func TestSetRedirects(t *testing.T) {
	svc, ag, r := newService(t)
	ctx := context.Background()
	site, _, err := svc.Create(ctx, CreateRequest{Domain: "a.com", Kind: "php", PHP: "8.3", WWW: "apex"}, 1)
	if err != nil {
		t.Fatal(err)
	}
	r.Wait()

	in := []agentproto.Redirect{{From: " /old ", To: "/new"}, {From: "/caf%C3%A9", To: "https://b.com/x", Code: 302}}
	_, job, err := svc.SetRedirects(ctx, site.ID, in, 1)
	if err != nil {
		t.Fatal(err)
	}
	r.Wait()
	if j, _ := r.Get(ctx, job.ID); j.State != jobs.StateSucceeded {
		t.Fatalf("job: %+v", j)
	}
	want := []agentproto.Redirect{{From: "/old", To: "/new", Code: 301}, {From: "/café", To: "https://b.com/x", Code: 302}}
	got, _ := svc.Get(ctx, site.ID)
	if len(got.Redirects) != 2 || got.Redirects[0] != want[0] || got.Redirects[1] != want[1] {
		t.Fatalf("stored: %+v", got.Redirects)
	}
	ag.mu.Lock()
	spec := ag.specs[len(ag.specs)-1]
	ag.mu.Unlock()
	if len(spec.Redirects) != 2 || spec.Redirects[1] != want[1] {
		t.Fatalf("applied: %+v", spec.Redirects)
	}
	if _, _, err := svc.Update(ctx, site.ID, UpdateRequest{PHP: "8.3", WWW: "apex"}, 1); err != nil {
		t.Fatal(err)
	}
	r.Wait()
	ag.mu.Lock()
	spec = ag.specs[len(ag.specs)-1]
	ag.mu.Unlock()
	if len(spec.Redirects) != 2 {
		t.Fatalf("an update dropped the redirects: %+v", spec)
	}

	for _, bad := range [][]agentproto.Redirect{
		{{From: "/x", To: `/y"; return 200 "z`}},
		{{From: "/a", To: "/b"}, {From: "/a/", To: "/c"}},
		{{From: "/a", To: "/a"}},
	} {
		if _, _, err := svc.SetRedirects(ctx, site.ID, bad, 1); err == nil {
			t.Errorf("%+v accepted", bad)
		}
	}
	if got, _ := svc.Get(ctx, site.ID); len(got.Redirects) != 2 {
		t.Fatalf("a refused list was saved: %+v", got.Redirects)
	}

	ag.mu.Lock()
	ag.fail[agentproto.OpSiteApply] = errors.New("nginx: [emerg] something")
	ag.mu.Unlock()
	_, job, err = svc.SetRedirects(ctx, site.ID, []agentproto.Redirect{{From: "/z", To: "/y"}}, 1)
	if err != nil {
		t.Fatal(err)
	}
	r.Wait()
	j, _ := r.Get(ctx, job.ID)
	got, _ = svc.Get(ctx, site.ID)
	if j.State != jobs.StateFailed || len(got.Redirects) != 2 || got.Redirects[0].From != "/old" {
		t.Fatalf("after a failed apply: %+v %+v", j.State, got.Redirects)
	}

	ag.mu.Lock()
	delete(ag.fail, agentproto.OpSiteApply)
	ag.mu.Unlock()
	if _, _, err := svc.SetRedirects(ctx, site.ID, nil, 1); err != nil {
		t.Fatal(err)
	}
	r.Wait()
	got, _ = svc.Get(ctx, site.ID)
	if b, _ := json.Marshal(got); len(got.Redirects) != 0 || !strings.Contains(string(b), `"redirects":[]`) {
		t.Fatalf("cleared: %+v", got.Redirects)
	}
}

func TestSavedRedirectPathsStayAsSaved(t *testing.T) {
	svc, ag, r := newService(t)
	ctx := context.Background()
	site, _, err := svc.Create(ctx, CreateRequest{Domain: "a.com", Kind: "php", PHP: "8.3", WWW: "apex"}, 1)
	if err != nil {
		t.Fatal(err)
	}
	r.Wait()
	saved := []agentproto.Redirect{{From: "/promo%20old", To: "/promo", Code: 301}, {From: "/menu ", To: "/menu", Code: 302}}
	if err := svc.saveRedirects(ctx, site.ID, saved); err != nil {
		t.Fatal(err)
	}
	if _, _, err := svc.Update(ctx, site.ID, UpdateRequest{PHP: "8.3", WWW: "apex"}, 1); err != nil {
		t.Fatalf("a site with redirects from 1.0.0-beta.1 can no longer change: %v", err)
	}
	r.Wait()

	typed := append(slices.Clone(saved), agentproto.Redirect{From: "/sale%2520old", To: "/sale"})
	for range 2 {
		if _, _, err := svc.SetRedirects(ctx, site.ID, typed, 1); err != nil {
			t.Fatal(err)
		}
		r.Wait()
		got, _ := svc.Get(ctx, site.ID)
		typed = got.Redirects
	}
	want := append(slices.Clone(saved), agentproto.Redirect{From: "/sale%20old", To: "/sale", Code: 301})
	if !slices.Equal(typed, want) {
		t.Fatalf("saved twice: %+v, want %+v", typed, want)
	}
	ag.mu.Lock()
	spec := ag.specs[len(ag.specs)-1]
	ag.mu.Unlock()
	if !slices.Equal(spec.Redirects, want) {
		t.Fatalf("applied: %+v", spec.Redirects)
	}
}
