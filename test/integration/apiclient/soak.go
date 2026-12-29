package main

import (
	"fmt"
	"strings"
	"time"
)

// The soak test keeps a panel busy the way a real server is for its given length: visitors on two
// websites, both deploying from Git by themselves, website email and backups. Every round it
// records the panel's memory, open files and disk use, and at the end checks they stopped growing.
const (
	soakApp      = "soak-app.ci-test.example"
	soakPHP      = "soak-php.ci-test.example"
	soakRound    = 5 * time.Minute
	soakMailPage = `<?php echo mail($_GET['to'], 'Soak round', "Hello from the soak test.") ? 'queued' : 'refused';
`
)

type soakServer struct {
	app, php         site
	appRepo, phpRepo gitRepo
	plan             int64
}

func soak(c *client, minutes int, out string) error {
	s := soakSetup(c)
	end := time.Now().Add(time.Duration(minutes) * time.Minute)
	stop := soakVisitors()
	var samples []soakSample
	for round := 1; time.Now().Before(end); round++ {
		next := time.Now().Add(soakRound)
		soakRoundWork(c, s, round)
		samples = append(samples, sampleServer(round))
		writeSamples(out, samples)
		time.Sleep(time.Until(next))
	}
	stop()
	soakFinal(c, s)
	return judgeSamples(samples)
}

// soakSetup turns website email on and makes a Node.js app and a PHP site that deploy from Git by
// themselves, and a backup plan for both.
func soakSetup(c *client) soakServer {
	gitHost()
	runJob(c, "PUT", "/api/v1/mail", mailSettings(2587, "starttls", ciMailPass, ciMailFrom))
	s := soakServer{appRepo: gitRepo{"soak-app"}, phpRepo: gitRepo{"soak-php"}}
	s.appRepo.create()
	s.appRepo.commit("Version 0", merge(deployFiles, map[string]string{"version.txt": "soak-0"}))
	s.phpRepo.create()
	s.phpRepo.commit("Version 0", map[string]string{"ci.php": phpDeployPage, "ci-mail.php": soakMailPage, "version.txt": "soak-0"})

	s.app = createApp(c, soakApp, "node")
	runJob(c, "POST", "/api/v1/sites", map[string]any{"domain": soakPHP, "kind": "php", "php": nativePHP(getStack(c)), "www": "off", "aliases": []string{}})
	s.php = findSite(c, soakPHP)
	authorize(getDeploy(c, s.app.ID).PublicKey, getDeploy(c, s.php.ID).PublicKey)
	connect(c, s.app.ID, s.appRepo.ssh(), "main", true)
	connect(c, s.php.ID, s.phpRepo.ssh(), "main", true)

	dest, _ := soakRepository(c)
	var plan struct {
		ID int64 `json:"id"`
	}
	code, err := c.do("POST", "/api/v1/backups/plans", map[string]any{
		"name": "Soak", "destination_id": dest, "all_sites": true, "site_ids": []int64{}, "include_system": true,
		"frequency": "daily", "weekday": 0, "hour": 3, "keep_daily": 7, "keep_weekly": 4, "keep_monthly": 6, "enabled": true,
	}, &plan)
	expect(err == nil && code == 201, "backup plan: %d %v", code, err)
	s.plan = plan.ID
	fmt.Println("ok: soak server set up: a Node.js app and a PHP site deploying from Git by themselves, website email and a backup plan")
	return s
}

func soakRepository(c *client) (int64, string) {
	var created struct {
		Destination struct {
			ID int64 `json:"id"`
		} `json:"destination"`
		Password string `json:"password"`
	}
	code, err := c.do("POST", "/api/v1/backups/destinations", map[string]any{"name": "This server", "kind": "local", "path": "/var/backups/skpanel-soak"}, &created)
	expect(err == nil && code == 201, "backup destination: %d %v", code, err)
	return created.Destination.ID, created.Password
}

// soakRoundWork is one round: every round the PHP site sends email and someone opens the panel's
// pages; every 10 minutes the PHP site gets a push, every 20 the app; every 30 a backup runs.
func soakRoundWork(c *client, s soakServer, round int) {
	if round%6 == 0 {
		login(c) // as someone coming back: a new session now and then, the old one left to expire
	}
	for i := range 2 {
		to := fmt.Sprintf("soak-%d-%d@mail.example", round, i)
		code, body := appGetPath(soakPHP, "/ci-mail.php?to="+to, "queued")
		expect(code == 200 && body == "queued", "PHP mail() in round %d: %d %q", round, code, body)
	}
	for _, path := range []string{"/api/v1/system/info", "/api/v1/metrics?range=24h&series=mem.used_pct,cpu.used_pct,fs.used_pct:*", "/api/v1/sites", "/api/v1/mail/log", "/api/v1/backups", "/api/v1/audit?limit=50",
		fmt.Sprintf("/api/v1/sites/%d/deploy", s.app.ID), fmt.Sprintf("/api/v1/sites/%d/deploy", s.php.ID), fmt.Sprintf("/api/v1/sites/%d/stats?range=7d", s.php.ID)} {
		code, err := c.do("GET", path, nil, nil)
		expect(err == nil && code == 200, "GET %s in round %d: %d %v", path, round, code, err)
	}
	version := fmt.Sprintf("soak-%d", round)
	if round%2 == 0 {
		s.phpRepo.commit("PHP "+version, map[string]string{"version.txt": version})
	}
	if round%4 == 0 {
		s.appRepo.commit("App "+version, map[string]string{"version.txt": version})
	}
	if round%6 == 0 {
		j := runJob(c, "POST", fmt.Sprintf("/api/v1/backups/plans/%d/run", s.plan), nil)
		expect(strings.Contains(j.Log, "Snapshot "), "backup in round %d:\n%s", round, j.Log)
	}
}

// soakFinal checks that the last pushes were deployed, no deploy failed and every email went out.
func soakFinal(c *client, s soakServer) {
	for _, x := range []struct {
		site site
		repo gitRepo
	}{{s.app, s.appRepo}, {s.php, s.phpRepo}} {
		last := x.repo.git("rev-parse", "HEAD")
		d := waitAutoDeploy(c, x.site.ID, last)
		expect(d.State == "succeeded", "the last deploy of %s: %+v", x.site.Domain, d)
		for _, r := range getDeploy(c, x.site.ID).Deploys {
			expect(r.State == "succeeded", "a deploy of %s failed: %+v", x.site.Domain, r)
		}
	}
	l := waitMailLog(c, func(l mailLog) bool { return l.Day.Waiting == 0 })
	expect(l.Day.Failed == 0 && l.Day.Sent > 0, "website email during the soak: %+v", l.Day)
	fmt.Printf("ok: every push deployed by itself and every email went out (%d today)\n", l.Day.Sent)
}
