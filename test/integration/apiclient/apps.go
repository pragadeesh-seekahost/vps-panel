package main

import (
	"context"
	"crypto/tls"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"strings"
	"time"

	"github.com/coder/websocket"
)

// The app sites live in /etc/hosts (run.sh) so they are reached by name,
// over HTTPS once they have a certificate. Certificates are checked with
// curl and the test CA in run.sh; here only the content matters.
const (
	nodeHost = "node.ci-test.example"
	pyHost   = "py.ci-test.example"
)

var appHTTP = &http.Client{Timeout: 10 * time.Second, Transport: &http.Transport{Proxy: nil, TLSClientConfig: &tls.Config{InsecureSkipVerify: true}}}

// appGet fetches http://host/path (following a redirect to HTTPS) until the
// body contains want: an app takes a moment to start after a restart.
func appGet(host, want string) (int, string) {
	return appGetPath(host, "/", want)
}

func appGetPath(host, path, want string) (int, string) {
	var code int
	var body string
	for range 40 {
		resp, err := appHTTP.Get("http://" + host + path)
		if err == nil {
			b, _ := io.ReadAll(resp.Body)
			resp.Body.Close()
			code, body = resp.StatusCode, string(b)
			if code == 200 && strings.Contains(body, want) {
				return code, body
			}
		}
		time.Sleep(500 * time.Millisecond)
	}
	return code, body
}

// wsHello opens a WebSocket through Nginx and returns the app's first message.
func wsHello(url string) string {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	ws, resp, err := websocket.Dial(ctx, url, &websocket.DialOptions{HTTPClient: appHTTP})
	if err != nil {
		code := 0
		if resp != nil {
			code = resp.StatusCode
		}
		expect(false, "websocket %s: %d %v", url, code, err)
	}
	defer ws.CloseNow()
	_, b, err := ws.Read(ctx)
	expect(err == nil, "websocket %s: no message: %v", url, err)
	return string(b)
}

func createApp(c *client, domain, kind string) site {
	var r struct {
		Job job `json:"job"`
	}
	req := map[string]any{"domain": domain, "kind": kind, "php": "", "www": "off", "aliases": []string{}}
	if kind == "node" {
		req["node"] = "22"
	}
	code, err := c.do("POST", "/api/v1/sites", req, &r)
	expect(err == nil && code == 202, "create %s: %d %v", domain, code, err)
	waitJob(c, r.Job.ID, 15*time.Minute)
	s := findSite(c, domain)
	expect(s.ID != 0 && s.State == "active", "%s state %q", domain, s.State)
	return s
}

type appStatus struct {
	Exists   bool   `json:"exists"`
	Active   string `json:"active"`
	Enabled  bool   `json:"enabled"`
	Sub      string `json:"sub"`
	Restarts int    `json:"restarts"`
}

func getAppStatus(c *client, id int64) appStatus {
	var r struct {
		Status appStatus `json:"status"`
	}
	var code int
	var err error
	// Retried: the agent may be restarting.
	for range 20 {
		if code, err = c.do("GET", fmt.Sprintf("/api/v1/sites/%d/app", id), nil, &r); err == nil && code == 200 {
			return r.Status
		}
		time.Sleep(time.Second)
	}
	expect(false, "app status: %d %v", code, err)
	return r.Status
}

func appControl(c *client, id int64, action string) appStatus {
	var r struct {
		Status appStatus `json:"status"`
	}
	code, err := c.do("POST", fmt.Sprintf("/api/v1/sites/%d/app/%s", id, action), nil, &r)
	expect(err == nil && code == 200, "%s: %d %v", action, code, err)
	return r.Status
}

func appLog(c *client, id int64) string {
	var logs struct {
		Lines []string `json:"lines"`
	}
	code, err := c.do("GET", fmt.Sprintf("/api/v1/sites/%d/app/log?lines=400", id), nil, &logs)
	expect(err == nil && code == 200, "log: %d %v", code, err)
	return strings.Join(logs.Lines, "\n")
}

func updateApp(c *client, id int64, settings map[string]any) {
	runJob(c, "PUT", fmt.Sprintf("/api/v1/sites/%d/app", id), settings)
}

func mainPID(unit string) string {
	pid, _ := exec.Command("systemctl", "show", "-p", "MainPID", "--value", unit).Output()
	return strings.TrimSpace(string(pid))
}

