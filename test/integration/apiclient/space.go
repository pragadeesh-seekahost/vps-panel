package main

import (
	"fmt"
	"net/url"
	"strings"
)

// noSpace runs while run.sh keeps the disk nearly full: an upload is
// refused before anything is written, with a message that says why.
func noSpace(c *client, domain string) error {
	s := findSite(c, domain)
	expect(s.ID != 0, "site %s not found", domain)
	base := fmt.Sprintf("/api/v1/sites/%d", s.ID)
	code, body, err := c.raw("POST", base+"/files/upload?path="+url.QueryEscape("public/no-space.txt"), strings.NewReader("hello"), "application/octet-stream")
	expect(err == nil && code == 507 && strings.Contains(string(body), "not enough disk space to upload this file"), "upload on a full disk: %d %s %v", code, body, err)
	expect(!fileExists("/home/s_"+s.Slug+"/public/no-space.txt"), "the refused upload left a file")
	fmt.Println("ok: on a nearly full disk an upload is refused with the reason, and nothing is written")
	return nil
}

// spaceOK runs once the disk has room again: the same upload works.
func spaceOK(c *client, domain string) error {
	s := findSite(c, domain)
	base := fmt.Sprintf("/api/v1/sites/%d", s.ID)
	code, body, err := c.raw("POST", base+"/files/upload?path="+url.QueryEscape("public/no-space.txt"), strings.NewReader("hello"), "application/octet-stream")
	expect(err == nil && code == 200, "upload after freeing space: %d %s %v", code, body, err)
	expect(readFile("/home/s_"+s.Slug+"/public/no-space.txt") == "hello", "uploaded file")
	fmt.Println("ok: with space again the upload works")
	return nil
}
