package agentproto

type SiteStatsParams struct {
	Slug   string   `json:"slug"`
	Hosts  []string `json:"hosts"`
	Inode  uint64   `json:"inode"`
	Offset int64    `json:"offset"`
	Key    []byte   `json:"key"`
}

type SiteStatsResult struct {
	Inode   uint64               `json:"inode"`
	Offset  int64                `json:"offset"`
	More    bool                 `json:"more"`
	Lines   int                  `json:"lines"`
	Skipped int                  `json:"skipped"`
	Geo     bool                 `json:"geo"`
	Days    map[string]*StatsDay `json:"days"`
}

const (
	StatsPages     = "pages"
	StatsReferrers = "referrers"
	StatsNotFound  = "not_found"
	StatsCountries = "countries"
)

type StatsDay struct {
	Hours    map[string]*StatsCounts     `json:"hours"`
	Visitors []StatsVisitor              `json:"visitors"`
	Top      map[string]map[string]int64 `json:"top"`
}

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

type StatsVisitor struct {
	Hash    string `json:"h"`
	Hour    string `json:"hr"`
	Country string `json:"c,omitempty"`
}

type StatsGeoParams struct {
	Force bool `json:"force,omitempty"`
}

type StatsGeoResult struct {
	Available bool   `json:"available"`
	Updated   bool   `json:"updated"`
	Built     string `json:"built,omitempty"`
}