func mainPIDUser(unit string) string {
	user, _ := exec.Command("ps", "-o", "user=", "-p", mainPID(unit)).Output()
	return strings.TrimSpace(string(user))
}

func systemctlOut(args ...string) string {
	out, _ := exec.Command("systemctl", args...).CombinedOutput()
	return strings.TrimSpace(string(out))
}

func mode(p string) string {
	out, _ := exec.Command("stat", "-c", "%U:%G %a", p).Output()
	return strings.TrimSpace(string(out))
}

// The Node.js test app: an npm package, a WebSocket endpoint (written out
// by hand, so no other package is needed) and a page that eats memory.
const nodeMain = `const http = require("http"), crypto = require("crypto"), ms = require("ms");
const server = http.createServer((q, r) => {
  if (q.url === "/eat") { const a = []; setInterval(() => a.push(Buffer.alloc(16 << 20, 1)), 10); return; }
  r.end("ci-node " + process.env.GREETING + " " + ms("2h") + " " + process.version + " proto=" + (q.headers["x-forwarded-proto"] || ""));
});
server.on("upgrade", (q, sock) => {
  const accept = crypto.createHash("sha1").update(q.headers["sec-websocket-key"] + "258EAFA5-E914-47DA-95CA-C5AB0DC85B11").digest("base64");
  sock.write("HTTP/1.1 101 Switching Protocols\r\nUpgrade: websocket\r\nConnection: Upgrade\r\nSec-WebSocket-Accept: " + accept + "\r\n\r\n");
  const msg = Buffer.from("ws-hello " + (q.headers["x-forwarded-proto"] || ""));
  sock.write(Buffer.concat([Buffer.from([0x81, msg.length]), msg]));
});
server.listen(process.env.PORT, "127.0.0.1", () => console.log("ci app listening"));
`

func nodeSettings(version string, memory int) map[string]any {
	return map[string]any{"version": version, "command": "node main.js", "memory_mb": memory, "env": map[string]string{"GREETING": "hello-ci"}}
}

func pySettings(command string) map[string]any {
	return map[string]any{"version": "", "command": command, "memory_mb": 256, "env": map[string]string{"GREETING": "hi-flask"}}
}

const gunicorn = "gunicorn -w 2 -b 127.0.0.1:$PORT web:app"

// apps runs a Node.js app and a Python app through the panel: packages,
// settings, WebSockets, HTTPS, version change, memory limit, crashes,
// stop/start and what a reboot does. The two sites stay for the backup and
// update stages (apps-backup, apps-final).
func apps(c *client) error {
	node := nodeApp(c)
	nodeFailedInstall(c, node)
	got := wsHello("ws://" + nodeHost + "/socket")
	expect(got == "ws-hello http", "websocket over HTTP: %q", got)
	appStopStart(c, node)
	nodeVersionSwitch(c, node)
	appMemoryLimit(c, node)
	siteSSL(c, nodeHost)
	code, body := appGet(nodeHost, "proto=https")
	expect(code == 200, "node app over HTTPS: %d %q", code, body)
	got = wsHello("wss://" + nodeHost + "/socket")
	expect(got == "ws-hello https", "websocket over HTTPS: %q", got)

	py := pythonApp(c)
	appCrashRestarts(c, py)
	appsAtBoot(c, node, py)

	// Restarting the panel's agent leaves the apps alone.
	unit := appUnit(node)
	pid := mainPID(unit)
	out, err := exec.Command("systemctl", "restart", "skpanel-agent").CombinedOutput()
	expect(err == nil, "restart agent: %v %s", err, out)
	expect(getAppStatus(c, node.ID).Active == "active" && mainPID(unit) == pid, "the app restarted with the agent")

	appIsolation(c, node, py)
	fmt.Println("ok: Node.js (npm, WebSockets, HTTPS, 22 -> 24, memory limit) and Python (Flask/gunicorn, crash restarts) apps run as their site users; stop, start and boot behave; terminals use the app's runtime")
	return nil
}

func appUnit(s site) string { return "skp-app-" + s.Slug + ".service" }

