package main

import (
	"fmt"
	"os"
	"strings"
	"time"
)

// A Git host on this server: the cigit account serves repositories over SSH with git-shell, the
// way GitHub serves a repository to a deploy key, and over https (gitHTTPS).
const (
	deployHost = "deploy.ci-test.example"
	gitUser    = "cigit"
	gitHome    = "/home/" + gitUser
	gitName    = "git.ci-test.example"
)

type deployRun struct {
	JobID   string `json:"job_id"`
	State   string `json:"state"`
	Error   string `json:"error"`
	Commit  string `json:"commit"`
	Auto    bool   `json:"auto"`
	By      string `json:"by"`
	Subject string `json:"subject"`
}

type deployStatus struct {
	Connected  bool        `json:"connected"`
	Name       string      `json:"name"`
	Branch     string      `json:"branch"`
	Auto       bool        `json:"auto"`
	SSH        bool        `json:"ssh"`
	CheckError string      `json:"check_error"`
	PublicKey  string      `json:"public_key"`
	Folder     string      `json:"folder"`
	Deploys    []deployRun `json:"deploys"`
}

// The app shows what its build step wrote when it started, so a page with the new version means
// the deploy got the code, built it and restarted the app.
var deployFiles = map[string]string{
	".gitignore":   "node_modules/\ndist/\n",
	"package.json": `{"name":"ci-deploy","private":true,"scripts":{"build":"node build.js","start":"node server.js"}}`,
	"build.js": `const fs = require("fs");
fs.mkdirSync("dist", { recursive: true });
fs.writeFileSync("dist/msg.txt", "ci-deploy built " + fs.readFileSync("version.txt", "utf8").trim());
`,
	"server.js": `const msg = require("fs").readFileSync(__dirname + "/dist/msg.txt", "utf8");
require("http").createServer((req, res) => res.end(msg)).listen(process.env.PORT, "127.0.0.1");
`,
}

func getDeploy(c *client, id int64) deployStatus {
	var st deployStatus
	code, err := c.do("GET", fmt.Sprintf("/api/v1/sites/%d/deploy", id), nil, &st)
	expect(err == nil && code == 200, "deploy status: %d %v", code, err)
	return st
}

func connect(c *client, id int64, repo, branch string, auto bool) job {
	return runJob(c, "PUT", fmt.Sprintf("/api/v1/sites/%d/deploy", id), map[string]any{"repo": repo, "branch": branch, "auto": auto})
}

func connectRefused(c *client, id int64, repo, branch, want string) {
	var e struct{ Error struct{ Message string } }
	code, err := c.do("PUT", fmt.Sprintf("/api/v1/sites/%d/deploy", id), map[string]any{"repo": repo, "branch": branch, "auto": true}, &e)
	expect(err == nil && code == 422 && strings.Contains(e.Error.Message, want), "connect %s: %d %v %q, want %q", branch, code, err, e.Error.Message, want)
	expect(!getDeploy(c, id).Connected, "a refused repository was connected")
}

func deployNow(c *client, id int64) job {
	var r struct{ Job job }
	code, err := c.do("POST", fmt.Sprintf("/api/v1/sites/%d/deploy/run", id), nil, &r)
	expect(err == nil && code == 202, "deploy now: %d %v", code, err)
	return waitJobEnd(c, r.Job.ID, 10*time.Minute)
}

