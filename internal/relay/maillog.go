package relay

import (
	"mime"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

// Line is one line of Postfix's log, as the journal keeps it.
type Line struct {
	Time  time.Time
	Ident string
	Text  string
}

// What happened to one email for one recipient.
const (
	StatusSent    = "sent"
	StatusWaiting = "waiting"
	StatusFailed  = "failed"
)

// Who handed an email to Postfix, besides a local account's uid.
const (
	UIDLoopback = -1 // SMTP on the loopback: an app, or any program on this server
	UIDUnknown  = -2 // its first lines are older than the log read
)

type Email struct {
	QueueID   string    `json:"queue_id"`
	Time      time.Time `json:"time"`
	UID       int       `json:"uid"`
	MessageID string    `json:"message_id"`
	Subject   string    `json:"subject"`
	To        string    `json:"to"`
	Status    string    `json:"status"`
	Reason    string    `json:"reason,omitempty"`
	Detail    string    `json:"detail,omitempty"`
	Updated   time.Time `json:"updated"`
}

type message struct {
	qid       string
	first     time.Time
	uid       int
	messageID string
	subject   string
	headerTo  string
	bounce    bool
	expired   bool
	rcpts     []*Email
	discarded map[string]bool
}

var (
	queueLine  = regexp.MustCompile(`^([0-9A-F]{6,15}): (.*)$`)
	pickupFrom = regexp.MustCompile(`^uid=(\d+) from=<`)
	subjectHdr = regexp.MustCompile(`^info: header Subject: (.*) from [^;]*; from=<[^>]*>(?: to=<([^>]*)>)?`)
	messageID  = regexp.MustCompile(`^message-id=<?([^>]*)>?$`)
	queueFrom  = regexp.MustCompile(`^from=<([^>]*)>, (size=|status=expired)`)
	delivery   = regexp.MustCompile(`^to=<([^>]*)>,(?: orig_to=<[^>]*>,)? relay=[^,]+, .*?status=(sent|deferred|bounced|expired) \((.*)\)$`)
	decoder    = new(mime.WordDecoder)
)

// Parse follows each email through the lines, oldest first, and returns one entry per email and
// recipient, newest first. Bounce notices Postfix makes itself and mail for this server's own
// accounts, which is discarded, are left out.
func Parse(lines []Line) []Email {
	msgs := map[string]*message{}
	var order []*message
	for _, l := range lines {
		m := queueLine.FindStringSubmatch(l.Text)
		if m == nil {
			continue
		}
		msg := msgs[m[1]]
		if msg == nil {
			msg = &message{qid: m[1], first: l.Time, uid: UIDUnknown, discarded: map[string]bool{}}
			msgs[m[1]] = msg
			order = append(order, msg)
		}
		msg.apply(l, m[2])
	}
	var out []Email
	for _, msg := range order {
		out = append(out, msg.emails()...)
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Time.After(out[j].Time) })
	return out
}

func (msg *message) apply(l Line, text string) {
	switch strings.TrimPrefix(l.Ident, "postfix/") {
	case "pickup":
		if m := pickupFrom.FindStringSubmatch(text); m != nil {
			msg.uid, _ = strconv.Atoi(m[1])
		}
	case "smtpd":
		if strings.HasPrefix(text, "client=") {
			msg.uid = UIDLoopback
		}
	case "cleanup":
		if m := subjectHdr.FindStringSubmatch(text); m != nil {
			msg.subject, msg.headerTo = decodeHeader(m[1]), m[2]
		} else if m := messageID.FindStringSubmatch(text); m != nil {
			msg.messageID = m[1]
		}
	case "qmgr":
		if m := queueFrom.FindStringSubmatch(text); m != nil {
			msg.bounce = msg.bounce || m[1] == ""
			msg.expired = msg.expired || m[2] == "status=expired"
		}
	default:
		if m := delivery.FindStringSubmatch(text); m != nil {
			msg.deliver(l, m[1], m[2], m[3])
		}
	}
}

func (msg *message) deliver(l Line, to, status, said string) {
	if l.Ident == "postfix/discard" {
		msg.discarded[to] = true
		return
	}
	e := msg.recipient(to)
	e.Updated = l.Time
	switch status {
	case "sent":
		e.Status, e.Reason, e.Detail = StatusSent, "", ""
	case "deferred":
		e.Status, e.Reason, e.Detail = StatusWaiting, Explain(said), said
	default:
		e.Status, e.Reason, e.Detail = StatusFailed, Explain(said), said
	}
}

func (msg *message) recipient(to string) *Email {
	for _, e := range msg.rcpts {
		if e.To == to {
			return e
		}
	}
	e := &Email{To: to, Status: StatusWaiting}
	msg.rcpts = append(msg.rcpts, e)
	return e
}

func (msg *message) emails() []Email {
	if msg.bounce {
		return nil
	}
	if len(msg.rcpts) == 0 && msg.headerTo != "" && !msg.discarded[msg.headerTo] {
		msg.recipient(msg.headerTo).Updated = msg.first
	}
	out := make([]Email, 0, len(msg.rcpts))
	for _, r := range msg.rcpts {
		e := *r
		e.QueueID, e.Time, e.UID, e.MessageID, e.Subject = msg.qid, msg.first, msg.uid, msg.messageID, msg.subject
		if msg.expired && e.Status == StatusWaiting {
			e.Status, e.Reason = StatusFailed, "Gave up after two days of trying. "+e.Reason
		}
		out = append(out, e)
	}
	return out
}

func decodeHeader(s string) string {
	if d, err := decoder.DecodeHeader(s); err == nil {
		return d
	}
	return s
}
