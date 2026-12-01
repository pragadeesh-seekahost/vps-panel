package main

import (
	"fmt"
	"os/exec"
	"os/user"
	"strconv"
	"strings"
	"syscall"
	"time"
)

// The app port guard: one website's code can neither talk to another
// website's app past Nginx nor answer on its port while it is stopped.

// appPort is the port the panel gives a site's app.
func appPort(s site) int64 { return 20000 + s.ID }

func guardRules() string {
	out, _ := exec.Command("nft", "list", "table", "inet", "skpanel_apps").CombinedOutput()
	return string(out)
}

// curlAs fetches an app's port directly, as a system user.
func curlAs(user string, port int64) (string, error) {
	out, err := exec.Command("runuser", "-u", user, "--", "curl", "-sS", "-m", "5",
		fmt.Sprintf("http://127.0.0.1:%d/", port)).CombinedOutput()
	return string(out), err
}

const hijacker = `import socket, sys
s = socket.socket(socket.AF_INET, socket.SOCK_STREAM)
s.setsockopt(socket.SOL_SOCKET, socket.SO_REUSEADDR, 1)
s.bind(("127.0.0.1", int(sys.argv[1])))
s.listen(16)
while True:
    c, _ = s.accept()
    c.recv(4096)
    c.sendall(b"HTTP/1.1 200 OK\r\nContent-Length: 8\r\nConnection: close\r\n\r\nhijacked")
    c.close()
`

func appIsolation(c *client, node, py site) {
	nodePort, pyPort := appPort(node), appPort(py)
	rules := guardRules()
	for _, p := range []int64{nodePort, pyPort} {
		expect(strings.Contains(rules, fmt.Sprintf("tcp sport %d meta skuid != ", p)) && strings.Contains(rules, fmt.Sprintf("tcp dport %d meta skuid != ", p)),
			"port %d is not guarded:\n%s", p, rules)
	}
	expect(systemctlOut("is-enabled", "skpanel-app-guard.service") == "enabled", "the guard does not load at boot")

	// The site itself and the web server reach the app; another site does not.
	out, err := curlAs("s_"+node.Slug, nodePort)
	expect(err == nil && strings.Contains(out, "ci-node"), "the site cannot reach its own app: %v %s", err, out)
	out, err = curlAs("www-data", nodePort)
	expect(err == nil && strings.Contains(out, "ci-node"), "the web server cannot reach the app: %v %s", err, out)
	out, err = curlAs("s_"+py.Slug, nodePort)
	expect(err != nil && !strings.Contains(out, "ci-node"), "another website reached the app directly: %s", out)

	// The app is stopped and another website listens on its port: nobody
	// gets an answer from it, Nginx included.
	appControl(c, node.ID, "stop")
	unit := "skp-app-" + node.Slug + ".service"
	waitFor(unit+" to stop", 30*time.Second, func() bool { return systemctlOut("is-active", unit) != "active" })
	// Started directly as the other site's user (not through runuser,
	// whose child would outlive a kill and keep the port).
	u, err := user.Lookup("s_" + py.Slug)
	expect(err == nil, "user of %s: %v", py.Domain, err)
	uid, _ := strconv.Atoi(u.Uid)
	gid, _ := strconv.Atoi(u.Gid)
	h := exec.Command("python3", "-c", hijacker, fmt.Sprint(nodePort))
	h.Dir = "/"
	h.SysProcAttr = &syscall.SysProcAttr{Credential: &syscall.Credential{Uid: uint32(uid), Gid: uint32(gid), Groups: []uint32{}}}
	expect(h.Start() == nil, "start the listener")
	stopped := false
	stop := func() {
		if !stopped {
			stopped = true
			_ = h.Process.Kill()
			_ = h.Wait()
		}
	}
	defer stop()
	waitFor("the other website to listen", 20*time.Second, func() bool {
		out, _ := exec.Command("ss", "-Hltn", fmt.Sprintf("sport = :%d", nodePort)).Output()
		return strings.Contains(string(out), "LISTEN")
	})
	out, _ = curlAs("www-data", nodePort)
	expect(!strings.Contains(out, "hijacked"), "another website answered on the app's port: %s", out)
	if resp, err := appHTTP.Get("http://" + nodeHost + "/"); err == nil {
		b := make([]byte, 512)
		n, _ := resp.Body.Read(b)
		resp.Body.Close()
		expect(!strings.Contains(string(b[:n]), "hijacked"), "Nginx served another website's answer for %s", nodeHost)
	}
	stop()
	waitFor("the other website's listener to go", 20*time.Second, func() bool {
		out, _ := exec.Command("ss", "-Hltn", fmt.Sprintf("sport = :%d", nodePort)).Output()
		return !strings.Contains(string(out), "LISTEN")
	})
	appControl(c, node.ID, "start")
	code, body := appGet(nodeHost, "ci-node hello-ci")
	expect(code == 200, "the app after the test: %d %q", code, body)
	fmt.Printf("ok: app ports %d and %d answer only their own websites; another website can neither reach them nor answer on them\n", nodePort, pyPort)
}