// gitDeploy connects a Node.js app to the Git host and deploys it by hand, then on a push, past
// a time the repository refused it, then a commit whose build fails, then another branch and a
// rewritten history, and disconnects it. A Python app deploys over https, and a PHP site stays
// connected for the browser test and the panel updates (deployFinal).
func gitDeploy(c *client) error {
	gitHost()
	shop := gitRepo{"shop"}
	shop.create()
	first := shop.commit("First version", merge(deployFiles, map[string]string{"version.txt": "v1", "old.txt": "gone in v2"}))
	s := createApp(c, deployHost, "node")
	st := getDeploy(c, s.ID)
	expect(!st.Connected && st.Folder == "app" && strings.HasPrefix(st.PublicKey, "ssh-ed25519 "), "deploy status before connecting: %+v", st)

	connectRefused(c, s.ID, shop.ssh(), "main", "refused the deploy key")
	authorize(st.PublicKey)
	connectRefused(c, s.ID, shop.ssh(), "nope", "no branch with this name")
	j := connect(c, s.ID, shop.ssh(), "main", true)
	expect(strings.Contains(j.Log, "The code is now at "+first[:7]+": First version") && strings.Contains(j.Log, "npm run build"), "deploy log:\n%s", j.Log)
	code, body := appGet(deployHost, "ci-deploy built v1")
	expect(code == 200, "the deployed app: %d %q", code, body)
	dir := "/home/s_" + s.Slug + "/app"
	expect(owner(dir+"/server.js") == "s_"+s.Slug && owner(dir+"/.git") == "s_"+s.Slug, "deployed files are not the site user's")
	st = getDeploy(c, s.ID)
	expect(st.Connected && st.SSH && st.Name == gitName+"/shop" && st.Branch == "main" && len(st.Deploys) == 1 &&
		st.Deploys[0].Commit == first && st.Deploys[0].By == email && !st.Deploys[0].Auto, "deploy status after connecting: %+v", st)

	autoDeployPastRefusal(c, s, shop, st.PublicKey)
	deployFailed(c, s, shop)
	deployOtherBranch(c, s, shop)
	deployDisconnect(c, s, st.PublicKey, 5)
	fmt.Println("ok: Git deploy: a Node.js app deploys over SSH with its deploy key, builds and restarts; a push deploys it automatically, also after the repository refused it for a while; uploads stay and files the repository removed go; a failed build leaves the app running; another branch and a rewritten history deploy")

	pythonOverHTTPS(c)
	phpStaysConnected(c)
	return nil
}

func merge(a, b map[string]string) map[string]string {
	out := map[string]string{}
	for k, v := range a {
		out[k] = v
	}
	for k, v := range b {
		out[k] = v
	}
	return out
}

// autoDeployPastRefusal pushes a version while the Git host refuses the deploy key: the Deploy
// tab says why it cannot check, and once the key is back the version deploys by itself, keeping a
// visitor's upload and removing the file the repository removed.
func autoDeployPastRefusal(c *client, s site, shop gitRepo, key string) {
	dir := "/home/s_" + s.Slug + "/app"
	writeAs(s.Slug, dir+"/upload.txt", "a visitor's upload")
	authorize()
	expect(os.Remove(shop.work()+"/old.txt") == nil, "remove old.txt")
	second := shop.commit("Second version", map[string]string{"version.txt": "v2"})
	waitDeploy(c, s.ID, "the check that cannot reach the repository", func(st deployStatus) bool {
		return strings.Contains(st.CheckError, "refused the deploy key")
	})
	authorize(key)
	d := waitAutoDeploy(c, s.ID, second)
	expect(d.State == "succeeded" && d.Subject == "Second version" && getDeploy(c, s.ID).CheckError == "", "automatic deploy: %+v", getDeploy(c, s.ID))
	code, body := appGet(deployHost, "ci-deploy built v2")
	expect(code == 200, "the app after the automatic deploy: %d %q", code, body)
	expect(readFile(dir+"/upload.txt") == "a visitor's upload", "the deploy removed a file the repository does not have")
	expect(!fileExists(dir+"/old.txt"), "a file the repository removed is still there")
}

// waitDeploy waits up to two rounds of the automatic check for the Deploy tab to show what done
// looks for.
func waitDeploy(c *client, id int64, what string, done func(deployStatus) bool) deployStatus {
	deadline := time.Now().Add(5 * time.Minute)
	for {
		st := getDeploy(c, id)
		if done(st) {
			return st
		}
		expect(time.Now().Before(deadline), "%s after 5 minutes: %+v", what, st)
		time.Sleep(5 * time.Second)
	}
}

