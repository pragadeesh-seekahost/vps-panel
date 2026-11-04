package alerts

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/mail"
	"net/smtp"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Message is what a notification says.
type Message struct {
	Server   string    `json:"server"`
	Rule     string    `json:"rule"`
	Subject  string    `json:"subject,omitempty"`
	Severity string    `json:"severity"`
	State    string    `json:"state"` // firing or resolved (or "test")
	Value    float64   `json:"value"`
	Text     string    `json:"message"`
	Time     time.Time `json:"time"`
}

func (m Message) title() string {
	switch m.State {
	case "resolved":
		return fmt.Sprintf("[%s] Resolved: %s", m.Server, m.Rule)
	case "test":
		return fmt.Sprintf("[%s] Test notification", m.Server)
	}
	return fmt.Sprintf("[%s] %s: %s", m.Server, strings.ToUpper(m.Severity), m.Rule)
}

func (m Message) body() string {
	return m.Text + "\n\nServer: " + m.Server + "\nTime: " + m.Time.UTC().Format(time.RFC1123)
}

// Notifier kinds and their configuration.
const (
	KindEmail    = "email"
	KindWebhook  = "webhook"
	KindSlack    = "slack"
	KindDiscord  = "discord"
	KindTelegram = "telegram"
)

// ChannelConfig holds every field any kind uses; only the kind's fields are set.
type ChannelConfig struct {
	// email
	Host     string   `json:"host,omitempty"`
	Port     int      `json:"port,omitempty"`
	Security string   `json:"security,omitempty"` // starttls, tls, none
	Username string   `json:"username,omitempty"`
	Password string   `json:"password,omitempty"`
	From     string   `json:"from,omitempty"`
	To       []string `json:"to,omitempty"`
	// webhook, slack, discord
	URL string `json:"url,omitempty"`
	// telegram
	BotToken string `json:"bot_token,omitempty"`
	ChatID   string `json:"chat_id,omitempty"`
}

var (
	hostname     = regexp.MustCompile(`^[a-zA-Z0-9.-]{1,253}$`)
	telegramTok  = regexp.MustCompile(`^[0-9]{3,20}:[A-Za-z0-9_-]{20,100}$`)
	telegramChat = regexp.MustCompile(`^-?[0-9]{1,20}$|^@[A-Za-z0-9_]{5,32}$`)
)

// Invalid is a validation message written for the panel user.
type Invalid string

func (e Invalid) Error() string { return string(e) }

func invalid(msg string) error { return Invalid(msg) }

// Validate checks the fields the kind needs.
func (c ChannelConfig) Validate(kind string) error {
	switch kind {
	case KindEmail:
		if !hostname.MatchString(c.Host) {
			return invalid("enter the SMTP server name, e.g. smtp.gmail.com")
		}
		if c.Port < 1 || c.Port > 65535 {
			return invalid("enter the SMTP port (usually 587 or 465)")
		}
		switch c.Security {
		case "starttls", "tls", "none":
		default:
			return invalid("security must be starttls, tls or none")
		}
		if _, err := mail.ParseAddress(c.From); err != nil {
			return invalid("enter a valid sender address")
		}
		if len(c.To) == 0 || len(c.To) > 10 {
			return invalid("enter 1 to 10 recipient addresses")
		}
		for _, to := range c.To {
			if _, err := mail.ParseAddress(to); err != nil || strings.ContainsAny(to, "\r\n") {
				return invalid(fmt.Sprintf("%q is not a valid email address", to))
			}
		}
		if strings.ContainsAny(c.From+c.Username, "\r\n") {
			return invalid("invalid characters")
		}
	case KindWebhook, KindSlack, KindDiscord:
		u, err := url.Parse(c.URL)
		if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" || len(c.URL) > 2000 {
			return invalid("enter a full http(s) webhook URL")
		}
		if kind == KindSlack && u.Host != "hooks.slack.com" {
			return invalid("Slack webhook URLs start with https://hooks.slack.com/")
		}
		if kind == KindDiscord && u.Host != "discord.com" && u.Host != "discordapp.com" {
			return invalid("Discord webhook URLs start with https://discord.com/api/webhooks/")
		}
	case KindTelegram:
		if !telegramTok.MatchString(c.BotToken) {
			return invalid("enter the bot token from @BotFather (looks like 123456:ABC-DEF…)")
		}
		if !telegramChat.MatchString(c.ChatID) {
			return invalid("enter the chat ID (a number, or @channelname)")
		}
	default:
		return invalid(fmt.Sprintf("unknown kind %q", kind))
	}
	return nil
}

