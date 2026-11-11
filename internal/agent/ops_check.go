package agent

import (
	"bytes"
	"context"
	"io/fs"
	"os"

	"github.com/pragadeesh-seekahost/vps-panel/internal/agentproto"
	"github.com/pragadeesh-seekahost/vps-panel/internal/stack"
)

// desiredFile is a file the panel writes from its settings.
type desiredFile struct {
	Path string
	Data []byte
	Mode fs.FileMode
	// restarts marks app files whose change restarts the app.
	restarts bool
}

// siteFiles are every configuration file a site's settings produce, from
// the same renderers Apply uses, so a check compares against exactly what
// a repair would write.
func (w *WebStack) siteFiles(s agentproto.SiteSpec) ([]desiredFile, error) {
	var files []desiredFile
	for path, data := range baseNginxFiles(w.host()) {
		files = append(files, desiredFile{Path: path, Data: data, Mode: 0o644})
	}
	vhost, err := stack.RenderVhost(s, w.host())
	if err != nil {
		return nil, err
	}
	files = append(files, desiredFile{Path: stack.VhostFile(s.Slug), Data: vhost, Mode: 0o644})
	files = append(files, w.siteLogrotate(s.Slug))
	if s.Kind == "php" {
		pool, err := stack.RenderPool(s, w.host(), w.memBytes())
		if err != nil {
			return nil, err
		}
		files = append(files, desiredFile{Path: w.OS.PHP.PoolFile(s.PHP, stack.PoolName(s.Slug)), Data: pool, Mode: 0o644})
	}
	if stack.IsAppKind(s.Kind) && s.App != nil {
		app, err := w.appFiles(s)
		if err != nil {
			return nil, err
		}
		files = append(files, app...)
	}
	return files, nil
}

// Check compares a site's configuration on the server with what its
// settings produce, without changing anything. Every difference is one a
// repair (site.apply) puts right, except a missing certificate.
func (w *WebStack) Check(ctx context.Context, s agentproto.SiteSpec) (agentproto.SiteCheck, error) {
	res := agentproto.SiteCheck{Problems: []agentproto.ConfigProblem{}}
	if err := stack.ValidateSite(s); err != nil {
		return res, &agentproto.Error{Code: agentproto.CodeInvalidParams, Message: err.Error()}
	}
	add := func(path, problem string) {
		res.Problems = append(res.Problems, agentproto.ConfigProblem{Path: path, Problem: problem})
	}
	if _, _, err := w.lookupUser(stack.SystemUser(s.Slug)); err != nil {
		add(stack.SystemUser(s.Slug), agentproto.ProblemNoUser)
	}
	for _, dir := range []string{stack.HomeDir(s.Slug), stack.DocRoot(s.Slug)} {
		if st, err := os.Stat(w.path(dir)); err != nil || !st.IsDir() {
			add(dir, agentproto.ProblemMissing)
		}
	}
	if !w.nginxInstalled() {
		add(w.OS.Web.Binary, agentproto.ProblemMissing)
		return res, nil
	}
	if s.Kind == "php" && !w.phpInstalled(s.PHP) {
		add(w.OS.PHP.FPMBinary(s.PHP), agentproto.ProblemMissing)
	}
	files, err := w.siteFiles(s)
	if err != nil {
		return res, err
	}
	for _, f := range files {
		st, err := os.Stat(w.path(f.Path))
		if err != nil {
			add(f.Path, agentproto.ProblemMissing)
			continue
		}
		cur, err := os.ReadFile(w.path(f.Path))
		if err != nil || !bytes.Equal(cur, f.Data) {
			add(f.Path, agentproto.ProblemChanged)
			continue
		}
		if st.Mode().Perm() != f.Mode {
			add(f.Path, agentproto.ProblemPermissions)
		}
	}
	for _, v := range stack.PHPVersions {
		if s.Kind == "php" && v == s.PHP {
			continue
		}
		if p := w.OS.PHP.PoolFile(v, stack.PoolName(s.Slug)); fileExists(w.path(p)) {
			add(p, agentproto.ProblemLeftOver)
		}
	}
	if s.TLS {
		for _, f := range []string{stack.CertFile(s.Slug), stack.KeyFile(s.Slug)} {
			if !fileExists(w.path(f)) {
				add(f, agentproto.ProblemNoCert)
			}
		}
	}
	return res, nil
}

// siteLogrotate is the rule that keeps a site's own logs from filling the disk.
func (w *WebStack) siteLogrotate(slug string) desiredFile {
	return desiredFile{Path: w.OS.LogrotateDir + "/" + stack.SiteLogrotateName(slug), Data: stack.RenderSiteLogrotate(slug), Mode: 0o644}
}

func fileExists(p string) bool {
	_, err := os.Stat(p)
	return err == nil
}
