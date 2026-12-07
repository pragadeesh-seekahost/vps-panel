package main

import (
	"fmt"
	"io"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"
)

// loadTest creates n PHP sites at once, checks each is served, measures
// how fast the API answers with them in place, then deletes them all.
func loadTest(c *client, n int) error {
	var st stackStatus
	c.do("GET", "/api/v1/stack", nil, &st)
	php := nativePHP(st)
	domains := make([]string, n)
	for i := range n {
		domains[i] = fmt.Sprintf("load%02d.ci-test.example", i)
	}
	created := allAtOnce(c, domains, func(d string) (string, string, any) {
		return "POST", "/api/v1/sites", map[string]any{"domain": d, "kind": "php", "php": php, "www": "off"}
	})
	for _, d := range domains {
		expectServed(d)
	}
	sitesP95, infoP95, jobsP95 := apiP95(c, "/api/v1/sites"), apiP95(c, "/api/v1/system/info"), apiP95(c, "/api/v1/jobs")
	expect(sitesP95 < 500*time.Millisecond && infoP95 < 500*time.Millisecond && jobsP95 < 500*time.Millisecond,
		"slow API: sites p95 %s, system info p95 %s, jobs p95 %s", sitesP95, infoP95, jobsP95)
	deleted := allAtOnce(c, domains, func(d string) (string, string, any) {
		return "DELETE", fmt.Sprintf("/api/v1/sites/%d", findSite(c, d).ID), map[string]string{"confirm": d}
	})
	for _, d := range domains {
		expect(findSite(c, d).ID == 0, "%s still listed", d)
	}
	fmt.Printf("ok: %d sites created in %s and deleted in %s; API p95: sites %s, system info %s, jobs %s\n",
		n, created.Round(time.Second), deleted.Round(time.Second), sitesP95.Round(time.Millisecond), infoP95.Round(time.Millisecond), jobsP95.Round(time.Millisecond))
	return nil
}

// allAtOnce starts one job per domain without waiting, then waits for them
// all; it returns how long that took.
func allAtOnce(c *client, domains []string, request func(domain string) (method, path string, body any)) time.Duration {
	start := time.Now()
	var jobs []string
	for _, d := range domains {
		method, path, body := request(d)
		var r struct {
			Job job `json:"job"`
		}
		code, err := c.do(method, path, body, &r)
		expect(err == nil && code == 202, "%s %s: %d %v", method, d, code, err)
		jobs = append(jobs, r.Job.ID)
	}
	for _, id := range jobs {
		waitJob(c, id, 10*time.Minute)
	}
	return time.Since(start)
}

// expectServed checks the site answers through Nginx and PHP-FPM. Nginx's
// reload takes effect a moment after the job finishes, so a site gets a few
// seconds to answer.
func expectServed(domain string) {
	plain := &http.Client{Timeout: 20 * time.Second, Transport: &http.Transport{Proxy: nil}}
	var code int
	for range 20 {
		req, _ := http.NewRequest("GET", "http://127.0.0.1/", nil)
		req.Host = domain
		resp, err := plain.Do(req)
		expect(err == nil, "GET %s: %v", domain, err)
		b, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		code = resp.StatusCode
		if code == 200 && strings.Contains(string(b), "Your site is ready") {
			return
		}
		time.Sleep(250 * time.Millisecond)
	}
	expect(false, "%s answered %d", domain, code)
}

// apiP95 is the 95th percentile answer time of path with four browsers
// asking at once.
func apiP95(c *client, path string) time.Duration {
	var ds []time.Duration
	var mu sync.Mutex
	var wg sync.WaitGroup
	for range 4 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for range 25 {
				t := time.Now()
				code, err := c.do("GET", path, nil, &map[string]any{})
				expect(err == nil && code == 200, "GET %s: %d %v", path, code, err)
				mu.Lock()
				ds = append(ds, time.Since(t))
				mu.Unlock()
			}
		}()
	}
	wg.Wait()
	slices.Sort(ds)
	return ds[len(ds)*95/100]
}
