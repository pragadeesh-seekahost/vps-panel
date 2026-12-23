package main

import (
	"embed"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"
)

// Small apps built the way each framework's own guide starts a project. Each is deployed the way a
// customer would: files in ~/app, the panel's "Install dependencies" (npm install and build, or pip),
// the app's start command, variables and static folders set on the App page.
//
//go:embed all:frameworks
var frameworkApps embed.FS

func fwHost(name string) string { return name + ".fw.ci-test.example" }

// deployTree copies an embedded app into dir as the site's user.
func deployTree(slug, name, dir string) {
	err := fs.WalkDir(frameworkApps, "frameworks/"+name, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		rel := strings.TrimPrefix(p, "frameworks/"+name+"/")
		dst := filepath.Join(dir, rel)
		if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
			return err
		}
		b, err := frameworkApps.ReadFile(p)
		if err != nil {
			return err
		}
		return os.WriteFile(dst, b, 0o644)
	})
	expect(err == nil, "copy %s: %v", name, err)
	out, err := exec.Command("chown", "-R", "s_"+slug+":s_"+slug, dir).CombinedOutput()
	expect(err == nil, "chown %s: %s", dir, out)
}

type cronRun struct {
	Output   string `json:"output"`
	ExitCode int    `json:"exit_code"`
	TimedOut bool   `json:"timed_out"`
}

// runNow runs command as the site's user the way the Cron page's "Run now" does, and returns its output.
func runNow(c *client, siteID int64, command string) string {
	base := fmt.Sprintf("/api/v1/sites/%d/cron", siteID)
	var add struct{ ID int64 }
	code, err := c.do("POST", base, map[string]any{"label": "CI run now", "schedule": "0 3 * * *", "command": command, "enabled": false}, &add)
	expect(err == nil && code == 201, "add cron job: %d %v", code, err)
	defer func() {
		code, err := c.do("DELETE", fmt.Sprintf("%s/%d", base, add.ID), nil, nil)
		expect(err == nil && code == 204, "delete cron job: %d %v", code, err)
	}()
	// "Run now" waits up to five minutes for the command.
	long := *c
	h := *c.http
	h.Timeout = 6 * time.Minute
	long.http = &h
	var run cronRun
	code, err = long.do("POST", fmt.Sprintf("%s/%d/run", base, add.ID), nil, &run)
	expect(err == nil && code == 200, "run %q: %d %v", command, code, err)
	expect(run.ExitCode == 0 && !run.TimedOut, "%q exited with %d (timed out: %v):\n%s", command, run.ExitCode, run.TimedOut, run.Output)
	return run.Output
}

type fetched struct {
	code   int
	header http.Header
	body   string
}