// nodeApp creates the Node.js site, checks its starter app, then installs
// the test app with an npm package.
func nodeApp(c *client) site {
	node := createApp(c, nodeHost, "node")
	code, body := appGet(nodeHost, "Your Node.js app is running")
	expect(code == 200, "node starter app: %d %q", code, body)
	dir := "/home/s_" + node.Slug + "/app"
	writeAs(node.Slug, dir+"/package.json", `{"name":"ci","private":true,"dependencies":{"ms":"2.1.3"}}`)
	writeAs(node.Slug, dir+"/main.js", nodeMain)
	updateApp(c, node.ID, nodeSettings("22", 256))
	j := runJob(c, "POST", fmt.Sprintf("/api/v1/sites/%d/app/deps", node.ID), nil)
	expect(strings.Contains(j.Log, "npm install"), "npm output missing from the job:\n%s", j.Log)
	expect(fileExists(dir+"/node_modules/ms/package.json"), "npm did not install ms")
	code, body = appGet(nodeHost, "ci-node hello-ci 7200000 v22.")
	expect(code == 200, "node app: %d %q", code, body)
	unit := appUnit(node)
	expect(mainPIDUser(unit) == "s_"+node.Slug, "the app runs as %q, not the site's user", mainPIDUser(unit))
	expect(strings.Contains(readFile("/etc/skpanel-apps/"+node.Slug+".env"), "hello-ci"), "env file lacks the variable")
	expect(mode("/etc/skpanel-apps/"+node.Slug+".env") == "root:root 600", "env file: %s", mode("/etc/skpanel-apps/"+node.Slug+".env"))
	expect(mode("/etc/skpanel-apps/"+node.Slug+".start") == "root:s_"+node.Slug+" 640", "start file: %s", mode("/etc/skpanel-apps/"+node.Slug+".start"))
	return node
}

// nodeFailedInstall: a failed install is reported with npm's own message.
func nodeFailedInstall(c *client, node site) {
	dir := "/home/s_" + node.Slug + "/app"
	writeAs(node.Slug, dir+"/package.json", `{"name":"ci","private":true,"dependencies":{"ms":"999.0.0"}}`)
	var r struct {
		Job job `json:"job"`
	}
	code, err := c.do("POST", fmt.Sprintf("/api/v1/sites/%d/app/deps", node.ID), nil, &r)
	expect(err == nil && code == 202, "deps: %d %v", code, err)
	for range 300 {
		c.do("GET", "/api/v1/jobs/"+r.Job.ID, nil, &r)
		if r.Job.State != "running" {
			break
		}
		time.Sleep(time.Second)
	}
	expect(r.Job.State == "failed" && strings.Contains(r.Job.Log, "ETARGET"), "a failed npm install: %s\n%s", r.Job.State, r.Job.Log)
	writeAs(node.Slug, dir+"/package.json", `{"name":"ci","private":true,"dependencies":{"ms":"2.1.3"}}`)
}

// appStopStart: stop keeps it stopped (also after a reboot); start brings it back.
func appStopStart(c *client, node site) {
	unit := appUnit(node)
	st := appControl(c, node.ID, "stop")
	expect(st.Active != "active" && !st.Enabled, "stop: %+v", st)
	expect(systemctlOut("is-enabled", unit) == "disabled", "a stopped app would start again after a reboot")
	code, _ := appGet(nodeHost, "never")
	expect(code == 502, "a stopped app still answered: %d", code)
	appControl(c, node.ID, "start")
	code, _ = appGet(nodeHost, "ci-node hello-ci")
	expect(code == 200, "after start: %d", code)
	expect(systemctlOut("is-enabled", unit) == "enabled", "a started app would not start after a reboot")
	expect(fileExists("/etc/systemd/system/multi-user.target.wants/"+unit), "app not wanted at boot")
	expect(strings.Contains(appLog(c, node.ID), "ci app listening"), "the log lacks the app's output")
}

// nodeVersionSwitch moves Node.js 22 -> 24; the website's terminal follows.
func nodeVersionSwitch(c *client, node site) {
	updateApp(c, node.ID, nodeSettings("24", 256))
	code, body := appGet(nodeHost, "ci-node hello-ci 7200000 v24.")
	expect(code == 200, "after switching to Node.js 24: %d %q", code, body)
	termRun(c, fmt.Sprintf("/api/v1/sites/%d/terminal", node.ID),
		"node -v; npm config get cache; cd app && npm ls ms; touch ~/tmp/.npm/ci-writable && echo cache-ok",
		"v24.", "/tmp/.npm", "ms@2.1.3", "cache-ok")
}

