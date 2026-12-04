package agent

import (
	"bytes"
	"compress/gzip"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/netip"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"syscall"
	"time"
	"unicode/utf8"

	"github.com/oschwald/maxminddb-golang/v2"

	"github.com/pragadeesh-seekahost/vps-panel/internal/agentproto"
	"github.com/pragadeesh-seekahost/vps-panel/internal/atomicfile"
	"github.com/pragadeesh-seekahost/vps-panel/internal/stack"
)

// Visitor stats come from each site's own Nginx access log (one JSON object
// per line, in the panel's skpanel format): no tracking code in the site's
// pages, nothing sent anywhere. The panel asks for the lines added since its
// last read; the agent sums them up per day and hour and hands back keyed
// hashes of the visitors, never their addresses.
//
// A log is rotated by logrotate: renamed to .1 (kept uncompressed for a day
// by delaycompress) and started anew. A read that finds a new log first
// finishes the old one, recognised by its inode, then starts the new one.

// statsChunk bounds the bytes read by one call; the panel calls again
// while More is set (a variable for tests).
var statsChunk int64 = 8 << 20

const (
	// statsMaxKeys bounds the distinct entries of one top list in a read;
	// further ones are added to the "" entry.
	statsMaxKeys = 2000
	statsMaxKey  = 300
)

// geoDBPath is the free DB-IP Lite country database (CC BY 4.0), fetched
// and refreshed monthly by stats.geo. It lives in a folder of root's, not
// in the panel's data folder: the panel's user could swap a folder there
// for a link and have the agent write elsewhere, or read a file it made.
const geoDBPath = "/var/lib/skpanel-geo/dbip-country-lite.mmdb"

const (
	geoMaxDownload = 64 << 20
	geoMaxSize     = 256 << 20
	geoMaxAge      = 30 * 24 * time.Hour
)

func geoURL(month time.Time) string {
	return "https://download.db-ip.com/free/dbip-country-lite-" + month.Format("2006-01") + ".mmdb.gz"
}

type siteStatsParams agentproto.SiteStatsParams

func (p siteStatsParams) Validate() error {
	if err := stack.ValidSlug(p.Slug); err != nil {
		return err
	}
	if len(p.Key) != 32 {
		return errors.New("the key must be 32 bytes")
	}
	if p.Offset < 0 {
		return errors.New("invalid offset")
	}
	if len(p.Hosts) > 100 {
		return errors.New("too many host names")
	}
	for _, h := range p.Hosts {
		if err := stack.ValidDomain(h); err != nil {
			return err
		}
	}
	return nil
}

// accessLog is a site's Nginx access log.
func accessLog(slug string) string {
	return filepath.Join(stack.NginxLogDir, "skp-"+slug+".access.log")
}

// openLog opens a log without following a link, with its inode and size.
func openLog(name string) (*os.File, uint64, int64, error) {
	f, err := os.OpenFile(name, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		return nil, 0, 0, err
	}
	fi, err := f.Stat()
	if err != nil {
		f.Close()
		return nil, 0, 0, err
	}
	st, ok := fi.Sys().(*syscall.Stat_t)
	if !ok || !fi.Mode().IsRegular() {
		f.Close()
		return nil, 0, 0, fmt.Errorf("%s is not a regular file", name)
	}
	return f, st.Ino, fi.Size(), nil
}

// readLines reads up to budget bytes of f from off and hands each complete
// line to fn. It returns where the next read starts and how many bytes it
// read. A line still being written (no newline yet) is left for the next
// read; a line longer than the budget is skipped.
func readLines(f *os.File, off, budget int64, fn func([]byte)) (int64, int64, error) {
	if budget <= 0 {
		return off, 0, nil
	}
	buf := make([]byte, budget)
	n, err := f.ReadAt(buf, off)
	if err != nil && !errors.Is(err, io.EOF) {
		return off, 0, err
	}
	buf = buf[:n]
	last := bytes.LastIndexByte(buf, '\n')
	if last < 0 {
		if int64(n) == budget {
			return off + int64(n), int64(n), nil
		}
		return off, int64(n), nil
	}
	for line := range bytes.SplitSeq(buf[:last], []byte{'\n'}) {
		if len(line) > 0 {
			fn(line)
		}
	}
	return off + int64(last) + 1, int64(n), nil
}

