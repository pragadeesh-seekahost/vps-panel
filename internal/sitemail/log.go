package sitemail

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"strings"
	"time"

	"github.com/pragadeesh-seekahost/vps-panel/internal/agentproto"
	"github.com/pragadeesh-seekahost/vps-panel/internal/fault"
	"github.com/pragadeesh-seekahost/vps-panel/internal/relay"
)

// Where an email came from.
const (
	SourceSite   = "site"
	SourceTest   = "test"
	SourceServer = "server" // root, another account, or an app over SMTP on the loopback
)

type Email struct {
	Time    time.Time `json:"time"`
	Source  string    `json:"source"`
	Site    string    `json:"site,omitempty"`
	SiteID  int64     `json:"site_id,omitempty"`
	To      string    `json:"to"`
	Subject string    `json:"subject,omitempty"`
	Status  string    `json:"status"`
	Reason  string    `json:"reason,omitempty"`
	Detail  string    `json:"detail,omitempty"`
	Updated time.Time `json:"updated"`
}

type Counts struct {
	Sent    int `json:"sent"`
	Waiting int `json:"waiting"`
	Failed  int `json:"failed"`
}

func (c *Counts) add(status string) {
	switch status {
	case relay.StatusSent:
		c.Sent++
	case relay.StatusWaiting:
		c.Waiting++
	default:
		c.Failed++
	}
}

type SiteCounts struct {
	Site   string `json:"site"`
	SiteID int64  `json:"site_id"`
	Counts
}

// Log is the last week's emails, newest first, and the last day's counts in all and per website.
type Log struct {
	Emails []Email       `json:"emails"`
	Day    Counts        `json:"day"`
	BySite []*SiteCounts `json:"by_site"`
}

const logDays = 7

func (svc *Service) Log(ctx context.Context) (Log, error) {
	var res agentproto.MailLogResult
	if err := svc.agent.Call(ctx, agentproto.OpMailLog, agentproto.MailLogParams{Days: logDays}, &res); err != nil {
		return Log{}, err
	}
	list, err := svc.sites.List(ctx)
	if err != nil {
		return Log{}, err
	}
	type site struct {
		id     int64
		domain string
	}
	byUser := map[string]site{}
	for _, s := range list {
		byUser[s.SystemUser] = site{s.ID, s.Domain}
	}
	out := Log{Emails: make([]Email, 0, len(res.Emails)), BySite: []*SiteCounts{}}
	perSite := map[int64]*SiteCounts{}
	dayAgo := svc.now().Add(-24 * time.Hour)
	for _, e := range res.Emails {
		em := Email{Time: e.Time, Source: SourceServer, To: e.To, Subject: e.Subject, Status: e.Status, Reason: e.Reason, Detail: e.Detail, Updated: e.Updated}
		if s, ok := byUser[e.User]; ok {
			em.Source, em.Site, em.SiteID = SourceSite, s.domain, s.id
		} else if strings.HasPrefix(e.MessageID, relay.TestPrefix) {
			em.Source = SourceTest
		}
		out.Emails = append(out.Emails, em)
		if e.Time.Before(dayAgo) {
			continue
		}
		out.Day.add(e.Status)
		if em.SiteID != 0 {
			c := perSite[em.SiteID]
			if c == nil {
				c = &SiteCounts{Site: em.Site, SiteID: em.SiteID}
				perSite[em.SiteID] = c
				out.BySite = append(out.BySite, c)
			}
			c.add(e.Status)
		}
	}
	return out, nil
}

// Test sends a short email to to through the email service. Its result shows in the log.
func (svc *Service) Test(ctx context.Context, to string) error {
	to = strings.TrimSpace(to)
	if at := strings.LastIndexByte(to, '@'); at > 0 {
		to = to[:at] + strings.ToLower(to[at:])
	}
	if err := relay.ValidAddress(to); err != nil {
		return err
	}
	if _, enabled, err := svc.load(ctx); err != nil {
		return err
	} else if !enabled {
		return fault.Invalid("turn on website email first")
	}
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	return svc.agent.Call(ctx, agentproto.OpMailTest, agentproto.MailTestParams{To: to, ID: relay.TestPrefix + hex.EncodeToString(b)}, nil)
}

// Retry tries every waiting email again now, instead of at the mail relay's next round.
func (svc *Service) Retry(ctx context.Context) error {
	return svc.agent.Call(ctx, agentproto.OpMailRetry, nil, nil)
}
