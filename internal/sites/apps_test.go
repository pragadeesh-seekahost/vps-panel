package sites

import (
	"bytes"
	"context"
	"testing"

	"github.com/pragadeesh-seekahost/vps-panel/internal/secretbox"
	"github.com/pragadeesh-seekahost/vps-panel/internal/stack"
)

func TestApps(t *testing.T) {
	svc, ag, r := newService(t)
	box, _ := secretbox.New(bytes.Repeat([]byte{7}, 32))
	svc.box = box
	ctx := context.Background()

	site, job, err := svc.Create(ctx, CreateRequest{Domain: "api.example.com", Kind: "node", Node: "24", WWW: "off"}, 1)
	if err != nil {
		t.Fatal(err)
	}
	r.Wait()
	if got, _ := r.Get(ctx, job.ID); got.State != "succeeded" {
		t.Fatalf("create job %+v", got)
	}
	site, _ = svc.Get(ctx, site.ID)
	if site.App == nil || site.App.Version != "24" || site.App.Command != "npm start" || site.App.Port != stack.AppPort(site.ID) || site.App.MemoryMB != stack.DefaultAppMemoryMB {
		t.Fatalf("app %+v", site.App)
	}
	spec := ag.specs[len(ag.specs)-1]
	if spec.App == nil || spec.App.Port != stack.AppPort(site.ID) {
		t.Fatalf("applied spec %+v", spec.App)
	}

	if _, _, err := svc.UpdateApp(ctx, site, AppRequest{Version: "24", Command: "node a.js\nrm -rf /", MemoryMB: 512}, 1); err == nil {
		t.Fatal("two-line command accepted")
	}
	if _, _, err := svc.UpdateApp(ctx, site, AppRequest{Version: "24", Command: "node a.js", MemoryMB: 512, Env: map[string]string{"PORT": "1"}}, 1); err == nil {
		t.Fatal("PORT override accepted")
	}
	next, job, err := svc.UpdateApp(ctx, site, AppRequest{Version: "22", Command: " node dist/main.js ", MemoryMB: 1024, Env: map[string]string{"DB_PASSWORD": "hunter2", "API_URL": "https://x"}}, 1)
	if err != nil {
		t.Fatal(err)
	}
	r.Wait()
	if next.App.Command != "node dist/main.js" || next.App.Version != "22" || len(next.App.EnvNames) != 2 {
		t.Fatalf("updated %+v", next.App)
	}
	if spec := ag.specs[len(ag.specs)-1]; spec.App.Env["DB_PASSWORD"] != "hunter2" || spec.App.MemoryMB != 1024 {
		t.Fatalf("agent did not get the variables: %+v", spec.App)
	}
	// The variables are sealed in the database.
	var raw []byte
	var appJSON string
	if err := svc.db.QueryRowContext(ctx, `SELECT app, app_env FROM sites WHERE id = ?`, site.ID).Scan(&appJSON, &raw); err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(raw, []byte("hunter2")) || bytes.Contains([]byte(appJSON), []byte("hunter2")) {
		t.Fatal("a variable's value is stored in clear text")
	}
	settings, _ := svc.AppSettings(next)
	if settings.Env["API_URL"] != "https://x" {
		t.Fatalf("settings %+v", settings)
	}
	// Other changes to the site keep the app's variables.
	if _, _, err := svc.Update(ctx, site.ID, UpdateRequest{WWW: "off", Aliases: []string{"www2.example.com"}}, 1); err != nil {
		t.Fatal(err)
	}
	r.Wait()
	if spec := ag.specs[len(ag.specs)-1]; spec.App == nil || spec.App.Env["DB_PASSWORD"] != "hunter2" {
		t.Fatalf("site update lost the app's variables: %+v", spec.App)
	}

	// Python apps use the server's Python and python app.py.
	py, _, err := svc.Create(ctx, CreateRequest{Domain: "py.example.com", Kind: "python", WWW: "off"}, 1)
	if err != nil {
		t.Fatal(err)
	}
	r.Wait()
	if py.App == nil {
		py, _ = svc.Get(ctx, py.ID)
	}
	if py.App.Version != "" || py.App.Command != "python app.py" {
		t.Fatalf("python app %+v", py.App)
	}
	// A PHP site has no app.
	php, _, err := svc.Create(ctx, CreateRequest{Domain: "wp.example.com", Kind: "php", PHP: "8.3", WWW: "off"}, 1)
	if err != nil {
		t.Fatal(err)
	}
	r.Wait()
	if php.App != nil {
		t.Fatal("a PHP site has an app")
	}
	if err := svc.ControlApp(ctx, php, "start"); err == nil {
		t.Fatal("started an app on a PHP site")
	}
}