// SiteStats reads a site's log lines after the given position.
func (w *WebStack) SiteStats(ctx context.Context, p agentproto.SiteStatsParams) (agentproto.SiteStatsResult, error) {
	a := newStatsAgg(p, w.geoReader())
	res := agentproto.SiteStatsResult{Inode: p.Inode, Offset: p.Offset, Days: a.days}
	name := w.path(accessLog(p.Slug))
	cur, ino, size, err := openLog(name)
	if errors.Is(err, fs.ErrNotExist) {
		return agentproto.SiteStatsResult{Days: a.days}, nil // nothing served yet
	}
	if err != nil {
		return res, err
	}
	defer cur.Close()

	budget := statsChunk
	inode, off := p.Inode, p.Offset
	if inode != ino {
		if inode != 0 {
			// Rotated since the last read: finish the old log first.
			if old, oino, osize, err := openLog(name + ".1"); err == nil {
				defer old.Close()
				if oino == inode && off <= osize {
					next, read, err := readLines(old, off, budget, a.line)
					if err != nil {
						return res, err
					}
					budget -= read
					if next < osize && budget <= 0 {
						res.Inode, res.Offset, res.More = inode, next, true
						return a.result(res), ctx.Err()
					}
				}
			}
		}
		inode, off = ino, 0
	}
	if off > size {
		off = 0 // emptied in place (copytruncate)
	}
	next, read, err := readLines(cur, off, budget, a.line)
	if err != nil {
		return res, err
	}
	res.Inode, res.Offset, res.More = inode, next, read == budget && next < size
	return a.result(res), ctx.Err()
}

// logLine is a line of the skpanel log format.
type logLine struct {
	T    string `json:"t"`
	IP   string `json:"ip"`
	Host string `json:"host"`
	M    string `json:"m"`
	U    string `json:"u"`
	S    int    `json:"s"`
	B    int64  `json:"b"`
	Ref  string `json:"ref"`
	UA   string `json:"ua"`
}

type statsAgg struct {
	key     []byte
	hosts   map[string]bool
	geo     *maxminddb.Reader
	days    map[string]*agentproto.StatsDay
	seen    map[string]bool
	country map[string]string
	lines   int
	skipped int
}

func newStatsAgg(p agentproto.SiteStatsParams, geo *maxminddb.Reader) *statsAgg {
	a := &statsAgg{key: p.Key, hosts: map[string]bool{}, geo: geo, days: map[string]*agentproto.StatsDay{},
		seen: map[string]bool{}, country: map[string]string{}}
	for _, h := range p.Hosts {
		a.hosts[bareHost(h)] = true
	}
	return a
}

func (a *statsAgg) result(res agentproto.SiteStatsResult) agentproto.SiteStatsResult {
	res.Days, res.Lines, res.Skipped, res.Geo = a.days, a.lines, a.skipped, a.geo != nil
	return res
}

func bareHost(h string) string { return strings.TrimPrefix(strings.ToLower(h), "www.") }

