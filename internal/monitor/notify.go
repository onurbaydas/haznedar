package monitor

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/tls"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"mime/quotedprintable"
	"net"
	"net/http"
	"net/mail"
	"net/smtp"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// Settings is how and when people are told about problems.
type Settings struct {
	Email       Email     `json:"email"`
	Webhooks    []Webhook `json:"webhooks"`
	MinSeverity string    `json:"minSeverity"` // warning (default) or critical
	RemindHours int       `json:"remindHours"` // repeat open critical alerts every … hours; 0: never
	Resolved    bool      `json:"resolved"`    // also say when a problem is gone
}

// Key makes Settings a store object (there is one).
func (Settings) Key() string { return "notify" }

// DefaultSettings: warnings and worse, a daily reminder of critical problems, resolved notes on.
func DefaultSettings() Settings {
	return Settings{MinSeverity: Warning, RemindHours: 24, Resolved: true}
}

// Email is an SMTP account Haznedar sends from.
type Email struct {
	Enabled  bool     `json:"enabled"`
	Host     string   `json:"host"`
	Port     int      `json:"port"`     // 587 (STARTTLS), 465 (TLS), 25
	Security string   `json:"security"` // starttls (default), tls, none
	User     string   `json:"user,omitempty"`
	Password string   `json:"password,omitempty"`
	From     string   `json:"from"`
	To       []string `json:"to"`
}

// Webhook formats: what the receiving service expects.
const (
	FormatJSON    = "json"    // Haznedar's own JSON (see Payload)
	FormatSlack   = "slack"   // Slack, Mattermost, Rocket.Chat incoming webhooks: {"text": …}
	FormatDiscord = "discord" // Discord webhooks: {"content": …}
	FormatNtfy    = "ntfy"    // ntfy: the text as body, title and priority in headers
	FormatGotify  = "gotify"  // Gotify: POST …/message with an application token
	// Telegram Bot API: URL is the API (https://api.telegram.org), Token the bot token,
	// Target the chat ID (sendMessage).
	FormatTelegram = "telegram"
	// Matrix client-server API: URL is the homeserver, Token an access token, Target the room
	// ID (!abc:example.org); the message is an m.room.message of type m.text.
	FormatMatrix = "matrix"
	// Pushover: URL is https://api.pushover.net/1/messages.json, Token the application
	// token, Target the user or group key.
	FormatPushover = "pushover"
)

// Webhook is an HTTP endpoint alerts are posted to.
type Webhook struct {
	Name   string `json:"name"`
	URL    string `json:"url"`
	Format string `json:"format"`
	Token  string `json:"token,omitempty"`  // Gotify application token, ntfy access token, Telegram bot token …
	Target string `json:"target,omitempty"` // Telegram chat ID, Matrix room ID, Pushover user key
}

// Validate checks settings before they are saved.
func (s Settings) Validate() error {
	if s.MinSeverity != Warning && s.MinSeverity != Critical {
		return fmt.Errorf("minimum severity must be %q or %q", Warning, Critical)
	}
	if s.RemindHours < 0 || s.RemindHours > 24*30 {
		return errors.New("reminders can repeat every 1 to 720 hours, or never (0)")
	}
	if e := s.Email; e.Enabled {
		if e.Host == "" || strings.ContainsAny(e.Host, " /:") {
			return errors.New("enter the mail server's host name (without port)")
		}
		if e.Port < 1 || e.Port > 65535 {
			return errors.New("the mail server port must be between 1 and 65535")
		}
		switch e.Security {
		case "starttls", "tls", "none":
		default:
			return errors.New("mail security must be starttls, tls or none")
		}
		if _, err := mail.ParseAddress(e.From); err != nil {
			return fmt.Errorf("the sender address %q is not valid", e.From)
		}
		if len(e.To) == 0 {
			return errors.New("enter at least one address to send alerts to")
		}
		for _, to := range e.To {
			if _, err := mail.ParseAddress(to); err != nil {
				return fmt.Errorf("the address %q is not valid", to)
			}
		}
		if e.User != "" && e.Security == "none" {
			return errors.New("the mail password would be sent unencrypted: use STARTTLS or TLS")
		}
	}
	names := map[string]bool{}
	for _, w := range s.Webhooks {
		if w.Name == "" || names[w.Name] {
			return errors.New("every webhook needs its own name")
		}
		names[w.Name] = true
		u, err := url.Parse(w.URL)
		if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" {
			return fmt.Errorf("webhook %s: the address must start with https:// or http://", w.Name)
		}
		switch w.Format {
		case FormatJSON, FormatSlack, FormatDiscord, FormatNtfy, FormatGotify:
		case FormatTelegram, FormatMatrix, FormatPushover:
			if w.Target == "" {
				return fmt.Errorf("webhook %s: enter the %s", w.Name, map[string]string{
					FormatTelegram: "chat ID", FormatMatrix: "room ID", FormatPushover: "user key"}[w.Format])
			}
			if w.Format == FormatTelegram && strings.ContainsAny(w.Token, "/?#") {
				return fmt.Errorf("webhook %s: the bot token looks wrong", w.Name)
			}
		default:
			return fmt.Errorf("webhook %s: unknown format %q", w.Name, w.Format)
		}
		if w.Token == "" {
			switch w.Format {
			case FormatGotify, FormatPushover:
				return fmt.Errorf("webhook %s: it needs an application token", w.Name)
			case FormatTelegram:
				return fmt.Errorf("webhook %s: it needs the bot token", w.Name)
			case FormatMatrix:
				return fmt.Errorf("webhook %s: it needs an access token", w.Name)
			}
		}
	}
	return nil
}