// waitAutoDeploy waits for the 2-minute check to deploy a commit by itself.
func waitAutoDeploy(c *client, id int64, commit string) deployRun {
	st := waitDeploy(c, id, "no automatic deploy of "+commit, func(st deployStatus) bool {
		return len(st.Deploys) > 0 && st.Deploys[0].Commit == commit && st.Deploys[0].State != "running"
	})
	d := st.Deploys[0]
	expect(d.Auto && d.By == "", "the deploy of %s was not automatic: %+v", commit, d)
	return d
}

// deployFailed turns automatic deploys off, then deploys a commit whose build fails: the job
// fails, the list says why, and the app keeps running the last version.
func deployFailed(c *client, s site, shop gitRepo) {
	code, err := c.do("PUT", fmt.Sprintf("/api/v1/sites/%d/deploy", s.ID), map[string]any{"repo": shop.ssh(), "branch": "main", "auto": false}, nil)
	expect(err == nil && code == 204, "turn automatic deploys off: %d %v", code, err)
	shop.commit("Broken build", map[string]string{"build.js": "process.exit(3);\n", "version.txt": "v3"})
	j := deployNow(c, s.ID)
	expect(j.State == "failed" && strings.Contains(j.Error, "the log says why"), "a broken build: %s %q\n%s", j.State, j.Error, j.Log)
	st := getDeploy(c, s.ID)
	expect(!st.Auto && st.Deploys[0].State == "failed" && st.Deploys[0].Error != "" && !st.Deploys[0].Auto, "deploy list after a failed build: %+v", st.Deploys[0])
	code, body := appGet(deployHost, "ci-deploy built v2")
	expect(code == 200, "the app after a failed build: %d %q", code, body)
}

// deployOtherBranch switches the website to another branch, which deploys it, then rewrites that
// branch's history with a force push, which the next deploy follows.
func deployOtherBranch(c *client, s site, shop gitRepo) {
	shop.git("checkout", "--quiet", "-b", "next", "HEAD~1")
	shop.commit("Next version", map[string]string{"version.txt": "v-next"})
	j := connect(c, s.ID, shop.ssh(), "next", false)
	expect(j.State == "succeeded" && strings.Contains(j.Log, "Next version"), "deploying another branch:\n%s", j.Log)
	code, body := appGet(deployHost, "ci-deploy built v-next")
	expect(code == 200 && getDeploy(c, s.ID).Branch == "next", "the app on the next branch: %d %q", code, body)

	expect(os.WriteFile(shop.work()+"/version.txt", []byte("v-rewritten"), 0o644) == nil, "write version.txt")
	shop.git("commit", "--quiet", "--all", "--amend", "-m", "Rewritten version")
	shop.git("push", "--quiet", "--force", "origin", "HEAD")
	shop.serve()
	rewritten := shop.git("rev-parse", "HEAD")
	j = deployNow(c, s.ID)
	expect(j.State == "succeeded" && getDeploy(c, s.ID).Deploys[0].Commit == rewritten, "deploying a rewritten history: %s\n%s", j.State, j.Log)
	code, body = appGet(deployHost, "ci-deploy built v-rewritten")
	expect(code == 200, "the app after a rewritten history: %d %q", code, body)
}

// deployDisconnect keeps the code and the list of deploys, and replaces the deploy key; deleting
// the site removes its key.
func deployDisconnect(c *client, s site, oldKey string, deploys int) {
	code, err := c.do("DELETE", fmt.Sprintf("/api/v1/sites/%d/deploy", s.ID), nil, nil)
	expect(err == nil && code == 204, "disconnect: %d %v", code, err)
	st := getDeploy(c, s.ID)
	expect(!st.Connected && len(st.Deploys) == deploys && st.PublicKey != oldKey, "after disconnecting: %+v", st)
	expect(fileExists("/home/s_"+s.Slug+"/"+st.Folder), "disconnecting removed the code")
	expect(siteDelete(c, s.Domain) == nil, "delete %s", s.Domain)
	expect(!fileExists("/etc/skpanel-git/"+s.Slug), "the deploy key outlived its site")
}
