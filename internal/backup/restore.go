package backup

import (
	"context"
	"fmt"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/pragadeesh-seekahost/vps-panel/internal/agentproto"
	"github.com/pragadeesh-seekahost/vps-panel/internal/fault"
	"github.com/pragadeesh-seekahost/vps-panel/internal/format"
	"github.com/pragadeesh-seekahost/vps-panel/internal/jobs"
	"github.com/pragadeesh-seekahost/vps-panel/internal/sites"
)

var snapshotRe = regexp.MustCompile(`^[0-9a-f]{8,64}$`)

type Snapshot struct {
	agentproto.BackupSnapshot
	Site    string `json:"site,omitempty"` // site domain, when the snapshot is of a site
	SiteID  int64  `json:"site_id,omitempty"`
	System  bool   `json:"system"`
	Safety  bool   `json:"safety"` // taken automatically before a restore
	Deleted bool   `json:"site_deleted,omitempty"`
}

// Snapshots lists a destination's snapshots, optionally of one site.
func (svc *Service) Snapshots(ctx context.Context, destID int64, site *sites.Site) ([]Snapshot, error) {
	repo, _, err := svc.repo(ctx, destID)
	if err != nil {
		return nil, err
	}
	params := agentproto.BackupSnapshotsParams{Repo: repo}
	if site != nil {
		params.Tag = "site:" + site.Slug
	}
	var res agentproto.BackupSnapshotsResult
	if err := svc.agent.Call(ctx, agentproto.OpBackupSnapshots, params, &res); err != nil {
		return nil, err
	}
	all, err := svc.sites.List(ctx)
	if err != nil {
		return nil, err
	}
	bySlug := map[string]sites.Site{}
	for _, s := range all {
		bySlug[s.Slug] = s
	}
	out := []Snapshot{}
	for _, s := range res.Snapshots {
		snap := Snapshot{BackupSnapshot: s, System: slices.Contains(s.Tags, "system"), Safety: slices.Contains(s.Tags, "pre-restore")}
		for _, t := range s.Tags {
			if slug, ok := strings.CutPrefix(t, "site:"); ok {
				if st, ok := bySlug[slug]; ok {
					snap.Site, snap.SiteID = st.Display, st.ID
				} else {
					snap.Site, snap.Deleted = slug, true
				}
			}
		}
		if !snap.System && snap.Site == "" {
			continue // not made by the panel
		}
		out = append(out, snap)
	}
	return out, nil
}

// Browse lists a folder of a site's public folder inside a snapshot.
func (svc *Service) Browse(ctx context.Context, destID int64, site sites.Site, snapshot, path string) (agentproto.BackupLsResult, error) {
	var res agentproto.BackupLsResult
	repo, _, err := svc.repo(ctx, destID)
	if err != nil {
		return res, err
	}
	err = svc.agent.Call(ctx, agentproto.OpBackupLs, agentproto.BackupLsParams{Repo: repo, Snapshot: snapshot, Slug: site.Slug, Path: path}, &res)
	return res, err
}

// RestoreRequest says what to put back.
type RestoreRequest struct {
	DestinationID int64    `json:"destination_id"`
	Snapshot      string   `json:"snapshot"`
	Files         bool     `json:"files"`
	Paths         []string `json:"paths"`
	DBs           []string `json:"dbs"`
}

// SafetyStep is a job step that backs a site up before something replaces
// it (a staging copy pushed to live); the job stops if the backup fails.
func (svc *Service) SafetyStep(ctx context.Context, site sites.Site, destinationID int64, doing, undo string) (jobs.Step, error) {
	repo, destName, err := svc.repo(ctx, destinationID)
	if err != nil {
		return jobs.Step{}, fault.Invalid("choose where the safety backup goes")
	}
	return svc.safetyStep(repo, destinationID, destName, site, doing, undo), nil
}

