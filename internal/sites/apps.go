package sites

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/pragadeesh-seekahost/vps-panel/internal/agentproto"
	"github.com/pragadeesh-seekahost/vps-panel/internal/fault"
	"github.com/pragadeesh-seekahost/vps-panel/internal/jobs"
	"github.com/pragadeesh-seekahost/vps-panel/internal/stack"
)

// Node.js and Python apps. Their settings live in sites.app (JSON) and
// their environment variables in sites.app_env, sealed with the server's
// secret key (they often hold database passwords and API keys).

func appEnvAAD(id int64) []byte { return []byte("site-app-env:" + strconv.FormatInt(id, 10)) }

// openAppEnv decrypts an app's environment variables into the site.
func (svc *Service) openAppEnv(s *Site) error {
	s.appEnv = nil
	if s.App == nil || len(s.appEnvSealed) == 0 {
		return nil
	}
	if svc.box == nil {
		return errors.New("app settings are sealed but no secret key is configured")
	}
	plain, err := svc.box.Open(s.appEnvSealed, appEnvAAD(s.ID))
	if err != nil {
		return fmt.Errorf("opening the app settings of %s: %w", s.Domain, err)
	}
	return json.Unmarshal(plain, &s.appEnv)
}

func (svc *Service) sealAppEnv(id int64, env map[string]string) ([]byte, error) {
	if len(env) == 0 {
		return []byte{}, nil
	}
	if svc.box == nil {
		return nil, errors.New("no secret key is configured for app settings")
	}
	plain, err := json.Marshal(env)
	if err != nil {
		return nil, err
	}
	return svc.box.Seal(plain, appEnvAAD(id))
}

func appJSON(a agentproto.AppSpec) string {
	names := make([]string, 0, len(a.Env))
	for k := range a.Env {
		names = append(names, k)
	}
	sort.Strings(names)
	b, _ := json.Marshal(AppInfo{Version: a.Version, Command: a.Command, Port: a.Port, MemoryMB: a.MemoryMB, EnvNames: names})
	return string(b)
}

// AppSettings are an app's settings with its variables' values, for the
// people who may change the site.
type AppSettings struct {
	Kind     string            `json:"kind"`
	Version  string            `json:"version,omitempty"`
	Command  string            `json:"command"`
	Port     int               `json:"port"`
	MemoryMB int               `json:"memory_mb"`
	Env      map[string]string `json:"env"`
}

func (svc *Service) AppSettings(site Site) (AppSettings, error) {
	if site.App == nil {
		return AppSettings{}, fault.Invalid("this site does not run an app")
	}
	env := site.appEnv
	if env == nil {
		env = map[string]string{}
	}
	return AppSettings{Kind: site.Kind, Version: site.App.Version, Command: site.App.Command, Port: site.App.Port, MemoryMB: site.App.MemoryMB, Env: env}, nil
}

// AppRequest changes an app's settings.
type AppRequest struct {
	Version  string            `json:"version"`
	Command  string            `json:"command"`
	MemoryMB int               `json:"memory_mb"`
	Env      map[string]string `json:"env"`
}

// UpdateApp saves an app's settings and applies them (the app restarts).
func (svc *Service) UpdateApp(ctx context.Context, site Site, req AppRequest, actorID int64) (Site, jobs.Job, error) {
	if site.App == nil {
		return site, jobs.Job{}, fault.Invalid("this site does not run an app")
	}
	if site.Kind == "python" {
		req.Version = ""
	}
	if req.Env == nil {
		req.Env = map[string]string{}
	}
	trimmed := map[string]string{}
	for k, v := range req.Env {
		trimmed[strings.TrimSpace(k)] = v
	}
	next := site
	app := *site.App
	app.Version, app.Command, app.MemoryMB = req.Version, strings.TrimSpace(req.Command), req.MemoryMB
	next.App = &app
	next.appEnv = trimmed
	if err := stack.ValidateSite(next.spec()); err != nil {
		return site, jobs.Job{}, fault.Invalid(err.Error())
	}
	sealed, err := svc.sealAppEnv(site.ID, trimmed)
	if err != nil {
		return site, jobs.Job{}, err
	}
	svc.changeMu.Lock()
	defer svc.changeMu.Unlock()
	if svc.jobs.Busy(site.target()) {
		return site, jobs.Job{}, jobs.ErrBusy
	}
	if _, err := svc.db.ExecContext(ctx, `UPDATE sites SET app = ?, app_env = ? WHERE id = ?`, appJSON(*next.spec().App), sealed, site.ID); err != nil {
		return site, jobs.Job{}, err
	}
	next, err = svc.Get(ctx, site.ID)
	if err == nil {
		var job jobs.Job
		if job, err = svc.applyJob(ctx, next, "site.app", "Update the app of "+next.Display, actorID); err == nil {
			return next, job, nil
		}
	}
	// The change did not start: keep the settings the server runs with.
	if _, rerr := svc.db.ExecContext(context.WithoutCancel(ctx), `UPDATE sites SET app = ?, app_env = ? WHERE id = ?`, appJSON(*site.spec().App), site.appEnvSealed, site.ID); rerr != nil {
		svc.log.Error("restoring app settings", "site", site.Domain, "err", rerr)
	}
	return site, jobs.Job{}, err
}

