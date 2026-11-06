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
	start := time.Now()
	var jobs []string
	for i := range n {
		domains[i] = fmt.Sprintf("load%02d.ci-test.example", i)
		var r struct {
			Job job `json:"job"`
		}
		code, err := c.do("POST", "/api/v1/sites", map[string]any{"domain": domains[i], "kind": "php", "php": php, "www": "off"}, &r)
		expect(err == nil && code == 202, "create %s: %d %v", domains[i], code, err)
		jobs = append(jobs, r.Job.ID)
	}
	for _, id := range jobs {
		waitJob(c, id, 10*time.Minute)
	}
	created := time.Since(start)

	// Every site answers through Nginx and PHP-FPM.
	plain := &http.Client{Timeout: 20 * time.Second, Transport: &http.Transport{Proxy: nil}}
	// Nginx's reload takes effect a moment after the job finishes, so a
	// site gets a few seconds to answer.
	for _, d := range domains {
		var code int
		for try := 0; try < 20; try++ {
			req, _ := http.NewRequest("GET", "http://127.0.0.1/", nil)
			req.Host = d
			resp, err := plain.Do(req)
			expect(err == nil, "GET %s: %v", d, err)
			b, _ := io.ReadAll(resp.Body)
			resp.Body.Close()
			code = resp.StatusCode
			if code == 200 && strings.Contains(string(b), "Your site is ready") {
				break
			}
			time.Sleep(250 * time.Millisecond)
		}
		expect(code == 200, "%s answered %d", d, code)
	}

	// The panel stays quick with many sites.
	p95 := func(path string) time.Duration {
		var ds []time.Duration
		var mu sync.Mutex
		var wg sync.WaitGroup
		for range 4 { // four browsers at once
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
	sitesP95, infoP95, jobsP95 := p95("/api/v1/sites"), p95("/api/v1/system/info"), p95("/api/v1/jobs")
	expect(sitesP95 < 500*time.Millisecond && infoP95 < 500*time.Millisecond && jobsP95 < 500*time.Millisecond,
		"slow API: sites p95 %s, system info p95 %s, jobs p95 %s", sitesP95, infoP95, jobsP95)

	start = time.Now()
	jobs = jobs[:0]
	for _, d := range domains {
		s := findSite(c, d)
		var r struct {
			Job job `json:"job"`
		}
		code, err := c.do("DELETE", fmt.Sprintf("/api/v1/sites/%d", s.ID), map[string]string{"confirm": d}, &r)
		expect(err == nil && code == 202, "delete %s: %d %v", d, code, err)
		jobs = append(jobs, r.Job.ID)
	}
	for _, id := range jobs {
		waitJob(c, id, 10*time.Minute)
	}
	for _, d := range domains {
		expect(findSite(c, d).ID == 0, "%s still listed", d)
	}
	fmt.Printf("ok: %d sites created in %s and deleted in %s; API p95: sites %s, system info %s, jobs %s\n",
		n, created.Round(time.Second), time.Since(start).Round(time.Second), sitesP95.Round(time.Millisecond), infoP95.Round(time.Millisecond), jobsP95.Round(time.Millisecond))
	return nil
}