// appMemoryLimit: over its memory limit the app is restarted (no swapping).
func appMemoryLimit(c *client, node site) {
	unit := appUnit(node)
	updateApp(c, node.ID, nodeSettings("24", 128))
	code, _ := appGet(nodeHost, "ci-node hello-ci")
	expect(code == 200, "after lowering the memory limit: %d", code)
	expect(systemctlOut("show", "-p", "MemoryMax", "--value", unit) == fmt.Sprint(128<<20), "MemoryMax: %s", systemctlOut("show", "-p", "MemoryMax", "--value", unit))
	before := getAppStatus(c, node.ID).Restarts
	short := &http.Client{Timeout: 5 * time.Second, Transport: appHTTP.Transport}
	if resp, err := short.Get("http://" + nodeHost + "/eat"); err == nil {
		resp.Body.Close()
	}
	waitFor("the app to restart after using more memory than its limit", 90*time.Second, func() bool {
		return getAppStatus(c, node.ID).Restarts > before
	})
	code, _ = appGet(nodeHost, "ci-node hello-ci")
	expect(code == 200, "after the memory restart: %d", code)
	expect(strings.Contains(strings.ToLower(appLog(c, node.ID)), "oom"), "the log does not say memory ran out:\n%s", appLog(c, node.ID))
	updateApp(c, node.ID, nodeSettings("24", 256))
}

// pythonApp runs Flask under gunicorn, in the app's virtual environment.
func pythonApp(c *client) site {
	py := createApp(c, pyHost, "python")
	code, body := appGet(pyHost, "Your Python app is running")
	expect(code == 200, "python starter app: %d %q", code, body)
	pdir := "/home/s_" + py.Slug + "/app"
	writeAs(py.Slug, pdir+"/requirements.txt", "flask==3.1.2\ngunicorn==23.0.0\n")
	writeAs(py.Slug, pdir+"/web.py", "import os\nfrom flask import Flask\napp = Flask(__name__)\n\n@app.get('/')\ndef index():\n    return 'ci-python ' + os.environ.get('GREETING', '')\n")
	updateApp(c, py.ID, pySettings(gunicorn))
	runJob(c, "POST", fmt.Sprintf("/api/v1/sites/%d/app/deps", py.ID), nil)
	code, body = appGet(pyHost, "ci-python hi-flask")
	expect(code == 200, "python app: %d %q", code, body)
	termRun(c, fmt.Sprintf("/api/v1/sites/%d/terminal", py.ID), "command -v python pip; pip show flask | head -2",
		pdir+"/.venv/bin/python", pdir+"/.venv/bin/pip", "Version: 3.1.2")
	return py
}

// appCrashRestarts: a crashing app is restarted again and again, and the log says why.
func appCrashRestarts(c *client, py site) {
	updateApp(c, py.ID, pySettings(`python -c "import sys; print('ci-crash', flush=True); sys.exit(3)"`))
	var st appStatus
	waitFor("a crashing app to be restarted twice", 90*time.Second, func() bool {
		st = getAppStatus(c, py.ID)
		return st.Restarts >= 2
	})
	expect(st.Enabled, "a crashing app counts as stopped: %+v", st)
	expect(strings.Contains(appLog(c, py.ID), "ci-crash"), "the crash output is not in the log")
	updateApp(c, py.ID, pySettings(gunicorn))
	code, _ := appGet(pyHost, "ci-python hi-flask")
	expect(code == 200, "after fixing the crash: %d", code)
}

// appsAtBoot: running apps start at boot, stopped ones stay stopped.
func appsAtBoot(c *client, node, py site) {
	unit, pyUnit := appUnit(node), appUnit(py)
	appControl(c, py.ID, "stop")
	systemctlOut("stop", unit)
	expect(systemctlOut("is-active", unit) != "active", "could not stop %s", unit)
	out, err := exec.Command("systemctl", "start", "multi-user.target").CombinedOutput()
	expect(err == nil, "start multi-user.target: %v %s", err, out)
	code, _ := appGet(nodeHost, "ci-node hello-ci")
	expect(code == 200, "the running app did not come back at boot: %d", code)
	time.Sleep(3 * time.Second)
	expect(systemctlOut("is-active", pyUnit) != "active", "the stopped app started at boot")
	appControl(c, py.ID, "start")
	code, _ = appGet(pyHost, "ci-python hi-flask")
	expect(code == 200, "python after start: %d", code)
}