// safetyStep backs the site up, tagged pre-restore, as part of a job that
// is about to replace its files or databases. doing names what replaces
// them ("restoring"), undo what the snapshot undoes ("restore").
func (svc *Service) safetyStep(repo agentproto.BackupRepo, destID int64, destName string, site sites.Site, doing, undo string) jobs.Step {
	t := target{site: &site}
	return jobs.Step{Name: "Safety backup of the site as it is now", Run: func(ctx context.Context, p *jobs.Progress) error {
		r, err := svc.db.ExecContext(ctx, `INSERT INTO backup_runs (destination_id, destination_name, title, origin, state, started_at) VALUES (?, ?, ?, 'pre_restore', 'running', ?)`,
			destID, destName, "Safety backup before "+doing+" "+site.Display, svc.now().Unix())
		if err != nil {
			return err
		}
		runID, _ := r.LastInsertId()
		res, err := svc.backupTarget(ctx, repo, t, []string{"pre-restore"})
		state, msg, n := "done", "", 1
		if err != nil {
			state, msg, n = "failed", err.Error(), 0
		}
		svc.db.ExecLogged(context.WithoutCancel(ctx), svc.log, `UPDATE backup_runs SET state = ?, snapshots = ?, failures = ?, bytes = ?, added = ?, error = ?, finished_at = ? WHERE id = ?`,
			state, n, 1-n, res.Bytes, res.Added, format.Truncate(msg, 2000), svc.now().Unix(), runID)
		if err != nil {
			return fmt.Errorf("the safety backup failed, so nothing was changed: %w", err)
		}
		p.Logf("Safety snapshot %s (restore it to undo this %s)", short(res.SnapshotID), undo)
		return nil
	}}
}

// StartRestore restores a site from one of its snapshots. A safety backup
// of the site as it is now goes to the same destination first, so a
// restore can always be undone; if that fails, nothing is restored.
func (svc *Service) StartRestore(ctx context.Context, actorID int64, site sites.Site, req RestoreRequest) (jobs.Job, error) {
	repo, destName, err := svc.repo(ctx, req.DestinationID)
	if err != nil {
		return jobs.Job{}, fault.Invalid("choose a destination")
	}
	if err := req.validate(site); err != nil {
		return jobs.Job{}, err
	}
	steps := []jobs.Step{
		svc.safetyStep(repo, req.DestinationID, destName, site, "restoring", "restore"),
		{Name: "Restore " + req.what() + " from " + short(req.Snapshot), Run: func(ctx context.Context, p *jobs.Progress) error {
			return svc.restore(ctx, p, repo, site, req)
		}},
	}
	// The site's job slot keeps the site's other changes (and other
	// restores) out meanwhile.
	return svc.jobs.SubmitTimeout(ctx, 12*time.Hour, "backup.restore", "site:"+site.Slug, "Restore "+site.Display, actorID, steps, nil)
}

func (req RestoreRequest) validate(site sites.Site) error {
	switch {
	case !req.Files && len(req.DBs) == 0:
		return fault.Invalid("choose the files, databases or both")
	case !snapshotRe.MatchString(req.Snapshot):
		return fault.Invalid("choose a snapshot")
	case !req.Files && len(req.Paths) > 0:
		return fault.Invalid("choosing files needs a files restore")
	case len(req.Paths) > 200 || len(req.DBs) > 100:
		return fault.Invalid("too many items; restore the whole folder instead")
	}
	for _, p := range req.Paths {
		c := path.Clean("/" + p)
		if p == "" || c == "/" || c[1:] != strings.Trim(p, "/") || strings.ContainsAny(p, "\x00\n\r") {
			return fault.Invalid("invalid path: " + p)
		}
	}
	for _, db := range req.DBs {
		if !strings.HasPrefix(strings.TrimPrefix(db, "pg:"), site.Slug+"_") {
			return fault.Invalid("database " + db + " does not belong to this website")
		}
	}
	return nil
}

func (req RestoreRequest) what() string {
	switch {
	case !req.Files:
		return "databases"
	case len(req.DBs) == 0 && len(req.Paths) > 0:
		return strconv.Itoa(len(req.Paths)) + " item(s)"
	case len(req.DBs) == 0:
		return "files"
	}
	return "files and databases"
}

func (svc *Service) restore(ctx context.Context, p *jobs.Progress, repo agentproto.BackupRepo, site sites.Site, req RestoreRequest) error {
	var res agentproto.BackupRestoreResult
	err := svc.agent.Call(ctx, agentproto.OpBackupRestore, agentproto.BackupRestoreParams{
		Repo: repo, Snapshot: req.Snapshot, Slug: site.Slug, Files: req.Files, Paths: req.Paths, DBs: req.DBs,
	}, &res)
	if err != nil {
		return err
	}
	if res.Warning != "" {
		p.Logf("Warning: %s", res.Warning)
	}
	switch {
	case req.Files && len(req.Paths) == 0:
		p.Logf("Website files restored")
	case req.Files:
		p.Logf("%d item(s) restored", res.Files)
	}
	if len(res.DBs) > 0 {
		p.Logf("Databases restored: %s", strings.Join(res.DBs, ", "))
	}
	return nil
}