// Message is one notification.
type Message struct {
	Host     string    `json:"host"`
	Time     time.Time `json:"time"`
	Event    string    `json:"event"`    // opened, changed, resolved, reminder, test
	Severity string    `json:"severity"` // the worst of the issues; "info" for resolved and test
	Title    string    `json:"title"`
	Issues   []Issue   `json:"issues"`
}

// Text is the message as plain text.
func (m Message) Text() string {
	var b strings.Builder
	for _, is := range m.Issues {
		fmt.Fprintf(&b, "%s: %s\n", is.Subject, is.Text)
	}
	if len(m.Issues) == 0 {
		b.WriteString(m.Title + "\n")
	}
	return strings.TrimSpace(b.String())
}

// Payload is the body of a "json" webhook.
type Payload struct {
	Source string `json:"source"` // always "haznedar"
	Message
	Text string `json:"text"`
}

// Sender delivers messages. HTTP is the client for webhooks (nil: a 15 s timeout client).
type Sender struct {
	HTTP *http.Client
}

// Send delivers m to every channel and returns one error per channel that failed.
func (sd Sender) Send(ctx context.Context, s Settings, m Message) []error {
	var errs []error
	if s.Email.Enabled {
		if err := sendMail(ctx, s.Email, m); err != nil {
			errs = append(errs, fmt.Errorf("e-mail: %w", err))
		}
	}
	for _, w := range s.Webhooks {
		if err := sd.post(ctx, w, m); err != nil {
			errs = append(errs, fmt.Errorf("webhook %s: %w", w.Name, err))
		}
	}
	return errs
}

// Configured says whether any channel is set up.
func (s Settings) Configured() bool { return s.Email.Enabled || len(s.Webhooks) > 0 }

