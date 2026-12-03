package agent

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/pragadeesh-seekahost/vps-panel/internal/agentproto"
)

// mmdbString, mmdbMap and friends encode MaxMind DB data (format 2.0).
func mmdbString(s string) []byte { return append([]byte{0x40 | byte(len(s))}, s...) }
func mmdbMap(n int) []byte       { return []byte{0xE0 | byte(n)} }
func mmdbUint(typ byte, v uint64, size int) []byte {
	b := make([]byte, 8)
	binary.BigEndian.PutUint64(b, v)
	b = b[8-size:]
	if typ <= 7 {
		return append([]byte{typ<<5 | byte(size)}, b...)
	}
	return append([]byte{byte(size), typ - 7}, b...)
}

// testGeoDB builds a small IPv4 country database (DB-IP's layout:
// country.iso_code) mapping each network to its country.
func testGeoDB(t *testing.T, dbType string, nets map[string]string) []byte {
	t.Helper()
	nodes := [][2]int{{-1, -1}} // -1: no data; <= -2: data at offset -2-r
	var data bytes.Buffer
	offsets := map[string]int{}
	for cidr, cc := range nets {
		pfx := netip.MustParsePrefix(cidr)
		a := pfx.Addr().As4()
		if _, ok := offsets[cc]; !ok {
			offsets[cc] = data.Len()
			data.Write(mmdbMap(1))
			data.Write(mmdbString("country"))
			data.Write(mmdbMap(1))
			data.Write(mmdbString("iso_code"))
			data.Write(mmdbString(cc))
		}
		n := 0
		for i := range pfx.Bits() {
			bit := (a[i/8] >> (7 - i%8)) & 1
			if i == pfx.Bits()-1 {
				nodes[n][bit] = -2 - offsets[cc]
				break
			}
			if nodes[n][bit] < 0 {
				nodes = append(nodes, [2]int{-1, -1})
				nodes[n][bit] = len(nodes) - 1
			}
			n = nodes[n][bit]
		}
	}
	count := len(nodes)
	var out bytes.Buffer
	for _, nd := range nodes {
		for _, r := range nd {
			v := r
			switch {
			case r == -1:
				v = count
			case r <= -2:
				v = count + 16 + (-2 - r)
			}
			out.Write([]byte{byte(v >> 16), byte(v >> 8), byte(v)})
		}
	}
	out.Write(make([]byte, 16))
	out.Write(data.Bytes())
	out.WriteString("\xAB\xCD\xEFMaxMind.com")
	out.Write(mmdbMap(9))
	out.Write(mmdbString("node_count"))
	out.Write(mmdbUint(6, uint64(count), 4))
	out.Write(mmdbString("record_size"))
	out.Write(mmdbUint(5, 24, 2))
	out.Write(mmdbString("ip_version"))
	out.Write(mmdbUint(5, 4, 2))
	out.Write(mmdbString("database_type"))
	out.Write(mmdbString(dbType))
	out.Write(mmdbString("languages"))
	out.Write([]byte{0x00, 0x04}) // empty array
	out.Write(mmdbString("binary_format_major_version"))
	out.Write(mmdbUint(5, 2, 2))
	out.Write(mmdbString("binary_format_minor_version"))
	out.Write(mmdbUint(5, 0, 2))
	out.Write(mmdbString("build_epoch"))
	out.Write(mmdbUint(9, uint64(time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC).Unix()), 8))
	out.Write(mmdbString("description"))
	out.Write(mmdbMap(0))
	return out.Bytes()
}

var testCountries = map[string]string{"81.0.0.0/8": "DE", "1.0.0.0/8": "AU"}

func statsStack(t *testing.T) (*WebStack, string) {
	t.Helper()
	root := t.TempDir()
	w := &WebStack{OS: testOS, Root: root}
	log := w.path(accessLog("examplecom"))
	for _, d := range []string{filepath.Dir(log), w.path("/var/lib")} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	return w, log
}

func logLineJSON(t, ip, method, uri string, status int, bytes int64, ref, ua string) string {
	return fmt.Sprintf(`{"t":"%s","ip":"%s","host":"example.com","m":"%s","u":"%s","s":%d,"b":%d,"rt":0.010,"ref":"%s","ua":"%s"}`+"\n",
		t, ip, method, uri, status, bytes, ref, ua)
}

const firefox = "Mozilla/5.0 (X11; Linux x86_64; rv:140.0) Gecko/20100101 Firefox/140.0"

