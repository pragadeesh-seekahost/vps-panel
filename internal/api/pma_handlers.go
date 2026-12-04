package api

import (
	"context"
	"errors"
	"html"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/pragadeesh-seekahost/vps-panel/internal/agentproto"
	"github.com/pragadeesh-seekahost/vps-panel/internal/auth"
	"github.com/pragadeesh-seekahost/vps-panel/internal/fastcgi"
	"github.com/pragadeesh-seekahost/vps-panel/internal/jobs"
	"github.com/pragadeesh-seekahost/vps-panel/internal/schedule"
	"github.com/pragadeesh-seekahost/vps-panel/internal/sites"
)

// phpMyAdmin is served under /pma/ to signed-in users. Its PHP pool listens
// on a socket only the panel's user can open, and the panel hands it a
// temporary MariaDB login (one per panel session, for one site) with every
// request. Browsers never see a database password, and signing out of the
// panel signs out of phpMyAdmin.
const (
	pmaPrefix       = "/pma/"
	pmaJobTarget    = "phpmyadmin"
	pmaLoginMinutes = 480
	pmaMaxBody      = 600 << 20
)

// pmaScripts are the only PHP entry points phpMyAdmin needs.
var pmaScripts = map[string]bool{"index.php": true, "url.php": true, "js/messages.php": true}

// pmaStatic lists the folders and file types served as plain files.
var (
	pmaStaticDirs = map[string]bool{"js": true, "themes": true, "doc": true}
	pmaStaticExts = map[string]bool{
		".js": true, ".css": true, ".map": true, ".png": true, ".gif": true, ".jpg": true, ".svg": true, ".ico": true,
		".woff": true, ".woff2": true, ".ttf": true, ".eot": true, ".html": true, ".txt": true,
	}
	pmaDBRe = regexp.MustCompile(`^[a-z0-9_]{1,64}$`)
)

type pmaLogin struct {
	siteID   int64
	slug     string
	user     string
	password string
	expires  time.Time
}

type pmaGateway struct {
	mu       sync.Mutex
	logins   map[string]pmaLogin // by panel session ID
	status   agentproto.PMAStatus
	statusAt time.Time
}

// pmaStatus returns phpMyAdmin's state, asking the agent at most every 30
// seconds unless fresh is set.
func (s *Server) pmaStatus(ctx context.Context, fresh bool) (agentproto.PMAStatus, error) {
	g := &s.pma
	g.mu.Lock()
	if !fresh && time.Since(g.statusAt) < 30*time.Second {
		st := g.status
		g.mu.Unlock()
		return st, nil
	}
	g.mu.Unlock()
	var st agentproto.PMAStatus
	if err := s.agent.Call(ctx, agentproto.OpPMAStatus, nil, &st); err != nil {
		return st, err
	}
	g.mu.Lock()
	g.status, g.statusAt = st, time.Now()
	g.mu.Unlock()
	return st, nil
}

func (s *Server) pmaLoginOf(sessionID string) (pmaLogin, bool) {
	s.pma.mu.Lock()
	defer s.pma.mu.Unlock()
	l, ok := s.pma.logins[sessionID]
	if ok && !time.Now().Before(l.expires) {
		delete(s.pma.logins, sessionID)
		return pmaLogin{}, false
	}
	return l, ok
}

// pmaForget ends a panel session's phpMyAdmin login.
func (s *Server) pmaForget(ctx context.Context, sessionID string) {
	s.pma.mu.Lock()
	l, ok := s.pma.logins[sessionID]
	delete(s.pma.logins, sessionID)
	s.pma.mu.Unlock()
	if ok {
		s.pmaDrop(ctx, l.user)
	}
}

func (s *Server) pmaDrop(ctx context.Context, user string) {
	if err := s.agent.Call(context.WithoutCancel(ctx), agentproto.OpPMALogout, agentproto.PMALogoutParams{User: user}, nil); err != nil {
		s.log.Warn("dropping phpMyAdmin login", "user", user, "err", err)
	}
}

