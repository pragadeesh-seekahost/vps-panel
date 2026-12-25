package main

import (
	"fmt"
	"os"
	"os/exec"
	"strings"
	"time"
)

// A Git host on this server: the cigit account serves shop.git over SSH with git-shell, the way
// GitHub serves a repository to a deploy key.
const (
	deployHost = "deploy.ci-test.example"
	gitUser    = "cigit"
	gitHome    = "/home/" + gitUser
	gitWork    = gitHome + "/work"
	gitRepo    = gitUser + "@git.ci-test.example:shop.git"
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
	Connected bool        `json:"connected"`
	Name      string      `json:"name"`
	Auto      bool        `json:"auto"`
	SSH       bool        `json:"ssh"`
	PublicKey string      `json:"public_key"`
	Folder    string      `json:"folder"`
	Deploys   []deployRun `json:"deploys"`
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

func gitAs(args ...string) string {
	out, err := exec.Command("runuser", append([]string{"-u", gitUser, "--", "git", "-C", gitWork, "-c", "user.name=CI", "-c", "user.email=ci@ci-test.example"}, args...)...).CombinedOutput()
	expect(err == nil, "git %v: %v\n%s", args, err, out)
	return strings.TrimSpace(string(out))
}

// commit writes files into the Git host's work tree, commits and pushes them, and returns the
// commit.
func commit(subject string, files map[string]string) string {
	for name, body := range files {
		expect(os.WriteFile(gitWork+"/"+name, []byte(body), 0o644) == nil, "write %s", name)
	}
	run("chown", "-R", gitUser+":"+gitUser, gitWork)
	gitAs("add", "--all")
	gitAs("commit", "--quiet", "-m", subject)
	gitAs("push", "--quiet", "origin", "main")
	return gitAs("rev-parse", "HEAD")
}

func gitHost() {
	if _, err := os.Stat(gitHome); err != nil {
		run("useradd", "--create-home", "--shell", "/usr/bin/git-shell", gitUser)
	}
	run("runuser", "-u", gitUser, "--", "git", "init", "--quiet", "--bare", "--initial-branch=main", gitHome+"/shop.git")
	run("runuser", "-u", gitUser, "--", "git", "init", "--quiet", "--initial-branch=main", gitWork)
	gitAs("remote", "add", "origin", gitHome+"/shop.git")
}

func authorize(key string) {
	run("install", "-d", "-m", "700", "-o", gitUser, "-g", gitUser, gitHome+"/.ssh")
	expect(os.WriteFile(gitHome+"/.ssh/authorized_keys", []byte("restrict "+key+"\n"), 0o600) == nil, "write authorized_keys")
	run("chown", gitUser+":"+gitUser, gitHome+"/.ssh/authorized_keys")
}

func connectRefused(c *client, id int64, branch, want string) {
	var e struct{ Error struct{ Message string } }
	code, err := c.do("PUT", fmt.Sprintf("/api/v1/sites/%d/deploy", id), map[string]any{"repo": gitRepo, "branch": branch, "auto": true}, &e)
	expect(err == nil && code == 422 && strings.Contains(e.Error.Message, want), "connect %s: %d %v %q, want %q", branch, code, err, e.Error.Message, want)
	expect(!getDeploy(c, id).Connected, "a refused repository was connected")
}

// gitDeploy connects a Node.js app to the Git host, deploys it by hand, then on a push, then a
// commit whose build fails, and disconnects it.
func gitDeploy(c *client) error {
	gitHost()
	first := commit("First version", merge(deployFiles, map[string]string{"version.txt": "v1"}))
	s := createApp(c, deployHost, "node")
	st := getDeploy(c, s.ID)
	expect(!st.Connected && st.Folder == "app" && strings.HasPrefix(st.PublicKey, "ssh-ed25519 "), "deploy status before connecting: %+v", st)

	connectRefused(c, s.ID, "main", "refused the deploy key")
	authorize(st.PublicKey)
	connectRefused(c, s.ID, "nope", "no branch with this name")
	j := runJob(c, "PUT", fmt.Sprintf("/api/v1/sites/%d/deploy", s.ID), map[string]any{"repo": gitRepo, "branch": "main", "auto": true})
	expect(strings.Contains(j.Log, "The code is now at "+first[:7]+": First version") && strings.Contains(j.Log, "npm run build"), "deploy log:\n%s", j.Log)
	code, body := appGet(deployHost, "ci-deploy built v1")
	expect(code == 200, "the deployed app: %d %q", code, body)
	dir := "/home/s_" + s.Slug + "/app"
	expect(owner(dir+"/server.js") == "s_"+s.Slug && owner(dir+"/.git") == "s_"+s.Slug, "deployed files are not the site user's")
	st = getDeploy(c, s.ID)
	expect(st.Connected && st.SSH && st.Name == "git.ci-test.example/shop" && len(st.Deploys) == 1 &&
		st.Deploys[0].Commit == first && st.Deploys[0].By == email && !st.Deploys[0].Auto, "deploy status after connecting: %+v", st)

	writeAs(s.Slug, dir+"/upload.txt", "a visitor's upload")
	second := commit("Second version", map[string]string{"version.txt": "v2"})
	d := waitAutoDeploy(c, s.ID, second)
	expect(d.State == "succeeded" && d.Subject == "Second version", "automatic deploy: %+v", d)
	code, body = appGet(deployHost, "ci-deploy built v2")
	expect(code == 200, "the app after the automatic deploy: %d %q", code, body)
	expect(readFile(dir+"/upload.txt") == "a visitor's upload", "the deploy removed a file the repository does not have")

	deployFailed(c, s)
	deployDisconnect(c, s, st.PublicKey)
	fmt.Println("ok: Git deploy: a Node.js app deploys from a repository over SSH with its deploy key, builds and restarts; a push deploys it automatically; uploads stay; a failed build leaves the app running")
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

// waitAutoDeploy waits for the 2-minute check to deploy a commit by itself.
func waitAutoDeploy(c *client, id int64, commit string) deployRun {
	deadline := time.Now().Add(5 * time.Minute)
	for {
		st := getDeploy(c, id)
		if d := st.Deploys[0]; d.Commit == commit && d.State != "running" {
			expect(d.Auto && d.By == "", "the deploy of %s was not automatic: %+v", commit, d)
			return d
		}
		expect(time.Now().Before(deadline), "no automatic deploy of %s after 5 minutes: %+v", commit, st.Deploys)
		time.Sleep(5 * time.Second)
	}
}

// deployFailed turns automatic deploys off, then deploys a commit whose build fails: the job
// fails, the list says why, and the app keeps running the last version.
func deployFailed(c *client, s site) {
	code, err := c.do("PUT", fmt.Sprintf("/api/v1/sites/%d/deploy", s.ID), map[string]any{"repo": gitRepo, "branch": "main", "auto": false}, nil)
	expect(err == nil && code == 204, "turn automatic deploys off: %d %v", code, err)
	commit("Broken build", map[string]string{"build.js": "process.exit(3);\n", "version.txt": "v3"})
	var r struct{ Job job }
	code, err = c.do("POST", fmt.Sprintf("/api/v1/sites/%d/deploy/run", s.ID), nil, &r)
	expect(err == nil && code == 202, "deploy now: %d %v", code, err)
	j := waitJobEnd(c, r.Job.ID, 10*time.Minute)
	expect(j.State == "failed" && strings.Contains(j.Error, "the log says why"), "a broken build: %s %q\n%s", j.State, j.Error, j.Log)
	st := getDeploy(c, s.ID)
	expect(!st.Auto && st.Deploys[0].State == "failed" && st.Deploys[0].Error != "" && !st.Deploys[0].Auto, "deploy list after a failed build: %+v", st.Deploys[0])
	code, body := appGet(deployHost, "ci-deploy built v2")
	expect(code == 200, "the app after a failed build: %d %q", code, body)
}

// deployDisconnect keeps the code and the list of deploys, and replaces the deploy key; deleting
// the site removes its key.
func deployDisconnect(c *client, s site, oldKey string) {
	code, err := c.do("DELETE", fmt.Sprintf("/api/v1/sites/%d/deploy", s.ID), nil, nil)
	expect(err == nil && code == 204, "disconnect: %d %v", code, err)
	st := getDeploy(c, s.ID)
	expect(!st.Connected && len(st.Deploys) == 3 && st.PublicKey != oldKey, "after disconnecting: %+v", st)
	expect(fileExists("/home/s_"+s.Slug+"/app/server.js"), "disconnecting removed the code")
	expect(siteDelete(c, deployHost) == nil, "delete the deploy site")
	expect(!fileExists("/etc/skpanel-git/"+s.Slug), "the deploy key outlived its site")
}
