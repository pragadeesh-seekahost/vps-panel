package main

import (
	"fmt"
	"strings"
	"time"
)

// diskUsage measures a site (run.sh put an 8 MB file in it, a hard link to
// that file and a link to /usr) and checks what the report counts: the file
// once, not the folder behind the link, and the WordPress database.
func diskUsage(c *client, domain string) error {
	s := findSite(c, domain)
	expect(s.ID != 0, "site %s not found", domain)

	var started struct {
		Job job `json:"job"`
	}
	code, err := c.do("POST", fmt.Sprintf("/api/v1/sites/%d/usage/measure", s.ID), nil, &started)
	expect(err == nil && code == 202, "measure: %d %v", code, err)
	j := waitJob(c, started.Job.ID, 10*time.Minute)
	expect(strings.Contains(j.Log, "Files: "), "the job log has no sizes:\n%s", j.Log)

	type item struct {
		Path  string `json:"path"`
		Bytes int64  `json:"bytes"`
	}
	var r struct {
		Detail *struct {
			Files     int64  `json:"files"`
			FileCount int64  `json:"file_count"`
			Folders   []item `json:"folders"`
			Largest   []item `json:"largest"`
			Databases []struct {
				Name   string `json:"name"`
				Engine string `json:"engine"`
				Bytes  int64  `json:"bytes"`
			} `json:"databases"`
			Problems []string `json:"problems"`
		} `json:"detail"`
		Summary *struct {
			Files     int64 `json:"files"`
			Databases int64 `json:"databases"`
			Total     int64 `json:"total"`
		} `json:"summary"`
		History []struct {
			Day string `json:"day"`
		} `json:"history"`
	}
	code, err = c.do("GET", fmt.Sprintf("/api/v1/sites/%d/usage", s.ID), nil, &r)
	expect(err == nil && code == 200 && r.Detail != nil && r.Summary != nil, "usage: %d %v", code, err)
	d := r.Detail
	expect(len(d.Problems) == 0, "parts were not measured: %v", d.Problems)
	expect(d.Files >= 8<<20 && d.FileCount > 100, "files: %d bytes in %d files", d.Files, d.FileCount)
	expect(r.Summary.Databases > 0 && len(d.Databases) > 0, "the WordPress database was not counted: %+v", d.Databases)
	expect(r.Summary.Total >= r.Summary.Files+r.Summary.Databases, "total %d", r.Summary.Total)
	expect(len(r.History) >= 1 && r.History[len(r.History)-1].Day == time.Now().UTC().Format("2006-01-02"), "history: %+v", r.History)

	// The 8 MB file and its hard link are one file: listed once.
	names := 0
	for _, f := range d.Largest {
		if f.Path == "public/ci-usage.bin" || f.Path == "public/ci-usage-link.bin" {
			names++
			expect(f.Bytes >= 8<<20, "the 8 MB file: %d", f.Bytes)
		}
		expect(!strings.HasPrefix(f.Path, "public/ci-usr/"), "the link to /usr was followed: %s", f.Path)
	}
	expect(names == 1, "the hard-linked file was listed %d times: %+v", names, d.Largest)
	for _, f := range d.Folders {
		expect(!strings.HasPrefix(f.Path, "public/ci-usr"), "the link to /usr was followed: %s", f.Path)
	}
	// And not counted: /usr alone is far larger than the site.
	expect(d.Files < 1<<30, "files: %d bytes (the link to /usr was followed?)", d.Files)

	var list struct {
		Usage map[string]struct {
			Total int64 `json:"total"`
		} `json:"usage"`
	}
	code, err = c.do("GET", "/api/v1/sites", nil, &list)
	expect(err == nil && code == 200 && list.Usage[fmt.Sprint(s.ID)].Total == r.Summary.Total, "the site list size: %+v", list.Usage)
	fmt.Printf("ok: %s takes %d MB (%d files, %d databases)\n", domain, r.Summary.Total>>20, d.FileCount, len(d.Databases))
	return nil
}