// pmaLoginFor returns the session's login for site, creating a new one when
// there is none for that site or it is close to expiring.
func (s *Server) pmaLoginFor(ctx context.Context, sess auth.Session, site sites.Site) (pmaLogin, error) {
	if l, ok := s.pmaLoginOf(sess.PublicID); ok && l.siteID == site.ID && time.Until(l.expires) > 30*time.Minute {
		return l, nil
	}
	minutes := min(pmaLoginMinutes, int(time.Until(sess.ExpiresAt).Minutes())+1)
	var res agentproto.PMALoginResult
	if err := s.agent.Call(ctx, agentproto.OpPMALogin, agentproto.PMALoginParams{Slug: site.Slug, Minutes: max(5, minutes)}, &res); err != nil {
		return pmaLogin{}, err
	}
	l := pmaLogin{siteID: site.ID, slug: site.Slug, user: res.User, password: res.Password, expires: res.Expires}
	s.pma.mu.Lock()
	old, had := s.pma.logins[sess.PublicID]
	if s.pma.logins == nil {
		s.pma.logins = map[string]pmaLogin{}
	}
	s.pma.logins[sess.PublicID] = l
	s.pma.mu.Unlock()
	if had {
		s.pmaDrop(ctx, old.user)
	}
	return l, nil
}

// Tasks forget expired phpMyAdmin logins and have the agent drop expired
// MariaDB users (also those left behind by a panel restart).
func (s *Server) Tasks() []schedule.Task {
	return []schedule.Task{{Name: "sweeping phpMyAdmin logins", Every: 10 * time.Minute, Run: s.sweepPMA}}
}

func (s *Server) sweepPMA(ctx context.Context) error {
	s.pma.mu.Lock()
	for id, l := range s.pma.logins {
		if !time.Now().Before(l.expires) {
			delete(s.pma.logins, id)
		}
	}
	s.pma.mu.Unlock()
	if st, err := s.pmaStatus(ctx, false); err != nil || !st.Installed {
		return nil
	}
	return s.agent.Call(ctx, agentproto.OpPMASweep, nil, &agentproto.PMASweepResult{})
}

// ------------------------------------------------------------ API

type pmaStatusResponse struct {
	Installed bool   `json:"installed"`
	Ready     bool   `json:"ready"`
	Version   string `json:"version,omitempty"`
	Latest    string `json:"latest"`
	Problem   string `json:"problem,omitempty"`
	Busy      bool   `json:"busy"`
}

func (s *Server) phpMyAdminStatus(w http.ResponseWriter, r *http.Request) {
	st, err := s.pmaStatus(r.Context(), true)
	if err != nil {
		s.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, pmaStatusResponse{
		Installed: st.Installed, Ready: st.Installed && st.Problem == "", Version: st.Version, Latest: st.Latest,
		Problem: st.Problem, Busy: s.jobs.Busy(pmaJobTarget),
	})
}

func (s *Server) phpMyAdminInstall(w http.ResponseWriter, r *http.Request) {
	job, err := s.jobs.SubmitTimeout(r.Context(), 15*time.Minute, "phpmyadmin.install", pmaJobTarget, "Set up phpMyAdmin", sessionFrom(r).User.ID,
		[]jobs.Step{{Name: "Download and set up phpMyAdmin", Run: func(ctx context.Context, p *jobs.Progress) error {
			var out agentproto.CommandOutput
			err := s.agent.Call(ctx, agentproto.OpPMAInstall, nil, &out)
			if out.Output != "" {
				p.Logf("%s", out.Output)
			}
			return err
		}}},
		func(ctx context.Context, _ error) { _, _ = s.pmaStatus(ctx, true) })
	s.auditAction(r, "phpmyadmin.install", "phpmyadmin", nil, err)
	if err != nil {
		s.fail(w, err)
		return
	}
	writeJSON(w, http.StatusAccepted, jobResponse{Job: job})
}

