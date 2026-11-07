package main

import (
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"strings"
	"time"
)

// appSite fetches http://127.0.0.1/ for a host until the body contains
// want (an app takes a moment to start after a restart).
func appGet(host, want string) (int, string) {
	cl := &http.Client{Timeout: 10 * time.Second, Transport: &http.Transport{Proxy: nil}}
	var code int
	var body string
	for range 40 {
		req, _ := http.NewRequest("GET", "http://127.0.0.1/", nil)
		req.Host = host
		resp, err := cl.Do(req)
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

func appJob(c *client, method, path string, body any) {
	var r struct {
		Job job `json:"job"`
	}
	code, err := c.do(method, path, body, &r)
	expect(err == nil && code == 202, "%s %s: %d %v", method, path, code, err)
	waitJob(c, r.Job.ID, 20*time.Minute)
}

func mainPIDUser(unit string) string {
	pid, _ := exec.Command("systemctl", "show", "-p", "MainPID", "--value", unit).Output()
	user, _ := exec.Command("ps", "-o", "user=", "-p", strings.TrimSpace(string(pid))).Output()
	return strings.TrimSpace(string(user))
}

// apps runs a Node.js app (with an npm package) and a Python app (Flask
// under gunicorn) through the panel, then removes them.
func apps(c *client) error {
	// ---- Node.js
	node := createApp(c, "node.ci-test.example", "node")
	code, body := appGet("node.ci-test.example", "Your Node.js app is running")
	expect(code == 200, "node starter app: %d %q", code, body)
	dir := "/home/s_" + node.Slug + "/app"
	writeAs(node.Slug, dir+"/package.json", `{"name":"ci","private":true,"dependencies":{"ms":"2.1.3"}}`)
	writeAs(node.Slug, dir+"/main.js", `const http = require("http"); const ms = require("ms");
http.createServer((q, r) => r.end("ci-node " + process.env.GREETING + " " + ms("2h") + " " + process.version)).listen(process.env.PORT, "127.0.0.1", () => console.log("ci app listening"));
`)
	appJob(c, "PUT", fmt.Sprintf("/api/v1/sites/%d/app", node.ID), map[string]any{"version": "22", "command": "node main.js", "memory_mb": 256, "env": map[string]string{"GREETING": "hello-ci"}})
	appJob(c, "POST", fmt.Sprintf("/api/v1/sites/%d/app/deps", node.ID), nil)
	_, err := os.Stat(dir + "/node_modules/ms/package.json")
	expect(err == nil, "npm did not install ms")
	code, body = appGet("node.ci-test.example", "ci-node hello-ci 7200000 v22.")
	expect(code == 200, "node app: %d %q", code, body)
	unit := "skp-app-" + node.Slug + ".service"
	expect(mainPIDUser(unit) == "s_"+node.Slug, "the app runs as %q, not the site's user", mainPIDUser(unit))
	env := readFile("/etc/skpanel-apps/" + node.Slug + ".env")
	expect(strings.Contains(env, "hello-ci") && owner("/etc/skpanel-apps/"+node.Slug+".env") == "root", "env file")

	var st struct {
		Status struct {
			Active  string `json:"active"`
			Enabled bool   `json:"enabled"`
		} `json:"status"`
	}
	code, err = c.do("POST", fmt.Sprintf("/api/v1/sites/%d/app/stop", node.ID), nil, &st)
	expect(err == nil && code == 200 && st.Status.Active != "active" && !st.Status.Enabled, "stop: %d %v %+v", code, err, st)
	code, _ = appGet("node.ci-test.example", "never")
	expect(code == 502, "a stopped app still answered: %d", code)
	code, err = c.do("POST", fmt.Sprintf("/api/v1/sites/%d/app/start", node.ID), nil, &st)
	expect(err == nil && code == 200, "start: %d %v", code, err)
	code, _ = appGet("node.ci-test.example", "ci-node hello-ci")
	expect(code == 200, "after start: %d", code)
	var logs struct {
		Lines []string `json:"lines"`
	}
	code, err = c.do("GET", fmt.Sprintf("/api/v1/sites/%d/app/log", node.ID), nil, &logs)
	expect(err == nil && code == 200 && strings.Contains(strings.Join(logs.Lines, "\n"), "ci app listening"), "log: %d %v %v", code, err, logs.Lines)

	// ---- Python: Flask under gunicorn, in the app's virtual environment.
	py := createApp(c, "py.ci-test.example", "python")
	code, body = appGet("py.ci-test.example", "Your Python app is running")
	expect(code == 200, "python starter app: %d %q", code, body)
	pdir := "/home/s_" + py.Slug + "/app"
	writeAs(py.Slug, pdir+"/requirements.txt", "flask==3.1.2\ngunicorn==23.0.0\n")
	writeAs(py.Slug, pdir+"/web.py", "import os\nfrom flask import Flask\napp = Flask(__name__)\n\n@app.get('/')\ndef index():\n    return 'ci-python ' + os.environ.get('GREETING', '')\n")
	appJob(c, "PUT", fmt.Sprintf("/api/v1/sites/%d/app", py.ID), map[string]any{"version": "", "command": "gunicorn -w 2 -b 127.0.0.1:$PORT web:app", "memory_mb": 256, "env": map[string]string{"GREETING": "hi-flask"}})
	appJob(c, "POST", fmt.Sprintf("/api/v1/sites/%d/app/deps", py.ID), nil)
	code, body = appGet("py.ci-test.example", "ci-python hi-flask")
	expect(code == 200, "python app: %d %q", code, body)

	// ---- Removing the sites removes their services.
	for _, d := range []string{"node.ci-test.example", "py.ci-test.example"} {
		s := findSite(c, d)
		appJob(c, "DELETE", fmt.Sprintf("/api/v1/sites/%d", s.ID), map[string]string{"confirm": d})
		_, err := os.Stat("/etc/systemd/system/skp-app-" + s.Slug + ".service")
		expect(os.IsNotExist(err), "%s: service left behind", d)
	}
	fmt.Println("ok: Node.js app with npm packages and Python app with Flask/gunicorn run as their site users; stop, start, logs and removal work")
	return nil
}
