package main

import (
	"crypto/tls"
	"fmt"
	"net/http"
	"strings"
	"time"
)

type statsReport struct {
	Totals struct {
		Visitors  int64 `json:"visitors"`
		PageViews int64 `json:"page_views"`
		Requests  int64 `json:"requests"`
		Bots      int64 `json:"bots"`
		S4xx      int64 `json:"s4xx"`
	} `json:"totals"`
	Series []struct {
		Label     string `json:"label"`
		PageViews int64  `json:"page_views"`
	} `json:"series"`
	Top map[string][]struct {
		Key   string `json:"key"`
		Count int64  `json:"count"`
	} `json:"top"`
	Geo         bool   `json:"geo"`
	CollectedAt string `json:"collected_at"`
	Since       string `json:"since"`
	WeekAgo     *struct {
		Now  int64 `json:"now"`
		Then int64 `json:"then"`
	} `json:"week_ago"`
}

func getStats(c *client, id int64, rng string) statsReport {
	var r statsReport
	code, err := c.do("GET", fmt.Sprintf("/api/v1/sites/%d/stats?range=%s", id, rng), nil, &r)
	expect(err == nil && code == 200, "stats %s: %d %v", rng, code, err)
	return r
}

func visit(host, path, ua, ref string) int {
	cl := &http.Client{Timeout: 30 * time.Second, Transport: &http.Transport{TLSClientConfig: &tls.Config{InsecureSkipVerify: true}, Proxy: nil}} //nolint:gosec // local test CA
	req, _ := http.NewRequest("GET", "https://"+host+path, nil)
	req.Header.Set("User-Agent", ua)
	if ref != "" {
		req.Header.Set("Referer", ref)
	}
	resp, err := cl.Do(req)
	expect(err == nil, "GET https://%s%s: %v", host, path, err)
	resp.Body.Close()
	return resp.StatusCode
}

func topHas(r statsReport, kind, key string) bool {
	for _, e := range r.Top[kind] {
		if e.Key == key {
			return true
		}
	}
	return false
}

func visitorStats(c *client, domain string) error {
	s := findSite(c, domain)
	expect(s.ID != 0, "site %s not found", domain)
	before := getStats(c, s.ID, "today")

	ua := fmt.Sprintf("Mozilla/5.0 (X11; Linux x86_64) CI-visitor-%d Firefox/140.0", time.Now().UnixNano())
	for range 3 {
		code := visit(domain, "/", ua, "https://ci-referrer.example.net/post")
		expect(code == 200, "home page: %d", code)
	}
	missing := fmt.Sprintf("/ci-stats-missing-%d.html", time.Now().Unix())
	expect(visit(domain, missing, ua, "") == 404, "the missing page was found")
	expect(visit(domain, "/", "Mozilla/5.0 (compatible; Googlebot/2.1; +http://www.google.com/bot.html)", "") == 200, "home page for a bot")

	after := getStats(c, s.ID, "today")
	expect(after.CollectedAt != "" && after.Since != "", "the log was not read: %+v", after)
	expect(after.Totals.PageViews-before.Totals.PageViews == 3, "page views went from %d to %d, want 3 more", before.Totals.PageViews, after.Totals.PageViews)
	expect(after.Totals.Visitors-before.Totals.Visitors == 1, "visitors went from %d to %d, want 1 more", before.Totals.Visitors, after.Totals.Visitors)
	expect(after.Totals.Bots > before.Totals.Bots, "the search engine was not counted as a bot")
	expect(after.Totals.S4xx > before.Totals.S4xx, "the missing page was not counted")
	expect(after.Totals.Requests-before.Totals.Requests >= 5, "requests: %d then %d", before.Totals.Requests, after.Totals.Requests)
	expect(topHas(after, "referrers", "ci-referrer.example.net"), "the referrer is missing: %+v", after.Top["referrers"])
	expect(topHas(after, "not_found", missing), "the missing page is not listed: %+v", after.Top["not_found"])
	expect(topHas(after, "pages", "/"), "the home page is not a top page: %+v", after.Top["pages"])
	expect(len(after.Series) == time.Now().Hour()+1, "today's chart has %d hours", len(after.Series))

	// Hour by hour a visitor counts once per hour, so today's hours add up to at least the day's
	// visitors; this server was not there a week ago.
	expect(after.WeekAgo != nil && after.WeekAgo.Now >= after.Totals.Visitors && after.WeekAgo.Now > 0 && after.WeekAgo.Then == 0,
		"week-ago comparison %+v for %d visitors today", after.WeekAgo, after.Totals.Visitors)
	var list struct {
		Visitors map[string]int64 `json:"visitors"`
	}
	code, err := c.do("GET", "/api/v1/sites", nil, &list)
	expect(err == nil && code == 200, "sites: %d %v", code, err)
	expect(list.Visitors[fmt.Sprint(s.ID)] == after.Totals.Visitors, "site list says %d visitors today, stats %d", list.Visitors[fmt.Sprint(s.ID)], after.Totals.Visitors)

	again := getStats(c, s.ID, "today")
	expect(again.Totals.PageViews == after.Totals.PageViews && again.Totals.Visitors == after.Totals.Visitors,
		"a second read changed the numbers: %+v then %+v", after.Totals, again.Totals)
	for _, rng := range []string{"7d", "30d", "12m"} {
		r := getStats(c, s.ID, rng)
		expect(r.Totals.PageViews >= after.Totals.PageViews, "%s has fewer page views than today: %d", rng, r.Totals.PageViews)
	}
	code, _ = c.do("GET", fmt.Sprintf("/api/v1/sites/%d/stats?range=forever", s.ID), nil, nil)
	expect(code == 422, "an unknown range: %d", code)

	geo := "not downloaded (no internet access to download.db-ip.com)"
	if after.Geo {
		geo = "available"
	}
	fmt.Println("ok: visitor stats from the site's own log: page views, one visitor, bots apart, the referrer, the missing page; no double counting; countries " + strings.TrimSpace(geo))
	return nil
}
