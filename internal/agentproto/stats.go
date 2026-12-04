package agentproto

// SiteStatsParams asks for a site's log lines after a position. Inode and
// Offset are where the previous read stopped (zero: from the start of the
// current log). Key keys the visitor hashes, so the hashes of one server
// cannot be compared with another's; addresses never leave the agent.
type SiteStatsParams struct {
	Slug   string   `json:"slug"`
	Hosts  []string `json:"hosts"` // the site's names: links from them are not referrers
	Inode  uint64   `json:"inode"`
	Offset int64    `json:"offset"`
	Key    []byte   `json:"key"`
}

// SiteStatsResult sums up the lines read, per day of the server's clock
// ("2006-01-02"). Inode and Offset are where the next read starts; More is
// true when lines were left for the next read.
type SiteStatsResult struct {
	Inode   uint64               `json:"inode"`
	Offset  int64                `json:"offset"`
	More    bool                 `json:"more"`
	Lines   int                  `json:"lines"`
	Skipped int                  `json:"skipped"` // lines that were not the panel's log format
	Geo     bool                 `json:"geo"`     // countries were looked up
	Days    map[string]*StatsDay `json:"days"`
}

// Top lists of a day (StatsDay.Top).
const (
	StatsPages     = "pages"
	StatsReferrers = "referrers"
	StatsNotFound  = "not_found"
	StatsCountries = "countries" // counted by the panel, from new visitors
)

// StatsDay is one day of a read: counts per hour ("00" to "23"), the
// visitors seen (each once, at the first hour seen) and the top lists.
type StatsDay struct {
	Hours    map[string]*StatsCounts     `json:"hours"`
	Visitors []StatsVisitor              `json:"visitors"`
	Top      map[string]map[string]int64 `json:"top"`
}

// StatsCounts are the requests of an hour. Page views are pages (not
// images, scripts or admin calls) served to people; bots are counted apart.
type StatsCounts struct {
	Requests  int64 `json:"requests"`
	PageViews int64 `json:"page_views"`
	Bytes     int64 `json:"bytes"`
	Bots      int64 `json:"bots"`
	S2xx      int64 `json:"s2xx"`
	S3xx      int64 `json:"s3xx"`
	S4xx      int64 `json:"s4xx"`
	S5xx      int64 `json:"s5xx"`
}

// Add adds o to c.
func (c *StatsCounts) Add(o StatsCounts) {
	c.Requests += o.Requests
	c.PageViews += o.PageViews
	c.Bytes += o.Bytes
	c.Bots += o.Bots
	c.S2xx += o.S2xx
	c.S3xx += o.S3xx
	c.S4xx += o.S4xx
	c.S5xx += o.S5xx
}

// StatsVisitor is a visitor of a day: a keyed hash of the day, address and
// browser, the hour first seen in this read and the country ("" unknown).
type StatsVisitor struct {
	Hash    string `json:"h"`
	Hour    string `json:"hr"`
	Country string `json:"c,omitempty"`
}

// StatsGeoParams asks for the country database to be fetched when it is
// missing or older than a month (or now, with Force).
type StatsGeoParams struct {
	Force bool `json:"force,omitempty"`
}

type StatsGeoResult struct {
	Available bool   `json:"available"`
	Updated   bool   `json:"updated"`
	Built     string `json:"built,omitempty"` // the database's date
}