// openPhpMyAdmin signs the session in to phpMyAdmin for the site and returns
// the address to open.
func (s *Server) openPhpMyAdmin(w http.ResponseWriter, r *http.Request) {
	var req struct {
		DB string `json:"db"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	site := siteFrom(r)
	if req.DB != "" && (!pmaDBRe.MatchString(req.DB) || !strings.HasPrefix(req.DB, site.Slug+"_")) {
		writeError(w, http.StatusUnprocessableEntity, "invalid", "That database does not belong to this site.")
		return
	}
	st, err := s.pmaStatus(r.Context(), true)
	if err != nil {
		s.fail(w, err)
		return
	}
	if !st.Installed || st.Problem != "" {
		msg := "phpMyAdmin is not set up on this server yet. An owner or admin can set it up from this page."
		if st.Problem != "" {
			msg = "phpMyAdmin needs a repair: " + st.Problem + "."
		}
		writeError(w, http.StatusConflict, "not_ready", msg)
		return
	}
	_, err = s.pmaLoginFor(r.Context(), sessionFrom(r), site)
	s.auditAction(r, "db.phpmyadmin", site.Domain, map[string]string{"db": req.DB}, err)
	if err != nil {
		s.fail(w, err)
		return
	}
	target := pmaPrefix + "index.php"
	if req.DB != "" {
		target += "?route=/database/structure&db=" + url.QueryEscape(req.DB)
	}
	writeJSON(w, http.StatusOK, map[string]string{"url": target})
}

// ------------------------------------------------------------ gateway

func (s *Server) pmaHandler(w http.ResponseWriter, r *http.Request) {
	// phpMyAdmin sends its own content security policy.
	w.Header().Del("Content-Security-Policy")
	w.Header().Set("Cache-Control", "no-store")
	clean := path.Clean(r.URL.Path)
	if clean == "/pma" {
		http.Redirect(w, r, pmaPrefix, http.StatusFound)
		return
	}
	if !strings.HasPrefix(clean, pmaPrefix) {
		http.NotFound(w, r)
		return
	}
	rel := strings.TrimPrefix(clean, pmaPrefix)
	if strings.HasSuffix(r.URL.Path, "/") && rel != "" {
		rel += "/"
	}
	sess, ok := s.pmaSession(r)
	if !ok {
		http.Redirect(w, r, "/", http.StatusFound)
		return
	}
	r = r.WithContext(context.WithValue(r.Context(), ctxSession, sess))
	switch rel {
	case "skpanel-ended":
		pmaPage(w, http.StatusOK, "phpMyAdmin session ended",
			"Your phpMyAdmin sign-in has ended. Open phpMyAdmin again from a website's Databases tab in the panel.")
		return
	case "skpanel-logout":
		s.pmaForget(r.Context(), sess.PublicID)
		pmaPage(w, http.StatusOK, "Signed out of phpMyAdmin",
			"You have signed out of phpMyAdmin and its temporary database login was removed. You can close this tab.")
		return
	}
	st, err := s.pmaStatus(r.Context(), false)
	if err != nil || !st.Installed || st.Problem != "" || st.Root == "" {
		pmaPage(w, http.StatusServiceUnavailable, "phpMyAdmin is not available",
			"phpMyAdmin is not set up on this server, or needs a repair. Set it up from a website's Databases tab in the panel.")
		return
	}
	s.pmaServe(w, r, st, sess, rel)
}

// pmaSession is the panel session behind r, if it may use phpMyAdmin:
// signed in, with no password change or two-factor setup pending.
func (s *Server) pmaSession(r *http.Request) (auth.Session, bool) {
	sess, _, err := s.authenticate(r)
	if err != nil {
		if !errors.Is(err, errNoSession) && !errors.Is(err, auth.ErrSessionInvalid) {
			s.log.Error("phpMyAdmin: session lookup", "err", err)
		}
		return sess, false
	}
	u := sess.User
	return sess, !u.MustChangePassword && (u.TOTPEnabled || u.Role != auth.RoleOwner && u.Role != auth.RoleAdmin)
}

func (s *Server) pmaServe(w http.ResponseWriter, r *http.Request, st agentproto.PMAStatus, sess auth.Session, rel string) {
	script, pathInfo := rel, ""
	if rel == "" {
		script = "index.php"
	} else if i := strings.Index(rel, ".php/"); i >= 0 {
		script, pathInfo = rel[:i+4], rel[i+4:]
	}
	if !strings.HasSuffix(script, ".php") {
		s.pmaFile(w, r, st.Root, rel)
		return
	}
	if !pmaScripts[script] {
		http.NotFound(w, r)
		return
	}
	s.pmaPHP(w, r, st, sess, script, pathInfo)
}

// pmaFile serves one of phpMyAdmin's scripts, styles or images.
func (s *Server) pmaFile(w http.ResponseWriter, r *http.Request, root, rel string) {
	first, _, _ := strings.Cut(rel, "/")
	if !(pmaStaticDirs[first] || rel == "favicon.ico") || !pmaStaticExts[strings.ToLower(path.Ext(rel))] || r.Method != http.MethodGet && r.Method != http.MethodHead {
		http.NotFound(w, r)
		return
	}
	dir, err := os.OpenRoot(root)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer dir.Close()
	f, err := dir.Open(rel)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer f.Close()
	fi, err := f.Stat()
	if err != nil || !fi.Mode().IsRegular() {
		http.NotFound(w, r)
		return
	}
	// phpMyAdmin adds its version to these addresses, so they can be kept.
	w.Header().Set("Cache-Control", "private, max-age=86400")
	http.ServeContent(w, r, fi.Name(), fi.ModTime(), f)
}

// pmaPHP runs a phpMyAdmin script with the session's login, if it has one
// and may still change that site.
func (s *Server) pmaPHP(w http.ResponseWriter, r *http.Request, st agentproto.PMAStatus, sess auth.Session, script, pathInfo string) {
	if r.ContentLength < 0 {
		writeError(w, http.StatusLengthRequired, "length_required", "Send a Content-Length.")
		return
	}
	streaming(w)
	env := s.pmaEnv(r, st, script, pathInfo)
	if login, ok := s.pmaCurrentLogin(r, sess); ok {
		env["HTTP_X_SKPANEL_PMA_USER"] = login.user
		env["HTTP_X_SKPANEL_PMA_PASSWORD"] = login.password
	}
	body := io.ReadCloser(http.NoBody)
	if r.ContentLength > 0 {
		body = http.MaxBytesReader(w, r.Body, pmaMaxBody)
	}
	client := fastcgi.Client{
		Dial: func(ctx context.Context) (net.Conn, error) {
			var d net.Dialer
			return d.DialContext(ctx, "unix", st.Socket)
		},
		Stderr: func(msg string) { s.log.Warn("phpMyAdmin", "stderr", msg) },
	}
	pw := &pmaWriter{ResponseWriter: w}
	err := client.Serve(r.Context(), pw, env, body)
	if err == nil || r.Context().Err() != nil {
		return
	}
	s.log.Warn("phpMyAdmin request failed", "script", script, "err", err)
	if !pw.started {
		pmaPage(w, http.StatusBadGateway, "phpMyAdmin is not responding",
			"phpMyAdmin did not answer. Try again in a moment; if it keeps failing, set it up again from a website's Databases tab to repair it.")
	}
}

// pmaCurrentLogin is the session's database login, while its site is
// still there and the person may still change it.
func (s *Server) pmaCurrentLogin(r *http.Request, sess auth.Session) (pmaLogin, bool) {
	login, ok := s.pmaLoginOf(sess.PublicID)
	if !ok {
		return login, false
	}
	site, err := s.sites.Get(r.Context(), login.siteID)
	if err != nil || site.Slug != login.slug || !s.canChangeSite(r, site) {
		s.pmaForget(r.Context(), sess.PublicID)
		return login, false
	}
	return login, true
}

func (s *Server) pmaEnv(r *http.Request, st agentproto.PMAStatus, script, pathInfo string) map[string]string {
	host, port, err := net.SplitHostPort(r.Host)
	if err != nil {
		host, port = r.Host, strconv.Itoa(s.panelPort)
	}
	remoteHost, remotePort, _ := net.SplitHostPort(r.RemoteAddr)
	scriptName := pmaPrefix + script
	env := map[string]string{
		"GATEWAY_INTERFACE": "CGI/1.1",
		"SERVER_SOFTWARE":   "skpanel",
		"SERVER_PROTOCOL":   r.Proto,
		"SERVER_NAME":       host,
		"SERVER_PORT":       port,
		"HTTPS":             "on",
		"REQUEST_SCHEME":    "https",
		"REQUEST_METHOD":    r.Method,
		"REQUEST_URI":       r.URL.RequestURI(),
		"QUERY_STRING":      r.URL.RawQuery,
		"DOCUMENT_ROOT":     path.Dir(st.Root),
		"SCRIPT_NAME":       scriptName,
		"SCRIPT_FILENAME":   st.Root + "/" + script,
		"DOCUMENT_URI":      scriptName + pathInfo,
		"REMOTE_ADDR":       remoteHost,
		"REMOTE_PORT":       remotePort,
		"REDIRECT_STATUS":   "200",
	}
	if pathInfo != "" {
		env["PATH_INFO"] = pathInfo
	}
	if r.ContentLength > 0 {
		env["CONTENT_LENGTH"] = strconv.FormatInt(r.ContentLength, 10)
		env["CONTENT_TYPE"] = r.Header.Get("Content-Type")
	}
	addPMAHeaders(env, r)
	return env
}

func addPMAHeaders(env map[string]string, r *http.Request) {
	for k, vs := range r.Header {
		name := "HTTP_" + strings.ToUpper(strings.ReplaceAll(k, "-", "_"))
		switch {
		case strings.Contains(k, "_"), // would collide with dashed names
			strings.HasPrefix(name, "HTTP_X_SKPANEL"), // only the panel sets these
			name == "HTTP_PROXY", name == "HTTP_AUTHORIZATION", name == "HTTP_CONTENT_TYPE", name == "HTTP_CONTENT_LENGTH":
		case name == "HTTP_COOKIE":
			// phpMyAdmin has no business with the panel's session.
			var keep []string
			for _, c := range r.Cookies() {
				if c.Name != sessionCookie {
					keep = append(keep, c.Name+"="+c.Value)
				}
			}
			if len(keep) > 0 {
				env[name] = strings.Join(keep, "; ")
			}
		default:
			env[name] = strings.Join(vs, ", ")
		}
	}
}

// pmaWriter remembers whether the response has started.
type pmaWriter struct {
	http.ResponseWriter
	started bool
}

func (p *pmaWriter) WriteHeader(code int) {
	p.started = true
	p.ResponseWriter.WriteHeader(code)
}

func (p *pmaWriter) Write(b []byte) (int, error) {
	p.started = true
	return p.ResponseWriter.Write(b)
}

func (p *pmaWriter) Flush() {
	if f, ok := p.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

// pmaPage writes a small page of the panel's own.
func pmaPage(w http.ResponseWriter, status int, title, text string) {
	h := w.Header()
	h.Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; base-uri 'none'; form-action 'none'; frame-ancestors 'none'")
	h.Set("Content-Type", "text/html; charset=utf-8")
	h.Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_, _ = w.Write([]byte(`<!doctype html><html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1">
<title>` + html.EscapeString(title) + `</title>
<style>body{font-family:system-ui,-apple-system,"Segoe UI",sans-serif;background:#0f1115;color:#e6e8eb;display:grid;place-items:center;min-height:100vh;margin:0;padding:16px;box-sizing:border-box}
main{background:#171a21;border:1px solid #262b36;border-radius:20px;padding:32px;max-width:460px}h1{font-size:20px;margin:0 0 12px}p{color:#9aa3b2;line-height:1.5;margin:0 0 20px}
a{display:inline-block;background:#2196F3;color:#fff;text-decoration:none;padding:10px 18px;border-radius:12px;font-weight:600}</style></head>
<body><main><h1>` + html.EscapeString(title) + `</h1><p>` + html.EscapeString(text) + `</p><a href="/sites">Back to the panel</a></main></body></html>
`))
}