func appendFile(t *testing.T, name, s string) {
	t.Helper()
	f, err := os.OpenFile(name, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if _, err := f.WriteString(s); err != nil {
		t.Fatal(err)
	}
}

var statsKey = bytes.Repeat([]byte{9}, 32)

func TestSiteStats(t *testing.T) {
	w, log := statsStack(t)
	ctx := context.Background()
	params := agentproto.SiteStatsParams{Slug: "examplecom", Hosts: []string{"example.com", "alias.example.com"}, Key: statsKey}

	// No log yet: nothing, and no error.
	res, err := w.SiteStats(ctx, params)
	if err != nil || res.Inode != 0 || len(res.Days) != 0 {
		t.Fatalf("no log: %+v %v", res, err)
	}

	geo := testGeoDB(t, "DBIP-Country-Lite", testCountries)
	if err := os.MkdirAll(filepath.Dir(w.path(geoDBPath)), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(w.path(geoDBPath), geo, 0o644); err != nil {
		t.Fatal(err)
	}

	day := "2026-12-03T10:15:02+00:00"
	appendFile(t, log,
		logLineJSON(day, "81.2.3.4", "GET", "/", 200, 1000, "https://www.google.com/search?q=x", firefox)+
			logLineJSON(day, "81.2.3.4", "GET", "/about/?utm=1", 200, 800, "https://example.com/", firefox)+
			logLineJSON(day, "81.2.3.4", "GET", "/wp-content/style.css", 200, 50, "https://example.com/about/", firefox)+
			logLineJSON("2026-12-03T11:00:00+00:00", "1.2.3.4", "GET", "/about/", 304, 0, "https://www.alias.example.com/", "Mozilla/5.0 Safari")+
			logLineJSON(day, "10.0.0.9", "GET", "/shop.php", 200, 10, "-", "Mozilla/5.0 Chrome")+
			logLineJSON(day, "66.249.1.1", "GET", "/", 200, 1000, "-", "Mozilla/5.0 (compatible; Googlebot/2.1)")+
			logLineJSON(day, "81.2.3.4", "GET", "/missing", 404, 20, "-", firefox)+
			logLineJSON(day, "81.2.3.4", "POST", "/wp-admin/admin-ajax.php", 200, 20, "-", firefox)+
			logLineJSON(day, "81.2.3.4", "GET", "/wp-admin/", 200, 20, "-", firefox)+
			logLineJSON(day, "81.2.3.4", "GET", "/old", 301, 0, "-", firefox)+
			logLineJSON(day, "81.2.3.4", "GET", "/broken", 502, 0, "-", firefox)+
			logLineJSON("2026-12-02T23:59:59+00:00", "81.2.3.4", "GET", "/", 200, 5, "-", firefox)+
			"not json\n"+
			`{"t":"2026-12-03T10:15:03+00:00","ip":"81.2.3.4","host":"example.com","m":"GET","u":"/partial"`)

	res, err = w.SiteStats(ctx, params)
	if err != nil {
		t.Fatal(err)
	}
	if res.Inode == 0 || res.More || res.Lines != 13 || res.Skipped != 1 || !res.Geo {
		t.Fatalf("read: inode %d more %v lines %d skipped %d geo %v", res.Inode, res.More, res.Lines, res.Skipped, res.Geo)
	}
	d := res.Days["2026-12-03"]
	if d == nil || res.Days["2026-12-02"] == nil {
		t.Fatalf("days: %v", res.Days)
	}
	h10, h11 := d.Hours["10"], d.Hours["11"]
	want10 := agentproto.StatsCounts{Requests: 10, PageViews: 3, Bytes: 2920, Bots: 1, S2xx: 7, S3xx: 1, S4xx: 1, S5xx: 1}
	if *h10 != want10 {
		t.Errorf("hour 10: %+v, want %+v", *h10, want10)
	}
	if want := (agentproto.StatsCounts{Requests: 1, PageViews: 1, S3xx: 1}); *h11 != want {
		t.Errorf("hour 11: %+v, want %+v", *h11, want)
	}
	if got := d.Top[agentproto.StatsPages]; got["/"] != 1 || got["/about/"] != 2 || got["/shop.php"] != 1 || len(got) != 3 {
		t.Errorf("pages: %v", got)
	}
	if got := d.Top[agentproto.StatsReferrers]; got["google.com"] != 1 || len(got) != 1 {
		t.Errorf("referrers (the site's own names are not referrers): %v", got)
	}
	if got := d.Top[agentproto.StatsNotFound]; got["/missing"] != 1 || len(got) != 1 {
		t.Errorf("not found: %v", got)
	}
	countries := map[string]string{}
	for _, v := range d.Visitors {
		if len(v.Hash) != 24 || strings.Contains(v.Hash, "81.2") {
			t.Errorf("visitor hash %q", v.Hash)
		}
		countries[v.Hash] = v.Country + "@" + v.Hour
	}
	if len(d.Visitors) != 3 {
		t.Fatalf("visitors: %+v", d.Visitors)
	}
	got := []string{}
	for _, c := range countries {
		got = append(got, c)
	}
	if s := strings.Join(sortStrings(got), ","); s != "@10,AU@11,DE@10" {
		t.Errorf("visitors' countries and hours: %s", s)
	}

	// The same reader on the next read: only what was added. The partial
	// line was left for it.
	params.Inode, params.Offset = res.Inode, res.Offset
	appendFile(t, log, `,"s":200,"b":1,"rt":0,"ref":"-","ua":"`+firefox+`"}`+"\n")
	res, err = w.SiteStats(ctx, params)
	if err != nil || res.Lines != 1 || res.Days["2026-12-03"].Hours["10"].PageViews != 1 {
		t.Fatalf("next read: %+v %v", res, err)
	}
	// Each read hashes a visitor the same way: the panel keeps them apart
	// across reads.
	if res.Days["2026-12-03"].Visitors[0].Hash == "" {
		t.Fatal("no visitor in the next read")
	}
	params.Inode, params.Offset = res.Inode, res.Offset

	// Rotation: the log is renamed to .1 (with a line written after our
	// read) and a new one is started.
	if err := os.Rename(log, log+".1"); err != nil {
		t.Fatal(err)
	}
	appendFile(t, log+".1", logLineJSON(day, "81.2.3.4", "GET", "/late", 200, 1, "-", firefox))
	appendFile(t, log, logLineJSON(day, "81.2.3.4", "GET", "/new", 200, 1, "-", firefox))
	res, err = w.SiteStats(ctx, params)
	if err != nil || res.Lines != 2 {
		t.Fatalf("after rotation: %+v %v", res, err)
	}
	if p := res.Days["2026-12-03"].Top[agentproto.StatsPages]; p["/late"] != 1 || p["/new"] != 1 {
		t.Errorf("after rotation: %v", p)
	}
	fi, _ := os.Stat(log)
	if res.Offset != fi.Size() {
		t.Errorf("cursor %d, log size %d", res.Offset, fi.Size())
	}
	params.Inode, params.Offset = res.Inode, res.Offset

	// Emptied in place (copytruncate): read again from the start.
	if err := os.Truncate(log, 0); err != nil {
		t.Fatal(err)
	}
	appendFile(t, log, logLineJSON(day, "81.2.3.4", "GET", "/x", 200, 1, "-", firefox))
	if res, err = w.SiteStats(ctx, params); err != nil || res.Lines != 1 {
		t.Fatalf("after truncation: %+v %v", res, err)
	}

	// A large backlog is read in parts.
	defer func(n int64) { statsChunk = n }(statsChunk)
	statsChunk = 1000
	params.Inode, params.Offset = res.Inode, res.Offset
	for range 30 {
		appendFile(t, log, logLineJSON(day, "81.2.3.4", "GET", "/p", 200, 1, "-", firefox))
	}
	total := 0
	for i := 0; ; i++ {
		res, err = w.SiteStats(ctx, params)
		if err != nil || i > 20 {
			t.Fatalf("parts: %v after %d", err, i)
		}
		total += res.Lines
		params.Inode, params.Offset = res.Inode, res.Offset
		if !res.More {
			break
		}
	}
	if total != 30 {
		t.Errorf("read %d lines in parts, want 30", total)
	}

	// A link in place of the log is not followed.
	if err := os.Remove(log); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("/etc/passwd", log); err != nil {
		t.Fatal(err)
	}
	if _, err := w.SiteStats(ctx, params); err == nil {
		t.Error("a link in place of the log was read")
	}
}

func sortStrings(s []string) []string {
	for i := range s {
		for j := i + 1; j < len(s); j++ {
			if s[j] < s[i] {
				s[i], s[j] = s[j], s[i]
			}
		}
	}
	return s
}

func TestIsPage(t *testing.T) {
	for p, want := range map[string]bool{
		"/": true, "/about": true, "/blog/post/": true, "/index.php": true, "/a.html": true,
		"/style.css": false, "/img/a.PNG": false, "/wp-admin/": false, "/wp-admin": false,
		"/wp-json/wp/v2/posts": false, "/wp-login.php": false, "/xmlrpc.php": false,
		"/wp-administrators-guide": true, "/.well-known/acme-challenge/x": false, "/feed.xml": false,
	} {
		if got := isPage("GET", 200, p); got != want {
			t.Errorf("isPage(%s) = %v", p, got)
		}
	}
	if isPage("POST", 200, "/") || isPage("GET", 404, "/") || isPage("GET", 301, "/") || !isPage("GET", 304, "/") {
		t.Error("methods and statuses")
	}
	for ua, want := range map[string]bool{"": true, "-": true, "curl/8.5.0": true, "Mozilla/5.0 (compatible; bingbot/2.0)": true,
		"WordPress/6.7; https://example.com": true, firefox: false, "Mozilla/5.0 (iPhone; CPU iPhone OS 18_0) Safari/604.1": false} {
		if isBot(ua) != want {
			t.Errorf("isBot(%q) = %v", ua, !want)
		}
	}
}

func gz(t *testing.T, b []byte) []byte {
	var buf bytes.Buffer
	zw := gzip.NewWriter(&buf)
	zw.Write(b)
	zw.Close()
	return buf.Bytes()
}

func TestUpdateGeo(t *testing.T) {
	w, _ := statsStack(t)
	ctx := context.Background()
	now := time.Date(2026, 12, 3, 12, 0, 0, 0, time.UTC)
	w.Now = func() time.Time { return now }
	served := map[string][]byte{}
	var asked []string
	w.FetchURL = func(_ context.Context, url string) ([]byte, error) {
		asked = append(asked, url)
		if b, ok := served[url]; ok {
			return b, nil
		}
		return nil, errors.New("404 Not Found")
	}

	// The folder replaced by a link (to where root should not write).
	if err := os.Symlink(t.TempDir(), filepath.Dir(w.path(geoDBPath))); err != nil {
		t.Fatal(err)
	}
	served["https://download.db-ip.com/free/dbip-country-lite-2026-12.mmdb.gz"] = gz(t, testGeoDB(t, "DBIP-Country-Lite", testCountries))
	if _, err := w.UpdateGeo(ctx, agentproto.StatsGeoParams{}); err == nil || !strings.Contains(err.Error(), "not a folder") {
		t.Fatalf("written through a link: %v", err)
	}
	os.Remove(filepath.Dir(w.path(geoDBPath)))
	delete(served, "https://download.db-ip.com/free/dbip-country-lite-2026-12.mmdb.gz")

	// Nothing to download: not available, an error to log.
	res, err := w.UpdateGeo(ctx, agentproto.StatsGeoParams{})
	if err == nil || res.Available {
		t.Fatalf("no download: %+v %v", res, err)
	}

	// Early in a month only last month's file is out.
	served["https://download.db-ip.com/free/dbip-country-lite-2026-11.mmdb.gz"] = gz(t, testGeoDB(t, "DBIP-Country-Lite", testCountries))
	asked = nil
	res, err = w.UpdateGeo(ctx, agentproto.StatsGeoParams{})
	if err != nil || !res.Available || !res.Updated || res.Built != "2026-12-01" {
		t.Fatalf("download: %+v %v", res, err)
	}
	if len(asked) != 2 || !strings.HasSuffix(asked[0], "2026-12.mmdb.gz") {
		t.Errorf("asked for %v", asked)
	}
	if db := w.geoReader(); db == nil {
		t.Fatal("the database is not read")
	}

	// Fresh enough: not downloaded again.
	asked = nil
	if res, err = w.UpdateGeo(ctx, agentproto.StatsGeoParams{}); err != nil || res.Updated || !res.Available || len(asked) != 0 {
		t.Fatalf("fresh: %+v %v %v", res, err, asked)
	}

	// A file that is not a country database does not replace the good one.
	served["https://download.db-ip.com/free/dbip-country-lite-2026-12.mmdb.gz"] = gz(t, testGeoDB(t, "DBIP-ASN-Lite", testCountries))
	if res, err = w.UpdateGeo(ctx, agentproto.StatsGeoParams{Force: true}); err == nil || !res.Available {
		t.Fatalf("wrong database: %+v %v", res, err)
	}
	served["https://download.db-ip.com/free/dbip-country-lite-2026-12.mmdb.gz"] = gz(t, []byte("not a database"))
	if _, err = w.UpdateGeo(ctx, agentproto.StatsGeoParams{Force: true}); err == nil {
		t.Fatal("a damaged database was accepted")
	}
	a := &statsAgg{geo: w.geoReader(), country: map[string]string{}}
	if c := a.lookup("81.9.9.9"); c != "DE" {
		t.Errorf("lookup after refused updates: %q", c)
	}
	if c := a.lookup("127.0.0.1"); c != "" {
		t.Errorf("loopback: %q", c)
	}
}