func digits(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

func (a *statsAgg) line(b []byte) {
	a.lines++
	var l logLine
	// "2026-12-03T10:15:02+00:00": the day and hour of the server's clock.
	if json.Unmarshal(b, &l) != nil || len(l.T) < 13 || l.T[4] != '-' || l.T[7] != '-' || l.T[10] != 'T' ||
		!digits(l.T[:4]) || !digits(l.T[5:7]) || !digits(l.T[8:10]) || !digits(l.T[11:13]) {
		a.skipped++
		return
	}
	dayKey, hour := l.T[:10], l.T[11:13]
	d := a.days[dayKey]
	if d == nil {
		d = &agentproto.StatsDay{Hours: map[string]*agentproto.StatsCounts{}, Top: map[string]map[string]int64{}}
		a.days[dayKey] = d
	}
	c := d.Hours[hour]
	if c == nil {
		c = &agentproto.StatsCounts{}
		d.Hours[hour] = c
	}
	c.Requests++
	c.Bytes += max(l.B, 0)
	switch l.S / 100 {
	case 2:
		c.S2xx++
	case 3:
		c.S3xx++
	case 4:
		c.S4xx++
	case 5:
		c.S5xx++
	}
	bot := isBot(l.UA)
	if bot {
		c.Bots++
	}
	p, _, _ := strings.Cut(l.U, "?")
	if l.S == 404 {
		addTop(d, agentproto.StatsNotFound, p, 1)
	}
	if bot || !isPage(l.M, l.S, p) {
		return
	}
	c.PageViews++
	addTop(d, agentproto.StatsPages, p, 1)
	if r := a.referrer(l.Ref, l.Host); r != "" {
		addTop(d, agentproto.StatsReferrers, r, 1)
	}
	h := a.hash(dayKey, l.IP, l.UA)
	if !a.seen[dayKey+h] {
		a.seen[dayKey+h] = true
		d.Visitors = append(d.Visitors, agentproto.StatsVisitor{Hash: h, Hour: hour, Country: a.lookup(l.IP)})
	}
}

// hash identifies a visitor within a day: the same address and browser on
// another day is another hash, and without the key none can be recomputed.
func (a *statsAgg) hash(day, ip, ua string) string {
	m := hmac.New(sha256.New, a.key)
	m.Write([]byte(day + "\x00" + ip + "\x00" + ua))
	return hex.EncodeToString(m.Sum(nil)[:12])
}

func addTop(d *agentproto.StatsDay, kind, key string, n int64) {
	if len(key) > statsMaxKey {
		key = strings.ToValidUTF8(key[:statsMaxKey], "")
	}
	if !utf8.ValidString(key) {
		key = strings.ToValidUTF8(key, "?")
	}
	m := d.Top[kind]
	if m == nil {
		m = map[string]int64{}
		d.Top[kind] = m
	}
	if _, ok := m[key]; !ok && len(m) >= statsMaxKeys {
		key = ""
	}
	m[key] += n
}

// botRe matches the browsers of crawlers, monitors, scripts and scanners.
var botRe = regexp.MustCompile(`(?i)bot|crawl|spider|slurp|curl|wget|python|go-http|java/|okhttp|libwww|http-?client|headless|lighthouse|pingdom|uptime|monitor|scan|facebookexternalhit|preview|axios|node-fetch|guzzle|php/|wordpress/|feedfetcher|ahrefs|semrush|mj12|dataprovider|zgrab|nmap|nikto|sqlmap`)

func isBot(ua string) bool { return ua == "" || ua == "-" || botRe.MatchString(ua) }

var (
	pageSkipDirs  = []string{"/wp-admin", "/wp-json", "/wp-content", "/wp-includes", "/.well-known"}
	pageSkipFiles = []string{"/wp-cron.php", "/xmlrpc.php", "/wp-login.php"}
)

// isPage reports whether a request was a page a person saw: a successful
// GET of a path without a file extension, or of an .html or .php file,
// and not WordPress's admin, API or background calls.
func isPage(method string, status int, p string) bool {
	if method != "GET" || !(status >= 200 && status < 300 || status == 304) {
		return false
	}
	for _, d := range pageSkipDirs {
		if p == d || strings.HasPrefix(p, d+"/") {
			return false
		}
	}
	for _, f := range pageSkipFiles {
		if p == f {
			return false
		}
	}
	switch strings.ToLower(path.Ext(p[strings.LastIndexByte(p, '/')+1:])) {
	case "", ".html", ".htm", ".php":
		return true
	}
	return false
}

// referrer is the site a visitor came from ("" for none, or the site itself).
func (a *statsAgg) referrer(ref, host string) string {
	if ref == "" || ref == "-" {
		return ""
	}
	u, err := url.Parse(ref)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" {
		return ""
	}
	h := bareHost(u.Hostname())
	if a.hosts[h] || h == bareHost(host) {
		return ""
	}
	return h
}

// lookup is an address's country code ("" when unknown).
func (a *statsAgg) lookup(ip string) string {
	if a.geo == nil {
		return ""
	}
	if c, ok := a.country[ip]; ok {
		return c
	}
	var code string
	if addr, err := netip.ParseAddr(ip); err == nil && addr.IsGlobalUnicast() && !addr.IsPrivate() {
		if err := a.geo.Lookup(addr.Unmap()).DecodePath(&code, "country", "iso_code"); err != nil || len(code) != 2 {
			code = ""
		}
	}
	a.country[ip] = strings.ToUpper(code)
	return a.country[ip]
}

// The country database is held in memory once read; a newer file on disk
// is read on the next use.
var geoCache struct {
	sync.Mutex
	mtime time.Time
	db    *maxminddb.Reader
}

func (w *WebStack) geoReader() *maxminddb.Reader {
	geoCache.Lock()
	defer geoCache.Unlock()
	fi, err := os.Stat(w.path(geoDBPath))
	if err != nil {
		geoCache.db, geoCache.mtime = nil, time.Time{}
		return nil
	}
	if geoCache.db != nil && fi.ModTime().Equal(geoCache.mtime) {
		return geoCache.db
	}
	b, err := os.ReadFile(w.path(geoDBPath))
	if err != nil || int64(len(b)) > geoMaxSize {
		return nil
	}
	db, err := maxminddb.OpenBytes(b)
	if err != nil {
		return nil
	}
	geoCache.db, geoCache.mtime = db, fi.ModTime()
	return db
}