// appsBackup backs up the Node.js site, breaks it and restores it.
func appsBackup(c *client) error {
	node := findSite(c, nodeHost)
	expect(node.ID != 0, "%s not found", nodeHost)
	dest := localDestination(c)
	var plan struct {
		ID int64 `json:"id"`
	}
	code, err := c.do("POST", "/api/v1/backups/plans", map[string]any{
		"name": "Node app", "destination_id": dest, "all_sites": false, "site_ids": []int64{node.ID}, "include_system": false,
		"frequency": "daily", "weekday": 0, "hour": 4, "keep_daily": 7, "keep_weekly": 4, "keep_monthly": 6, "enabled": true,
	}, &plan)
	expect(err == nil && code == 201, "plan: %d %v", code, err)
	runJob(c, "POST", fmt.Sprintf("/api/v1/backups/plans/%d/run", plan.ID), nil)
	snap := newestSiteSnapshot(c, dest, node.ID)
	expect(snap != "", "no snapshot of %s", nodeHost)

	// Break the app: new code that crashes, packages gone.
	dir := "/home/s_" + node.Slug + "/app"
	writeAs(node.Slug, dir+"/main.js", "throw new Error('ci-broken')\n")
	expect(os.RemoveAll(dir+"/node_modules") == nil, "remove node_modules")
	appControl(c, node.ID, "restart")
	code, _ = appGet(nodeHost, "never")
	expect(code == 502, "the broken app answered: %d", code)

	runJob(c, "POST", fmt.Sprintf("/api/v1/sites/%d/backups/restore", node.ID), map[string]any{
		"destination_id": dest, "snapshot": snap, "files": true, "paths": []string{}, "dbs": []string{},
	})
	code, body := appGet(nodeHost, "ci-node hello-ci 7200000 v24.")
	expect(code == 200, "the app after a restore: %d %q", code, body)
	expect(fileExists(dir+"/node_modules/ms/package.json") && owner(dir+"/main.js") == "s_"+node.Slug, "restored app folder")
	expect(getAppStatus(c, node.ID).Enabled, "the restored app is not switched on")
	fmt.Println("ok: a Node.js site's app folder and packages come back from a backup and the app restarts")
	return nil
}

// newestSiteSnapshot is the site's newest snapshot that is not a safety copy.
func newestSiteSnapshot(c *client, dest, siteID int64) string {
	var snaps struct {
		Snapshots []struct {
			ID     string    `json:"id"`
			Time   time.Time `json:"time"`
			SiteID int64     `json:"site_id"`
			Safety bool      `json:"safety"`
		} `json:"snapshots"`
	}
	code, err := c.do("GET", fmt.Sprintf("/api/v1/backups/destinations/%d/snapshots", dest), nil, &snaps)
	expect(err == nil && code == 200, "snapshots: %d %v", code, err)
	var snap string
	var newest time.Time
	for _, s := range snaps.Snapshots {
		if s.SiteID == siteID && !s.Safety && s.Time.After(newest) {
			snap, newest = s.ID, s.Time
		}
	}
	return snap
}

// appsFinal checks the apps after the panel updates, then deletes them.
func appsFinal(c *client) error {
	code, body := appGet(nodeHost, "ci-node hello-ci 7200000 v24. proto=https")
	expect(code == 200, "node app after the panel updates: %d %q", code, body)
	code, body = appGet(pyHost, "ci-python hi-flask")
	expect(code == 200, "python app after the panel updates: %d %q", code, body)
	for _, d := range []string{nodeHost, pyHost} {
		s := findSite(c, d)
		expect(s.ID != 0, "%s not found", d)
		runJob(c, "DELETE", fmt.Sprintf("/api/v1/sites/%d", s.ID), map[string]string{"confirm": d})
		for _, p := range []string{
			"/etc/systemd/system/skp-app-" + s.Slug + ".service",
			"/etc/skpanel-apps/" + s.Slug + ".env",
			"/etc/skpanel-apps/" + s.Slug + ".start",
			"/home/s_" + s.Slug,
			"/etc/logrotate.d/skpanel-site-" + s.Slug,
		} {
			expect(!fileExists(p), "%s: %s left behind", d, p)
		}
		expect(systemctlOut("is-active", "skp-app-"+s.Slug+".service") != "active", "%s: app still running", d)
		expect(!strings.Contains(guardRules(), fmt.Sprintf(" %d meta skuid", appPort(s))), "%s: its port's rules left behind", d)
	}
	fmt.Println("ok: apps survive panel updates; deleting the sites removes their services and files")
	return nil
}
