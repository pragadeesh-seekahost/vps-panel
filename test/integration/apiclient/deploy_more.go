package main

import (
	"fmt"
	"strings"
)

const (
	pyDeployHost  = "deploy-py.ci-test.example"
	phpDeployHost = "deploy-php.ci-test.example"
	// A commit subject with markup, shown as plain text in the browser test after this step.
	hostileSubject = `Composer "><img src=x onerror=alert(5)>`
)

// The Python app needs the package pip installs from requirements.txt.
const pyDeployApp = `import os, six
from wsgiref.simple_server import make_server
here = os.path.dirname(os.path.abspath(__file__))
msg = ("ci-deploy-py " + open(os.path.join(here, "version.txt")).read().strip() + " six " + six.__version__).encode()
def app(environ, start_response):
    start_response("200 OK", [("Content-Type", "text/plain")])
    return [msg]
make_server("127.0.0.1", int(os.environ["PORT"]), app).serve_forever()
`

// The PHP page says whether Composer's packages are installed.
const phpDeployPage = `<?php echo 'ci-deploy-php ', trim(file_get_contents(__DIR__ . '/version.txt')), is_file(__DIR__ . '/vendor/autoload.php') ? ' vendor' : ' no-vendor';
`

// pythonOverHTTPS deploys a Python app from a public repository over https, so without the deploy
// key: an untrusted certificate and a missing repository are refused first, with the reason.
func pythonOverHTTPS(c *client) {
	trust, stop := gitHTTPS()
	defer stop()
	py := gitRepo{"py"}
	py.create()
	first := py.commit("Python version", map[string]string{"requirements.txt": "six==1.17.0\n", "app.py": pyDeployApp, "version.txt": "py-v1"})
	s := createApp(c, pyDeployHost, "python")
	connectRefused(c, s.ID, py.https(), "main", "its certificate is not trusted")
	trust()
	connectRefused(c, s.ID, gitRepo{"missing"}.https(), "main", "The repository was not found")
	j := connect(c, s.ID, py.https(), "main", false)
	expect(strings.Contains(j.Log, "Successfully installed six-1.17.0"), "Python deploy log:\n%s", j.Log)
	code, body := appGet(pyDeployHost, "ci-deploy-py py-v1 six 1.17.0")
	expect(code == 200, "the deployed Python app: %d %q", code, body)
	st := getDeploy(c, s.ID)
	expect(st.Connected && !st.SSH && st.Name == gitName+"/py" && st.Deploys[0].Commit == first, "Python deploy status: %+v", st)
	deployDisconnect(c, s, st.PublicKey, 1)
	fmt.Println("ok: a Python app deploys from a public repository over https and installs its packages with pip; an untrusted certificate and a missing repository are refused with the reason")
}

// phpStaysConnected deploys a PHP site without Composer, then automatically with it, and leaves
// it connected for the browser test, the panel updates and the support bundle.
func phpStaysConnected(c *client) {
	var st stackStatus
	c.do("GET", "/api/v1/stack", nil, &st)
	runJob(c, "POST", "/api/v1/sites", map[string]any{"domain": phpDeployHost, "kind": "php", "php": nativePHP(st), "www": "off", "aliases": []string{}})
	s := findSite(c, phpDeployHost)
	repo := gitRepo{"php"}
	repo.create()
	repo.commit("Plain PHP", map[string]string{"ci.php": phpDeployPage, "version.txt": "php-v1"})
	authorize(getDeploy(c, s.ID).PublicKey)
	j := connect(c, s.ID, repo.ssh(), "main", true)
	expect(strings.Contains(j.Log, "There is no composer.json"), "PHP deploy without Composer:\n%s", j.Log)
	code, body := appGetPath(phpDeployHost, "/ci.php", "ci-deploy-php php-v1 no-vendor")
	expect(code == 200, "the deployed PHP site: %d %q", code, body)

	second := repo.commit(hostileSubject, map[string]string{"composer.json": `{"require":{}}` + "\n", "version.txt": "php-v2"})
	d := waitAutoDeploy(c, s.ID, second)
	expect(d.State == "succeeded" && d.Subject == hostileSubject, "automatic PHP deploy: %+v", d)
	code, body = appGetPath(phpDeployHost, "/ci.php", "ci-deploy-php php-v2 vendor")
	expect(code == 200, "the PHP site after Composer: %d %q", code, body)
	fmt.Println("ok: a PHP site deploys without Composer, then with it when composer.json arrives; it stays connected for the steps after")
}

// deployFinal runs after the panel updates and the rollback: the PHP site is still connected and
// still deploys a push by itself. It stays connected, so the support bundle is made with a deploy
// key on the server.
func deployFinal(c *client) error {
	s := findSite(c, phpDeployHost)
	st := getDeploy(c, s.ID)
	expect(st.Connected && st.Auto && st.CheckError == "" && len(st.Deploys) == 2, "Git deploy after the updates: %+v", st)
	third := gitRepo{"php"}.commit("After the updates", map[string]string{"version.txt": "php-v3"})
	d := waitAutoDeploy(c, s.ID, third)
	expect(d.State == "succeeded", "automatic deploy after the updates: %+v", d)
	code, body := appGetPath(phpDeployHost, "/ci.php", "ci-deploy-php php-v3 vendor")
	expect(code == 200, "the PHP site after the updates: %d %q", code, body)
	fmt.Println("ok: Git deploy stays connected through panel updates and still deploys a push by itself")
	return nil
}