func (sd Sender) post(ctx context.Context, w Webhook, m Message) error {
	text := m.Text()
	var body []byte
	ctype := "application/json"
	method, target := http.MethodPost, w.URL
	hdr := map[string]string{}
	switch w.Format {
	case FormatSlack:
		body, _ = json.Marshal(map[string]string{"text": "*" + m.Title + "*\n" + text})
	case FormatDiscord:
		c := "**" + m.Title + "**\n" + text
		if len(c) > 1900 { // Discord rejects content over 2000 characters
			c = c[:1900] + " …"
		}
		body, _ = json.Marshal(map[string]string{"content": c})
	case FormatNtfy:
		body, ctype = []byte(text), "text/plain; charset=utf-8"
		hdr["Title"] = m.Title
		hdr["Tags"] = "floppy_disk"
		switch m.Severity {
		case Critical:
			hdr["Priority"] = "urgent"
		case Warning:
			hdr["Priority"] = "high"
		default:
			hdr["Priority"] = "default"
		}
		if w.Token != "" {
			hdr["Authorization"] = "Bearer " + w.Token
		}
	case FormatGotify:
		prio := 2
		switch m.Severity {
		case Critical:
			prio = 8
		case Warning:
			prio = 5
		}
		body, _ = json.Marshal(map[string]any{"title": m.Title, "message": text, "priority": prio})
		hdr["X-Gotify-Key"] = w.Token
	case FormatTelegram:
		target = strings.TrimRight(w.URL, "/") + "/bot" + w.Token + "/sendMessage"
		c := m.Title + "\n" + text
		if len([]rune(c)) > 4000 { // Telegram's limit is 4096 characters
			c = string([]rune(c)[:4000]) + " …"
		}
		body, _ = json.Marshal(map[string]any{"chat_id": w.Target, "text": c})
	case FormatMatrix:
		id := make([]byte, 8)
		_, _ = rand.Read(id)
		method = http.MethodPut
		target = strings.TrimRight(w.URL, "/") + "/_matrix/client/v3/rooms/" + url.PathEscape(w.Target) +
			"/send/m.room.message/haznedar-" + hex.EncodeToString(id)
		body, _ = json.Marshal(map[string]string{"msgtype": "m.text", "body": m.Title + "\n" + text})
		hdr["Authorization"] = "Bearer " + w.Token
	case FormatPushover:
		prio := "-1"
		switch m.Severity {
		case Critical:
			prio = "1"
		case Warning:
			prio = "0"
		}
		c := text
		if len([]rune(c)) > 1000 { // Pushover's limit is 1024 characters
			c = string([]rune(c)[:1000]) + " …"
		}
		body = []byte(url.Values{"token": {w.Token}, "user": {w.Target}, "title": {firstRunes(m.Title, 250)},
			"message": {c}, "priority": {prio}}.Encode())
		ctype = "application/x-www-form-urlencoded"
	default:
		body, _ = json.Marshal(Payload{Source: "haznedar", Message: m, Text: text})
	}
	req, err := http.NewRequestWithContext(ctx, method, target, bytes.NewReader(body))
	if err != nil {
		return errors.New("the address is not valid")
	}
	req.Header.Set("Content-Type", ctype)
	req.Header.Set("User-Agent", "haznedar")
	for k, v := range hdr {
		req.Header.Set(k, v)
	}
	c := sd.HTTP
	if c == nil {
		c = &http.Client{Timeout: 15 * time.Second}
	}
	resp, err := c.Do(req)
	if err != nil {
		// The error names the URL, which carries the Telegram bot token: keep only the cause.
		var ue *url.Error
		if errors.As(err, &ue) {
			return ue.Err
		}
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode/100 != 2 {
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 300))
		return fmt.Errorf("the server answered %s: %s", resp.Status, strings.TrimSpace(string(b)))
	}
	return nil
}

// mailMessage builds the RFC 5322 message: UTF-8 text, quoted-printable.
func mailMessage(e Email, m Message) []byte {
	var b bytes.Buffer
	id := make([]byte, 12)
	_, _ = rand.Read(id)
	host := m.Host
	if host == "" {
		host = "haznedar"
	}
	fmt.Fprintf(&b, "From: %s\r\n", e.From)
	fmt.Fprintf(&b, "To: %s\r\n", strings.Join(e.To, ", "))
	fmt.Fprintf(&b, "Subject: %s\r\n", mime.QEncoding.Encode("utf-8", m.Title))
	fmt.Fprintf(&b, "Date: %s\r\n", m.Time.Format(time.RFC1123Z))
	fmt.Fprintf(&b, "Message-ID: <%s@%s>\r\n", hex.EncodeToString(id), host)
	b.WriteString("MIME-Version: 1.0\r\nContent-Type: text/plain; charset=utf-8\r\nContent-Transfer-Encoding: quoted-printable\r\n")
	b.WriteString("Auto-Submitted: auto-generated\r\n\r\n")
	qp := quotedprintable.NewWriter(&b)
	body := m.Text() + "\n\n-- \nHaznedar on " + host + "\n"
	_, _ = qp.Write([]byte(strings.ReplaceAll(body, "\n", "\r\n")))
	_ = qp.Close()
	return b.Bytes()
}