func appOnly(site Site) error {
	if site.App == nil {
		return fault.Invalid("this site does not run an app")
	}
	return nil
}

// AppStatus is the app's service state.
func (svc *Service) AppStatus(ctx context.Context, site Site) (agentproto.AppStatus, error) {
	var st agentproto.AppStatus
	if err := appOnly(site); err != nil {
		return st, err
	}
	err := svc.agent.Call(ctx, agentproto.OpAppStatus, agentproto.AppParams{Slug: site.Slug}, &st)
	return st, err
}

// ControlApp starts, stops or restarts the app.
func (svc *Service) ControlApp(ctx context.Context, site Site, action string) error {
	if err := appOnly(site); err != nil {
		return err
	}
	if !slices.Contains([]string{"start", "stop", "restart"}, action) {
		return fault.Invalid("choose start, stop or restart")
	}
	return svc.agent.Call(ctx, agentproto.OpAppControl, agentproto.AppParams{Slug: site.Slug, Action: action}, nil)
}

// AppLog returns the app's latest output.
func (svc *Service) AppLog(ctx context.Context, site Site, lines int) ([]string, error) {
	if err := appOnly(site); err != nil {
		return nil, err
	}
	lines = min(max(lines, 20), 2000)
	var res agentproto.AppLogResult
	err := svc.agent.Call(ctx, agentproto.OpAppLog, agentproto.AppParams{Slug: site.Slug, Lines: lines}, &res)
	return res.Lines, err
}

// InstallAppDeps installs the app's dependencies (npm or pip) as a job and
// restarts the app afterwards.
func (svc *Service) InstallAppDeps(ctx context.Context, site Site, actorID int64) (jobs.Job, error) {
	if err := appOnly(site); err != nil {
		return jobs.Job{}, err
	}
	tool := "npm"
	if site.Kind == "python" {
		tool = "pip"
	}
	steps := []jobs.Step{
		{Name: "Install dependencies with " + tool, Run: func(ctx context.Context, p *jobs.Progress) error {
			var out agentproto.CommandOutput
			err := svc.agent.Call(ctx, agentproto.OpAppDeps, agentproto.AppParams{Slug: site.Slug, Kind: site.Kind, Version: site.App.Version}, &out)
			if out.Output != "" {
				p.Logf("%s", out.Output)
			}
			if err == nil && out.Failed {
				err = errors.New("installing the dependencies failed; the output above says why")
			}
			return err
		}},
		{Name: "Restart the app", Run: func(ctx context.Context, p *jobs.Progress) error {
			var st agentproto.AppStatus
			if err := svc.agent.Call(ctx, agentproto.OpAppStatus, agentproto.AppParams{Slug: site.Slug}, &st); err == nil && st.Exists && !st.Enabled {
				p.Logf("The app is stopped; start it when you are ready.")
				return nil
			}
			return svc.agent.Call(ctx, agentproto.OpAppControl, agentproto.AppParams{Slug: site.Slug, Action: "restart"}, nil)
		}},
	}
	return svc.jobs.SubmitTimeout(ctx, 0, "site.app_deps", site.target(), "Install dependencies for "+site.Display, actorID, steps, nil)
}