func geoBuilt(db *maxminddb.Reader) string {
	return time.Unix(int64(db.Metadata.BuildEpoch), 0).UTC().Format("2006-01-02")
}

var geoMu sync.Mutex // one download at a time

// UpdateGeo fetches the country database when it is missing or a month
// old. Unlike the agent's programs it cannot be pinned to a checksum (a
// new one comes out every month): it is only data, checked to be a country
// database before it replaces the one in use.
func (w *WebStack) UpdateGeo(ctx context.Context, p agentproto.StatsGeoParams) (agentproto.StatsGeoResult, error) {
	geoMu.Lock()
	defer geoMu.Unlock()
	file := w.path(geoDBPath)
	now := time.Now()
	if w.Now != nil {
		now = w.Now()
	}
	if fi, err := os.Stat(file); err == nil && !p.Force && now.Sub(fi.ModTime()) < geoMaxAge {
		if db := w.geoReader(); db != nil {
			return agentproto.StatsGeoResult{Available: true, Built: geoBuilt(db)}, nil
		}
	}
	have := w.geoReader() != nil
	// This month's file appears in its first days: until then, last month's.
	m := time.Date(now.UTC().Year(), now.UTC().Month(), 1, 0, 0, 0, 0, time.UTC)
	var gz []byte
	var err error
	for _, month := range []time.Time{m, m.AddDate(0, -1, 0)} {
		if gz, err = w.fetch(ctx, geoURL(month), geoMaxDownload); err == nil {
			break
		}
	}
	if err != nil {
		return agentproto.StatsGeoResult{Available: have}, &agentproto.Error{Code: agentproto.CodeUnsupported, Message: "the country database could not be downloaded: " + err.Error()}
	}
	zr, err := gzip.NewReader(bytes.NewReader(gz))
	if err != nil {
		return agentproto.StatsGeoResult{Available: have}, fmt.Errorf("country database: %w", err)
	}
	data, err := io.ReadAll(io.LimitReader(zr, geoMaxSize+1))
	if err != nil || len(data) > geoMaxSize {
		return agentproto.StatsGeoResult{Available: have}, fmt.Errorf("country database: too large or damaged (%v)", err)
	}
	db, err := maxminddb.OpenBytes(data)
	if err != nil {
		return agentproto.StatsGeoResult{Available: have}, fmt.Errorf("country database: %w", err)
	}
	var code string
	if !strings.Contains(strings.ToLower(db.Metadata.DatabaseType), "country") ||
		db.Lookup(netip.MustParseAddr("1.1.1.1")).DecodePath(&code, "country", "iso_code") != nil {
		return agentproto.StatsGeoResult{Available: have}, fmt.Errorf("country database: not a country database (%s)", db.Metadata.DatabaseType)
	}
	if err := os.Mkdir(filepath.Dir(file), 0o755); err != nil && !errors.Is(err, fs.ErrExist) {
		return agentproto.StatsGeoResult{Available: have}, err
	}
	if fi, err := os.Lstat(filepath.Dir(file)); err != nil || !fi.IsDir() {
		return agentproto.StatsGeoResult{Available: have}, fmt.Errorf("%s is not a folder", filepath.Dir(file))
	}
	if err := atomicfile.Write(file, data, 0o644); err != nil {
		return agentproto.StatsGeoResult{Available: have}, err
	}
	return agentproto.StatsGeoResult{Available: true, Updated: true, Built: geoBuilt(db)}, nil
}

func registerStatsOps(s *Server, w *WebStack) {
	s.Register(Op{Name: agentproto.OpSiteStats, Timeout: 2 * time.Minute, Handle: Typed(func(ctx context.Context, p siteStatsParams) (agentproto.SiteStatsResult, error) {
		return w.SiteStats(ctx, agentproto.SiteStatsParams(p))
	})})
	s.Register(Op{Name: agentproto.OpStatsGeo, Timeout: 15 * time.Minute, Handle: Typed(func(ctx context.Context, p statsGeoParams) (agentproto.StatsGeoResult, error) {
		return w.UpdateGeo(ctx, agentproto.StatsGeoParams(p))
	})})
}

type statsGeoParams agentproto.StatsGeoParams

func (statsGeoParams) Validate() error { return nil }