func fetchURL(u string) fetched {
	resp, err := appHTTP.Get(u)
	if err != nil {
		return fetched{}
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	return fetched{resp.StatusCode, resp.Header, string(b)}
}

// waitURL waits for u to answer 200 with a body containing want.
func waitURL(u, want string) fetched {
	var f fetched
	for range 120 {
		if f = fetchURL(u); f.code == 200 && strings.Contains(f.body, want) {
			return f
		}
		time.Sleep(time.Second)
	}
	expect(false, "%s: %d, want %q in:\n%.2000s", u, f.code, want, f.body)
	return f
}

// staticFromNginx checks that Nginx itself sends the file (the app never sees the request)
// and that hidden files in the folder are refused.
func staticFromNginx(host, urlPath, want, hidden string) {
	f := waitURL("http://"+host+urlPath, want)
	expect(f.header.Get("X-Powered-By") == "", "%s%s came from the app (X-Powered-By: %s), not Nginx", host, urlPath, f.header.Get("X-Powered-By"))
	expect(strings.HasPrefix(f.header.Get("Server"), "nginx"), "%s%s: Server %q", host, urlPath, f.header.Get("Server"))
	if hidden != "" {
		h := fetchURL("http://" + host + hidden)
		expect(h.code == 403 || h.code == 404, "%s%s (a hidden file) answered %d", host, hidden, h.code)
	}
}

// firstFile returns the name of one file in dir matching pattern.
func firstFile(dir, pattern string) string {
	m, _ := filepath.Glob(filepath.Join(dir, pattern))
	expect(len(m) > 0, "no %s in %s", pattern, dir)
	return filepath.Base(m[0])
}

func appDir(s site) string { return "/home/s_" + s.Slug + "/app" }

func deployApp(c *client, kind, name string, settings map[string]any) (site, job) {
	s := createAppOn(c, fwHost(name), kind, settings["version"].(string))
	deployTree(s.Slug, name, appDir(s))
	updateApp(c, s.ID, settings)
	j := runJob(c, "POST", fmt.Sprintf("/api/v1/sites/%d/app/deps", s.ID), nil)
	return s, j
}

// fwPlan says which Node.js, Python and PHP versions each app runs on. The default mixes them and
// moves Express and Laravel to another version on the way; FW_NODE, FW_PYTHON and FW_PHP put every
// app of that kind on one version, so that CI can run each app on each version.
type fwPlan struct {
	expressFrom, expressTo, next, nuxt, nest string
	fastAPI, django                          string
	phpFrom, phpTo                           string
}

var fw = fwPlan{"22", "24", "22", "24", "26", "3.14", "3.13", "8.3", "8.4"}

func planFromEnv(codename string) fwPlan {
	p := fw
	// The version an app moves to: the next newer one, or the one before the newest.
	other := func(v string, all ...string) string {
		i := slices.Index(all, v)
		expect(i >= 0, "unknown version %s, choose %v", v, all)
		if i == len(all)-1 {
			return all[i-1]
		}
		return all[i+1]
	}
	if v := os.Getenv("FW_NODE"); v != "" {
		p.expressFrom, p.expressTo, p.next, p.nuxt, p.nest = v, other(v, "22", "24", "26"), v, v, v
	}
	if v := os.Getenv("FW_PYTHON"); v != "" {
		p.fastAPI, p.django = v, v
	}
	// Laravel needs PHP 8.2 or newer, from what this Ubuntu release offers.
	var php []string
	for _, v := range phpOffered(codename) {
		if v >= "8.2" {
			php = append(php, v)
		}
	}
	v := os.Getenv("FW_PHP")
	if v == "" {
		v = p.phpFrom
		if !slices.Contains(php, v) {
			v = php[len(php)-1]
		}
	}
	// Composer installs packages for the PHP they were installed with, so a PHP project only
	// moves up; on the newest PHP, the move keeps it.
	i := slices.Index(php, v)
	expect(i >= 0, "PHP %s is not offered on %s, choose %v", v, codename, php)
	p.phpFrom, p.phpTo = v, php[min(i+1, len(php)-1)]
	return p
}

func frameworks(c *client) error {
	fw = planFromEnv(getStack(c).Stack.Codename)
	fmt.Printf("versions: %+v\n", fw)
	express(c)
	nextJS(c)
	nuxt(c)
	nest(c)
	fastAPI(c)
	pgInstall(c)
	django(c, "mysql")
	django(c, "postgresql")
	laravel(c)
	fmt.Printf("ok: Express, Next.js, Nuxt, NestJS, FastAPI, Django (MariaDB and PostgreSQL) and Laravel (MariaDB and PostgreSQL) run over HTTP and HTTPS, built and served the way their guides say (%+v)\n", fw)
	return nil
}

func express(c *client) {
	host := fwHost("express")
	s, j := deployApp(c, "node", "express", map[string]any{
		"version": fw.expressFrom, "command": "npm start", "memory_mb": 256, "env": map[string]string{"GREETING": "hi-express"},
		"static": []map[string]string{{"path": "/assets/", "folder": "public"}},
	})
	expect(strings.Contains(j.Log, "added "), "npm install output missing:\n%s", j.Log)
	waitURL("http://"+host+"/", "ci-express hi-express v"+fw.expressFrom+".")
	waitURL("http://"+host+"/api/sum?a=2&b=40", `{"sum":42}`)
	staticFromNginx(host, "/assets/logo.txt", "ci-static-express", "/assets/.secret")

	updateApp(c, s.ID, map[string]any{"version": fw.expressTo, "command": "npm start", "memory_mb": 256, "env": map[string]string{"GREETING": "hi-express"}})
	waitURL("http://"+host+"/", "ci-express hi-express v"+fw.expressTo+".")
	staticFromNginx(host, "/assets/logo.txt", "ci-static-express", "")
	termRun(c, fmt.Sprintf("/api/v1/sites/%d/terminal", s.ID), "node -v; cd app && npm ls express", "v"+fw.expressTo+".", "express@5.")

	siteSSL(c, host)
	waitURL("https://"+host+"/", "proto=https")
	staticFromNginx(host, "/assets/logo.txt", "ci-static-express", "")
	fmt.Printf("ok: Express: npm start, Node.js %s -> %s, Nginx sends public/ at /assets/, HTTPS\n", fw.expressFrom, fw.expressTo)
}

func nextJS(c *client) {
	host := fwHost("next")
	env := map[string]string{"GREETING": "hi-next", "NEXT_PUBLIC_BUILT_WITH": "panel-var"}
	s, j := deployApp(c, "node", "next", map[string]any{
		"version": fw.next, "command": "npm start -- -H 127.0.0.1 -p $PORT", "memory_mb": 512, "env": env,
		"static": []map[string]string{{"path": "/_next/static/", "folder": ".next/static"}},
	})
	expect(strings.Contains(j.Log, "next build") && strings.Contains(j.Log, "Compiled successfully"), "the build did not run:\n%s", j.Log)
	page := waitURL("http://"+host+"/", "ci-next built=panel-var")
	expect(page.header.Get("X-Powered-By") == "Next.js", "the page did not come from Next.js: %v", page.header)
	waitURL("http://"+host+"/api/hello", `"greeting":"hi-next"`)
	chunk := firstFile(appDir(s)+"/.next/static/chunks", "*.js")
	expect(strings.Contains(page.body, "/_next/static/"), "the page does not load its scripts from /_next/static/")
	staticFromNginx(host, "/_next/static/chunks/"+chunk, "", "")

	siteSSL(c, host)
	waitURL("https://"+host+"/", "ci-next built=panel-var")
	fmt.Println("ok: Next.js on Node.js " + fw.next + ": built by the panel with its NEXT_PUBLIC_ variable, server routes read the app's variables, Nginx sends /_next/static/, HTTPS")
}

func nuxt(c *client) {
	host := fwHost("nuxt")
	s, j := deployApp(c, "node", "nuxt", map[string]any{
		"version": fw.nuxt, "command": "node .output/server/index.mjs", "memory_mb": 512,
		"env":    map[string]string{"NUXT_GREETING": "hi-nuxt"},
		"static": []map[string]string{{"path": "/_nuxt/", "folder": ".output/public/_nuxt"}},
	})
	expect(strings.Contains(j.Log, "nuxt build"), "the build did not run:\n%s", j.Log)
	page := waitURL("http://"+host+"/", "ci-nuxt hi-nuxt")
	waitURL("http://"+host+"/api/hello", `"greeting":"hi-nuxt"`)
	asset := firstFile(appDir(s)+"/.output/public/_nuxt", "*.js")
	expect(strings.Contains(page.body, "/_nuxt/"), "the page does not load its scripts from /_nuxt/")
	staticFromNginx(host, "/_nuxt/"+asset, "", "")
	out, _ := exec.Command("ss", "-Hltn", fmt.Sprintf("sport = :%d", appPort(s))).Output()
	expect(strings.Contains(string(out), "127.0.0.1:"), "Nuxt listens beyond this server: %s", out)

	siteSSL(c, host)
	waitURL("https://"+host+"/", "ci-nuxt hi-nuxt")
	fmt.Println("ok: Nuxt on Node.js " + fw.nuxt + ": built by the panel, runtime config from the app's variables, Nginx sends /_nuxt/, HTTPS")
}

func nest(c *client) {
	host := fwHost("nest")
	_, j := deployApp(c, "node", "nest", map[string]any{
		"version": fw.nest, "command": "npm start", "memory_mb": 256, "env": map[string]string{"GREETING": "hi-nest"},
	})
	expect(strings.Contains(j.Log, "tsc -p tsconfig.json"), "the TypeScript build did not run:\n%s", j.Log)
	waitURL("http://"+host+"/", "ci-nest hi-nest v"+fw.nest+".")
	waitURL("http://"+host+"/sum?a=40&b=2", `{"sum":42}`)
	siteSSL(c, host)
	waitURL("https://"+host+"/", "ci-nest hi-nest")
	fmt.Println("ok: NestJS on Node.js " + fw.nest + ": TypeScript built by the panel, HTTPS")
}

func fastAPI(c *client) {
	host := fwHost("fastapi")
	s, j := deployApp(c, "python", "fastapi", map[string]any{
		"version": fw.fastAPI, "command": "uvicorn main:app --host 127.0.0.1 --port $PORT --proxy-headers", "memory_mb": 256,
		"env": map[string]string{"GREETING": "hi-fastapi"},
	})
	expect(strings.Contains(j.Log, "Successfully installed") && strings.Contains(j.Log, "fastapi"), "pip output:\n%s", j.Log)
	waitURL("http://"+host+"/", `"greeting":"hi-fastapi"`)
	got := wsHello("ws://" + host + "/ws")
	expect(got == "ws-fastapi http", "websocket over HTTP: %q", got)
	termRun(c, fmt.Sprintf("/api/v1/sites/%d/terminal", s.ID), "python --version; python -c 'import fastapi; print(\"fastapi\", fastapi.__version__)'", "Python "+fw.fastAPI+".", "fastapi 0.")

	siteSSL(c, host)
	waitURL("https://"+host+"/", `"proto":"https"`)
	got = wsHello("wss://" + host + "/ws")
	expect(got == "ws-fastapi https", "websocket over HTTPS: %q", got)
	fmt.Println("ok: FastAPI on Python " + fw.fastAPI + ": uvicorn, WebSockets, HTTPS")
}

type dbLogin struct{ engine, name, user, password string }

func siteDatabase(c *client, s site, engine, name string) dbLogin {
	if engine == "postgresql" {
		r := pgCreate(c, s.ID, name)
		return dbLogin{engine, r.Name, r.User, r.Password}
	}
	var r pgCreated
	code, err := c.do("POST", fmt.Sprintf("/api/v1/sites/%d/databases", s.ID), map[string]string{"name": name, "user": name}, &r)
	expect(err == nil && code == 201 && r.Password != "", "create MariaDB database %s: %d %v", name, code, err)
	return dbLogin{engine, r.Name, r.User, r.Password}
}

// The database login goes in the app's .env file, as Django's and Laravel's guides do, so that
// manage.py and artisan (run from the terminal or cron) read it as well as the running app.
func writeEnvFile(s site, p string, lines map[string]string, drop *regexp.Regexp) {
	var keep []string
	for _, l := range strings.Split(readFile(p), "\n") {
		if drop == nil || !drop.MatchString(l) {
			keep = append(keep, l)
		}
	}
	for k, v := range lines {
		keep = append(keep, k+"="+v)
	}
	writeAs(s.Slug, p, strings.Join(keep, "\n")+"\n")
	expect(os.Chmod(p, 0o600) == nil, "chmod %s", p)
}

func django(c *client, engine string) {
	name := "django-" + map[string]string{"mysql": "maria", "postgresql": "pg"}[engine]
	host := fwHost(name)
	greeting := "hi-" + name
	s := createAppOn(c, host, "python", fw.django)
	dir := appDir(s)
	deployTree(s.Slug, "django", dir)
	db := siteDatabase(c, s, engine, "notes")
	writeEnvFile(s, dir+"/.env", map[string]string{
		"DJANGO_SECRET_KEY": "ci-" + db.password + db.password, "DJANGO_ALLOWED_HOSTS": host,
		"DB_ENGINE": engine, "DB_NAME": db.name, "DB_USER": db.user, "DB_PASSWORD": db.password, "DB_HOST": "127.0.0.1",
	}, nil)
	updateApp(c, s.ID, map[string]any{
		"version": fw.django, "command": "gunicorn -w 2 -b 127.0.0.1:$PORT ciproject.wsgi:application", "memory_mb": 256,
		"env":    map[string]string{"GREETING": greeting},
		"static": []map[string]string{{"path": "/static/", "folder": "staticfiles"}},
	})
	j := runJob(c, "POST", fmt.Sprintf("/api/v1/sites/%d/app/deps", s.ID), nil)
	expect(strings.Contains(j.Log, "Successfully installed") && strings.Contains(j.Log, "Django"), "pip output:\n%s", j.Log)
	out := runNow(c, s.ID, "cd ~/app && python manage.py migrate --noinput && python manage.py collectstatic --noinput")
	expect(strings.Contains(out, "Applying notes.0001_initial... OK") && strings.Contains(out, "static files copied"), "migrate and collectstatic:\n%s", out)

	vendor := map[string]string{"mysql": "mysql", "postgresql": "postgresql"}[engine]
	waitURL("http://"+host+"/", fmt.Sprintf("ci-django %s db=%s notes=0 https=False", greeting, vendor))
	add := func(scheme string) string {
		resp, err := appHTTP.PostForm(scheme+"://"+host+"/add/", url.Values{"body": {"from CI"}})
		expect(err == nil, "add a note: %v", err)
		defer resp.Body.Close()
		b, _ := io.ReadAll(resp.Body)
		expect(resp.StatusCode == 200, "add a note: %d %s", resp.StatusCode, b)
		return string(b)
	}
	expect(add("http") == "added notes=1", "the note was not saved")
	staticFromNginx(host, "/static/admin/css/base.css", "", "")
	waitURL("http://"+host+"/admin/login/", "Django")

	siteSSL(c, host)
	waitURL("https://"+host+"/", fmt.Sprintf("db=%s notes=1 https=True", vendor))
	waitURL("https://"+host+"/static/admin/css/base.css", "")
	expect(add("https") == "added notes=2", "the note was not saved over HTTPS")
	if engine == "postgresql" {
		djangoBackupRestore(c, s, host, db.name)
	}
	fmt.Printf("ok: Django on %s: pip, migrate and collectstatic from Run now, gunicorn, Nginx sends /static/, admin, HTTPS\n", engine)
}

// A backup holds the app and its PostgreSQL database; restoring brings back both.
func djangoBackupRestore(c *client, s site, host, dbName string) {
	var created struct {
		Destination struct {
			ID int64 `json:"id"`
		} `json:"destination"`
	}
	code, err := c.do("POST", "/api/v1/backups/destinations", map[string]any{"name": "This server", "kind": "local", "path": "/var/backups/skpanel-fw"}, &created)
	expect(err == nil && code == 201, "backup destination: %d %v", code, err)
	dest := created.Destination.ID
	var plan struct {
		ID int64 `json:"id"`
	}
	code, err = c.do("POST", "/api/v1/backups/plans", map[string]any{
		"name": "Django", "destination_id": dest, "all_sites": false, "site_ids": []int64{s.ID}, "include_system": false,
		"frequency": "daily", "weekday": 0, "hour": 4, "keep_daily": 7, "keep_weekly": 4, "keep_monthly": 6, "enabled": true,
	}, &plan)
	expect(err == nil && code == 201, "plan: %d %v", code, err)
	runJob(c, "POST", fmt.Sprintf("/api/v1/backups/plans/%d/run", plan.ID), nil)
	snap := newestSiteSnapshot(c, dest, s.ID)
	expect(snap != "", "no snapshot of %s", host)

	resp, err := appHTTP.PostForm("https://"+host+"/add/", url.Values{"body": {"after the backup"}})
	expect(err == nil && resp.StatusCode == 200, "add a note after the backup: %v", err)
	resp.Body.Close()
	expect(os.RemoveAll(appDir(s)+"/.venv") == nil, "remove the virtual environment")
	appControl(c, s.ID, "restart")

	runJob(c, "POST", fmt.Sprintf("/api/v1/sites/%d/backups/restore", s.ID), map[string]any{
		"destination_id": dest, "snapshot": snap, "files": true, "paths": []string{}, "dbs": []string{"pg:" + dbName},
	})
	waitURL("https://"+host+"/", "notes=2 https=True")
	fmt.Println("ok: Django: a backup brings back the app, its packages and its PostgreSQL database")
}

func laravel(c *client) {
	host := fwHost("laravel")
	runJob(c, "POST", "/api/v1/stack/install", map[string]any{"nginx": false, "mariadb": false, "php": []string{fw.phpFrom, fw.phpTo}})
	var r struct {
		Job job `json:"job"`
	}
	code, err := c.do("POST", "/api/v1/sites", map[string]any{"domain": host, "kind": "php", "php": fw.phpFrom, "www": "off", "aliases": []string{}}, &r)
	expect(err == nil && code == 202, "create %s: %d %v", host, code, err)
	waitJob(c, r.Job.ID, 15*time.Minute)
	s := findSite(c, host)
	terminal := fmt.Sprintf("/api/v1/sites/%d/terminal", s.ID)
	termRun(c, terminal, "php -r 'echo \"php=\", PHP_VERSION, PHP_EOL;'; composer --version --no-ansi", "php="+fw.phpFrom+".", "Composer version 2.")

	out := runNow(c, s.ID, "rm -f index.html && composer create-project --no-interaction --no-progress --prefer-dist laravel/laravel .")
	expect(strings.Contains(out, "Application key set successfully"), "composer create-project:\n%s", out)
	root := sitePublic(s)
	expect(owner(root+"/artisan") == "s_"+s.Slug, "the project belongs to %s", owner(root+"/artisan"))
	setWebFolder(c, s, "public")
	f := waitURL("http://"+host+"/", "Laravel")
	expect(f.header.Get("Set-Cookie") != "", "no session cookie: Laravel did not answer")
	for _, p := range []string{"/.env", "/../.env", "/composer.json", "/storage/logs/laravel.log"} {
		got := fetchURL("http://" + host + p)
		expect(got.code == 404 || got.code == 403 || got.code == 400, "%s is served: %d", p, got.code)
	}

	route := "\nRoute::get('/ci', fn () => 'ci-laravel '.\\Illuminate\\Support\\Facades\\DB::connection()->getDriverName().' users='.\\Illuminate\\Support\\Facades\\DB::table('users')->count().' php='.PHP_VERSION.' db='.\\Illuminate\\Support\\Facades\\DB::connection()->getDatabaseName());\n"
	appendAs(s, root+"/routes/web.php", route)
	appendAs(s, root+"/routes/console.php", "\nIlluminate\\Support\\Facades\\Schedule::call(fn () => file_put_contents(storage_path('ci-schedule.txt'), PHP_VERSION));\n")

	dbLines := regexp.MustCompile(`^#?\s*DB_`)
	for _, engine := range []string{"mysql", "pgsql"} {
		db := siteDatabase(c, s, map[string]string{"mysql": "mysql", "pgsql": "postgresql"}[engine], "app"+engine)
		port := map[string]string{"mysql": "3306", "pgsql": "5432"}[engine]
		writeEnvFile(s, root+"/.env", map[string]string{
			"DB_CONNECTION": engine, "DB_HOST": "127.0.0.1", "DB_PORT": port, "DB_DATABASE": db.name, "DB_USERNAME": db.user, "DB_PASSWORD": db.password,
		}, dbLines)
		setEnvValue(s, root+"/.env", "APP_ENV", "production")
		setEnvValue(s, root+"/.env", "APP_DEBUG", "false")
		out = runNow(c, s.ID, "php artisan config:clear && php artisan migrate --force && php artisan optimize")
		expect(strings.Contains(out, "create_users_table") && strings.Contains(out, "DONE"), "migrate on %s:\n%s", engine, out)
		waitURL("http://"+host+"/ci", fmt.Sprintf("ci-laravel %s users=0 php=%s.", engine, fw.phpFrom))
	}

	expect(os.MkdirAll(root+"/app/Jobs", 0o755) == nil, "mkdir app/Jobs")
	run("chown", "s_"+s.Slug+":s_"+s.Slug, root+"/app/Jobs")
	writeAs(s.Slug, root+"/app/Jobs/CiJob.php", laravelJob)
	out = runNow(c, s.ID, `php artisan tinker --execute='App\Jobs\CiJob::dispatch();' && php artisan queue:work --stop-when-empty`)
	expect(strings.Contains(readFile(root+"/storage/ci-queue.txt"), "queued "+fw.phpFrom+"."), "the queued job did not run:\n%s", out)

	// The scheduler line from Laravel's guide, run by real cron: the site's PHP, not the server's default.
	var add struct{ ID int64 }
	code, err = c.do("POST", fmt.Sprintf("/api/v1/sites/%d/cron", s.ID), map[string]any{
		"label": "Laravel scheduler", "schedule": "* * * * *", "command": "cd ~/public && php artisan schedule:run >> /dev/null 2>&1", "enabled": true,
	}, &add)
	expect(err == nil && code == 201, "add the scheduler: %d %v", code, err)
	waitFor("the Laravel scheduler to run from cron", 3*time.Minute, func() bool {
		return strings.HasPrefix(readFile(root+"/storage/ci-schedule.txt"), fw.phpFrom+".")
	})

	siteSSL(c, host)
	waitURL("https://"+host+"/ci", "ci-laravel pgsql users=0 php="+fw.phpFrom+".")

	s = findSite(c, host)
	runJob(c, "PUT", fmt.Sprintf("/api/v1/sites/%d", s.ID), map[string]any{
		"php": fw.phpTo, "www": s.WWW, "aliases": s.Aliases, "force_https": s.ForceHTTPS,
	})
	waitURL("https://"+host+"/ci", "ci-laravel pgsql users=0 php="+fw.phpTo+".")
	expect(os.Remove(root+"/storage/ci-schedule.txt") == nil, "remove the scheduler's file")
	waitFor("the scheduler to use PHP "+fw.phpTo, 3*time.Minute, func() bool {
		return strings.HasPrefix(readFile(root+"/storage/ci-schedule.txt"), fw.phpTo+".")
	})
	termRun(c, terminal, "cd public && php artisan --version", "Laravel Framework")
	laravelStaging(c, s, dbLines)
	fmt.Printf("ok: Laravel: composer create-project from Run now, web folder public, MariaDB then PostgreSQL, migrations, queue, scheduler from cron on the site's PHP, PHP %s -> %s, HTTPS\n", fw.phpFrom, fw.phpTo)
}

const laravelJob = `<?php

namespace App\Jobs;

use Illuminate\Contracts\Queue\ShouldQueue;
use Illuminate\Foundation\Queue\Queueable;

class CiJob implements ShouldQueue
{
    use Queueable;

    public function handle(): void
    {
        file_put_contents(storage_path('ci-queue.txt'), 'queued '.PHP_VERSION);
    }
}
`

// A staging copy of a Laravel site, set up as the copy's job log says: the copy keeps the web
// folder and PHP version, gets copies of the databases, and its .env is pointed at them.
func laravelStaging(c *client, live site, dbLines *regexp.Regexp) {
	host := "staging." + live.Domain
	var started struct {
		Job  job  `json:"job"`
		Site site `json:"site"`
	}
	code, err := c.do("POST", fmt.Sprintf("/api/v1/sites/%d/staging", live.ID), map[string]string{}, &started)
	expect(err == nil && code == 202 && started.Site.Domain == host, "create staging: %d %v %+v", code, err, started.Site)
	j := waitJob(c, started.Job.ID, 15*time.Minute)
	expect(strings.Contains(j.Log, "still names the live site's databases"), "the copy's job does not say to change its database settings:\n%s", j.Log)
	stg := findSite(c, host)
	expect(stg.State == "active" && stg.PHP == fw.phpTo, "staging site: %+v", stg)

	var list struct {
		DBs []struct {
			Name string `json:"name"`
		} `json:"dbs"`
	}
	code, err = c.do("GET", fmt.Sprintf("/api/v1/sites/%d/databases?engine=postgres", stg.ID), nil, &list)
	expect(err == nil && code == 200 && len(list.DBs) == 1, "the copy's PostgreSQL databases: %d %v %+v", code, err, list)
	copied := list.DBs[0].Name
	var user struct{ Name, Password string }
	code, err = c.do("POST", fmt.Sprintf("/api/v1/sites/%d/database-users?engine=postgres", stg.ID), map[string]any{"name": "app", "dbs": []string{copied}}, &user)
	expect(err == nil && code == 200 && user.Password != "", "a user for the copy: %d %v", code, err)

	root := sitePublic(stg)
	expect(owner(root+"/artisan") == "s_"+stg.Slug, "the copy's files belong to %s", owner(root+"/artisan"))
	writeEnvFile(stg, root+"/.env", map[string]string{
		"DB_CONNECTION": "pgsql", "DB_HOST": "127.0.0.1", "DB_PORT": "5432", "DB_DATABASE": copied, "DB_USERNAME": user.Name, "DB_PASSWORD": user.Password,
	}, dbLines)
	setEnvValue(stg, root+"/.env", "APP_URL", "http://"+host)
	out := runNow(c, stg.ID, "php artisan config:clear && php artisan optimize")
	expect(strings.Contains(out, "DONE"), "optimize on the copy:\n%s", out)
	f := waitURL("http://"+host+"/ci", "ci-laravel pgsql users=0 php="+fw.phpTo+".")
	expect(strings.HasSuffix(f.body, " db="+copied), "the copy does not use its own database: %q", f.body)
	got := fetchURL("http://" + host + "/.env")
	expect(got.code == 404 || got.code == 403, "the copy's .env is served: %d", got.code)
	waitURL("https://"+live.Domain+"/ci", "db="+strings.Replace(copied, stg.Slug, live.Slug, 1))
	fmt.Println("ok: Laravel staging copy: web folder, PHP version and databases copied; pointed at its own database")
}

func setWebFolder(c *client, s site, folder string) {
	s = findSite(c, s.Domain)
	runJob(c, "PUT", fmt.Sprintf("/api/v1/sites/%d", s.ID), map[string]any{
		"php": s.PHP, "www": s.WWW, "aliases": s.Aliases, "force_https": s.ForceHTTPS, "web_folder": folder,
	})
}

func appendAs(s site, p, text string) {
	writeAs(s.Slug, p, readFile(p)+text)
}

func setEnvValue(s site, p, key, value string) {
	re := regexp.MustCompile(`(?m)^` + regexp.QuoteMeta(key) + `=.*$`)
	body := readFile(p)
	expect(re.MatchString(body), "%s has no %s", p, key)
	writeAs(s.Slug, p, re.ReplaceAllString(body, key+"="+value))
	expect(os.Chmod(p, 0o600) == nil, "chmod %s", p)
}

// Deleting a site removes its app service, files and databases (MariaDB and PostgreSQL).
func deleteFrameworkSites(c *client) error {
	for _, name := range []string{"express", "next", "nuxt", "nest", "fastapi", "django-maria", "django-pg", "staging.laravel", "laravel"} {
		host := fwHost(name)
		s := findSite(c, host)
		expect(s.ID != 0, "%s not found", host)
		runJob(c, "DELETE", fmt.Sprintf("/api/v1/sites/%d", s.ID), map[string]string{"confirm": host})
		for _, p := range []string{"/home/s_" + s.Slug, "/etc/skpanel-apps/" + s.Slug + ".env", "/etc/systemd/system/skp-app-" + s.Slug + ".service"} {
			expect(!fileExists(p), "%s: %s left behind", host, p)
		}
		expect(systemctlOut("is-active", "skp-app-"+s.Slug+".service") != "active", "%s: app still running", host)
		expect(mariadb("information_schema", fmt.Sprintf(`SELECT COUNT(*) FROM SCHEMATA WHERE SCHEMA_NAME LIKE '%s\_%%'`, s.Slug)) == "0", "%s: MariaDB databases left behind", host)
		expect(psqlRoot("postgres", fmt.Sprintf(`SELECT count(*) FROM pg_database WHERE datname LIKE '%s\_%%'`, s.Slug)) == "0", "%s: PostgreSQL databases left behind", host)
	}
	fmt.Println("ok: deleting the framework sites removes their apps, files and databases")
	return nil
}