func sendMail(ctx context.Context, e Email, m Message) error {
	addr := net.JoinHostPort(e.Host, strconv.Itoa(e.Port))
	d := net.Dialer{Timeout: 15 * time.Second}
	tcfg := &tls.Config{ServerName: e.Host, MinVersion: tls.VersionTLS12}
	var conn net.Conn
	var err error
	if e.Security == "tls" {
		conn, err = (&tls.Dialer{NetDialer: &d, Config: tcfg}).DialContext(ctx, "tcp", addr)
	} else {
		conn, err = d.DialContext(ctx, "tcp", addr)
	}
	if err != nil {
		return err
	}
	if dl, ok := ctx.Deadline(); ok {
		_ = conn.SetDeadline(dl)
	} else {
		_ = conn.SetDeadline(time.Now().Add(60 * time.Second))
	}
	c, err := smtp.NewClient(conn, e.Host)
	if err != nil {
		conn.Close()
		return err
	}
	defer c.Close()
	if e.Security == "starttls" {
		if ok, _ := c.Extension("STARTTLS"); !ok {
			return errors.New("the mail server does not offer STARTTLS")
		}
		if err := c.StartTLS(tcfg); err != nil {
			return err
		}
	}
	if e.User != "" {
		// PlainAuth refuses to send the password over an unencrypted connection.
		if err := c.Auth(smtp.PlainAuth("", e.User, e.Password, e.Host)); err != nil {
			return err
		}
	}
	from, _ := mail.ParseAddress(e.From)
	if err := c.Mail(from.Address); err != nil {
		return err
	}
	for _, to := range e.To {
		a, _ := mail.ParseAddress(to)
		if err := c.Rcpt(a.Address); err != nil {
			return err
		}
	}
	wc, err := c.Data()
	if err != nil {
		return err
	}
	if _, err := wc.Write(mailMessage(e, m)); err != nil {
		return err
	}
	if err := wc.Close(); err != nil {
		return err
	}
	return c.Quit()
}

// Compose builds the message for a set of changes; ok is false when there is nothing to say.
func Compose(host string, s Settings, ch Changes, remind []Issue, t time.Time) (Message, bool) {
	keep := func(is []Issue) []Issue {
		var out []Issue
		for _, i := range is {
			if s.MinSeverity != Critical || i.Severity == Critical {
				out = append(out, i)
			}
		}
		return out
	}
	opened := keep(append(append([]Issue{}, ch.Opened...), ch.Changed...))
	var resolved []Issue
	if s.Resolved {
		resolved = keep(ch.Resolved)
	}
	remind = keep(remind)
	m := Message{Host: host, Time: t}
	switch {
	case len(opened) > 0:
		m.Event, m.Issues = "opened", opened
		m.Severity = worst(opened)
		m.Title = fmt.Sprintf("[%s] %s", host, title(opened, "problem"))
	case len(remind) > 0:
		m.Event, m.Issues, m.Severity = "reminder", remind, Critical
		m.Title = fmt.Sprintf("[%s] Still open: %s", host, title(remind, "problem"))
	case len(resolved) > 0:
		m.Event, m.Issues, m.Severity = "resolved", resolved, "info"
		m.Title = fmt.Sprintf("[%s] Resolved: %s", host, title(resolved, "problem"))
	default:
		return m, false
	}
	if m.Event == "opened" && len(resolved) > 0 {
		for _, r := range resolved {
			r.Text = "resolved"
			m.Issues = append(m.Issues, r)
		}
	}
	return m, true
}

func firstRunes(s string, n int) string {
	if r := []rune(s); len(r) > n {
		return string(r[:n])
	}
	return s
}

func worst(is []Issue) string {
	for _, i := range is {
		if i.Severity == Critical {
			return Critical
		}
	}
	return Warning
}

func title(is []Issue, noun string) string {
	if len(is) == 1 {
		return is[0].Subject + ": " + firstSentence(is[0].Text)
	}
	return fmt.Sprintf("%d %ss (%s, …)", len(is), noun, is[0].Subject)
}

func firstSentence(s string) string {
	if i := strings.Index(s, ". "); i > 0 && i < 100 {
		return s[:i+1]
	}
	if len(s) > 100 {
		return s[:100] + "…"
	}
	return s
}