// Redacted returns the config with secrets masked, for showing in the UI.
func (c ChannelConfig) Redacted() ChannelConfig {
	mask := func(s string) string {
		if s == "" {
			return ""
		}
		return "••••••"
	}
	r := c
	r.Password = mask(c.Password)
	r.BotToken = mask(c.BotToken)
	if u, err := url.Parse(c.URL); err == nil && c.URL != "" {
		r.URL = u.Scheme + "://" + u.Host + "/••••••"
	}
	return r
}

// Sender delivers a message through one configured channel.
type Sender interface {
	Send(ctx context.Context, kind string, c ChannelConfig, m Message) error
}

// DefaultSender talks SMTP and HTTP.
type DefaultSender struct {
	HTTP *http.Client
	// TelegramAPI overrides https://api.telegram.org (tests).
	TelegramAPI string
}

func (d DefaultSender) client() *http.Client {
	if d.HTTP != nil {
		return d.HTTP
	}
	return &http.Client{Timeout: 15 * time.Second}
}

func (d DefaultSender) postJSON(ctx context.Context, u string, v any) error {
	b, _ := json.Marshal(v)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, u, bytes.NewReader(b))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "skpanel-alerts")
	resp, err := d.client().Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 300))
		return fmt.Errorf("%s answered %d: %s", req.URL.Host, resp.StatusCode, strings.TrimSpace(string(body)))
	}
	return nil
}

func (d DefaultSender) Send(ctx context.Context, kind string, c ChannelConfig, m Message) error {
	text := m.title() + "\n" + m.body()
	switch kind {
	case KindWebhook:
		return d.postJSON(ctx, c.URL, m)
	case KindSlack:
		return d.postJSON(ctx, c.URL, map[string]string{"text": text})
	case KindDiscord:
		return d.postJSON(ctx, c.URL, map[string]string{"content": text})
	case KindTelegram:
		api := d.TelegramAPI
		if api == "" {
			api = "https://api.telegram.org"
		}
		return d.postJSON(ctx, api+"/bot"+c.BotToken+"/sendMessage", map[string]string{"chat_id": c.ChatID, "text": text})
	case KindEmail:
		return sendMail(ctx, c, m)
	}
	return fmt.Errorf("unknown kind %q", kind)
}

func sendMail(ctx context.Context, c ChannelConfig, m Message) error {
	addr := net.JoinHostPort(c.Host, strconv.Itoa(c.Port))
	dialer := &net.Dialer{Timeout: 15 * time.Second}
	var conn net.Conn
	var err error
	if c.Security == "tls" {
		conn, err = (&tls.Dialer{NetDialer: dialer, Config: &tls.Config{ServerName: c.Host, MinVersion: tls.VersionTLS12}}).DialContext(ctx, "tcp", addr)
	} else {
		conn, err = dialer.DialContext(ctx, "tcp", addr)
	}
	if err != nil {
		return err
	}
	if dl, ok := ctx.Deadline(); ok {
		_ = conn.SetDeadline(dl)
	}
	cl, err := smtp.NewClient(conn, c.Host)
	if err != nil {
		conn.Close()
		return err
	}
	defer cl.Close()
	if c.Security == "starttls" {
		if err := cl.StartTLS(&tls.Config{ServerName: c.Host, MinVersion: tls.VersionTLS12}); err != nil {
			return fmt.Errorf("starttls: %w", err)
		}
	}
	if c.Username != "" {
		if err := cl.Auth(smtp.PlainAuth("", c.Username, c.Password, c.Host)); err != nil {
			return fmt.Errorf("login: %w", err)
		}
	}
	from, _ := mail.ParseAddress(c.From)
	if err := cl.Mail(from.Address); err != nil {
		return err
	}
	for _, to := range c.To {
		a, _ := mail.ParseAddress(to)
		if err := cl.Rcpt(a.Address); err != nil {
			return err
		}
	}
	w, err := cl.Data()
	if err != nil {
		return err
	}
	msg := "From: " + c.From + "\r\nTo: " + strings.Join(c.To, ", ") + "\r\nSubject: " + m.title() +
		"\r\nDate: " + m.Time.UTC().Format(time.RFC1123Z) + "\r\nMIME-Version: 1.0\r\nContent-Type: text/plain; charset=utf-8\r\n\r\n" +
		strings.ReplaceAll(m.body(), "\n", "\r\n") + "\r\n"
	if _, err := io.WriteString(w, msg); err != nil {
		return err
	}
	if err := w.Close(); err != nil {
		return err
	}
	return cl.Quit()
}
