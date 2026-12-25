package agentproto

import "time"

const (
	OpMailStatus  = "mail.status"
	OpMailInstall = "mail.install"
	OpMailApply   = "mail.apply"
	OpMailLog     = "mail.log"
	OpMailTest    = "mail.test"
	OpMailRetry   = "mail.retry"
)

// MailRelay is the email service website email goes out through.
type MailRelay struct {
	Host     string `json:"host"`
	Port     int    `json:"port"`
	Security string `json:"security"`
	Username string `json:"username"`
	Password string `json:"password"`
	From     string `json:"from"`
}

type MailStatus struct {
	Installed bool `json:"installed"`
	// Foreign is a Postfix configuration the panel did not write, which turning website email on replaces.
	Foreign bool `json:"foreign,omitempty"`
	Running bool `json:"running"`
	Waiting int  `json:"waiting"`
}

// MailApplyParams turns website email on with Relay, or off without it.
type MailApplyParams struct {
	Relay *MailRelay `json:"relay,omitempty"`
}

type MailLogParams struct {
	Days int `json:"days"`
}

// MailEmail is what happened to one email for one recipient. User is the account that sent it;
// empty when it came in over SMTP on the loopback, or its first lines are older than the log.
type MailEmail struct {
	QueueID   string    `json:"queue_id"`
	Time      time.Time `json:"time"`
	User      string    `json:"user,omitempty"`
	MessageID string    `json:"message_id,omitempty"`
	Subject   string    `json:"subject,omitempty"`
	To        string    `json:"to"`
	Status    string    `json:"status"`
	Reason    string    `json:"reason,omitempty"`
	Detail    string    `json:"detail,omitempty"`
	Updated   time.Time `json:"updated"`
}

type MailLogResult struct {
	Emails []MailEmail `json:"emails"`
}

// MailTestParams sends a short email to To through the configured email service. ID becomes
// the message's Message-ID, so the panel can find it in the log.
type MailTestParams struct {
	To string `json:"to"`
	ID string `json:"id"`
}
