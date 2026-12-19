package monitor

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/onurbaydas/haznedar/internal/storage"
)

func TestPoolIssues(t *testing.T) {
	p := storage.PoolStatus{Pool: storage.Pool{Name: "tank"}, Health: "degraded", Problems: []string{"1 disk(s) missing from the array"}, Size: 100, Used: 96}
	is := PoolIssues(p)
	if len(is) != 2 || is[0].ID != "pool:tank:health" || is[0].Severity != Critical || is[1].ID != "pool:tank:full" || is[1].Severity != Critical {
		t.Fatalf("%+v", is)
	}
	ok := storage.PoolStatus{Pool: storage.Pool{Name: "tank"}, Health: "online", Size: 100, Used: 86}
	if is := PoolIssues(ok); len(is) != 1 || is[0].Severity != Warning {
		t.Fatalf("85%%+ full: %+v", is)
	}
	errs := storage.PoolStatus{Pool: storage.Pool{Name: "tank"}, Health: "online", Problems: []string{"data errors: 3 data errors"}}
	if is := PoolIssues(errs); len(is) != 1 || is[0].ID != "pool:tank:errors" {
		t.Fatalf("errors: %+v", is)
	}
	if is := PoolIssues(storage.PoolStatus{Pool: storage.Pool{Name: "x"}, Health: "rebuilding"}); len(is) != 0 {
		t.Fatalf("rebuilding is not an alert: %+v", is)
	}
}

func TestTrack(t *testing.T) {
	t0 := time.Date(2026, 12, 7, 10, 0, 0, 0, time.UTC)
	w := Issue{ID: "pool:tank:full", Severity: Warning, Subject: "pool tank", Text: "86% full"}
	d := Issue{ID: "disk:SN1:smart", Severity: Critical, Subject: "disk sdb", Text: "failing"}
	open, ch := Track(nil, []Issue{w, d}, nil, t0)
	if len(ch.Opened) != 2 || len(open) != 2 {
		t.Fatalf("first look: %+v", ch)
	}
	// Same issues again: nothing new.
	open, ch = Track(open, []Issue{w, d}, nil, t0.Add(5*time.Minute))
	if !ch.Empty() || !open[w.ID].Since.Equal(t0) {
		t.Fatalf("second look: %+v", ch)
	}
	// The pool gets worse, the disk sleeps (not checked): changed, and the disk stays open.
	w2 := w
	w2.Severity = Critical
	open, ch = Track(open, []Issue{w2}, func(id string) bool { return strings.HasPrefix(id, "disk:") }, t0.Add(10*time.Minute))
	if len(ch.Changed) != 1 || len(ch.Resolved) != 0 || len(open) != 2 {
		t.Fatalf("worse + asleep: %+v %v", ch, open)
	}
	// Both gone.
	open, ch = Track(open, nil, nil, t0.Add(15*time.Minute))
	if len(ch.Resolved) != 2 || len(open) != 0 {
		t.Fatalf("resolved: %+v", ch)
	}
}

func TestReminders(t *testing.T) {
	t0 := time.Date(2026, 12, 7, 10, 0, 0, 0, time.UTC)
	open := map[string]Open{
		"a": {Issue: Issue{ID: "a", Severity: Critical}, Notified: t0},
		"b": {Issue: Issue{ID: "b", Severity: Warning}, Notified: t0},
		"c": {Issue: Issue{ID: "c", Severity: Critical}}, // never notified (no channel): no reminder
	}
	if r := Reminders(open, 24*time.Hour, t0.Add(23*time.Hour)); len(r) != 0 {
		t.Fatalf("too early: %v", r)
	}
	if r := Reminders(open, 24*time.Hour, t0.Add(24*time.Hour)); len(r) != 1 || r[0].ID != "a" {
		t.Fatalf("due: %v", r)
	}
	if r := Reminders(open, 0, t0.Add(100*time.Hour)); len(r) != 0 {
		t.Fatalf("off: %v", r)
	}
}

func TestCompose(t *testing.T) {
	now := time.Date(2026, 12, 7, 10, 0, 0, 0, time.UTC)
	s := DefaultSettings()
	w := Issue{ID: "pool:tank:full", Severity: Warning, Subject: "pool tank", Text: "The pool is 86% full."}
	m, ok := Compose("nas", s, Changes{Opened: []Issue{w}}, nil, now)
	if !ok || m.Severity != Warning || m.Title != "[nas] pool tank: The pool is 86% full." {
		t.Fatalf("%+v", m)
	}
	s.MinSeverity = Critical
	if _, ok := Compose("nas", s, Changes{Opened: []Issue{w}}, nil, now); ok {
		t.Fatal("warnings are filtered out at critical")
	}
	s = DefaultSettings()
	s.Resolved = false
	if _, ok := Compose("nas", s, Changes{Resolved: []Issue{w}}, nil, now); ok {
		t.Fatal("resolved notes are off")
	}
}

func TestValidate(t *testing.T) {
	s := DefaultSettings()
	if err := s.Validate(); err != nil {
		t.Fatal(err)
	}
	s.Email = Email{Enabled: true, Host: "smtp.example.org", Port: 587, Security: "none", User: "u", Password: "p", From: "nas@example.org", To: []string{"me@example.org"}}
	if s.Validate() == nil {
		t.Fatal("a password over an unencrypted connection must be refused")
	}
	s.Email.Security = "starttls"
	if err := s.Validate(); err != nil {
		t.Fatal(err)
	}
	s.Webhooks = []Webhook{{Name: "g", URL: "https://push.example.org/message", Format: FormatGotify}}
	if s.Validate() == nil {
		t.Fatal("gotify without a token")
	}
	s.Webhooks = []Webhook{{Name: "x", URL: "file:///etc/passwd", Format: FormatJSON}}
	if s.Validate() == nil {
		t.Fatal("non-HTTP webhook")
	}
}

func TestWebhookFormats(t *testing.T) {
	type got struct {
		hdr          http.Header
		body         string
		method, path string
	}
	var last got
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		last = got{r.Header.Clone(), string(b), r.Method, r.URL.EscapedPath()}
	}))
	defer srv.Close()
	m := Message{Host: "nas", Event: "opened", Severity: Critical, Title: "[nas] pool tank: degraded",
		Issues: []Issue{{ID: "pool:tank:health", Severity: Critical, Subject: "pool tank", Text: "degraded"}}}
	sd := Sender{HTTP: srv.Client()}
	cases := []struct {
		format string
		check  func(g got) bool
	}{
		{FormatJSON, func(g got) bool {
			var p Payload
			return json.Unmarshal([]byte(g.body), &p) == nil && p.Source == "haznedar" && p.Event == "opened" && len(p.Issues) == 1
		}},
		{FormatSlack, func(g got) bool {
			return strings.Contains(g.body, `"text":"*[nas] pool tank: degraded*\npool tank: degraded"`)
		}},
		{FormatDiscord, func(g got) bool { return strings.HasPrefix(g.body, `{"content":"**[nas]`) }},
		{FormatNtfy, func(g got) bool {
			return g.body == "pool tank: degraded" && g.hdr.Get("Title") == m.Title && g.hdr.Get("Priority") == "urgent" && g.hdr.Get("Authorization") == "Bearer tk"
		}},
		{FormatGotify, func(g got) bool {
			return g.hdr.Get("X-Gotify-Key") == "tk" && strings.Contains(g.body, `"priority":8`)
		}},
		{FormatTelegram, func(g got) bool {
			return g.path == "/bottk/sendMessage" && strings.Contains(g.body, `"chat_id":"!room:example.org"`) && strings.Contains(g.body, `"text":"[nas] pool tank: degraded\npool tank: degraded"`)
		}},
		{FormatMatrix, func(g got) bool {
			return g.method == "PUT" && strings.HasPrefix(g.path, "/_matrix/client/v3/rooms/%21room:example.org/send/m.room.message/haznedar-") &&
				g.hdr.Get("Authorization") == "Bearer tk" && strings.Contains(g.body, `"msgtype":"m.text"`)
		}},
		{FormatPushover, func(g got) bool {
			v, err := url.ParseQuery(g.body)
			return err == nil && v.Get("token") == "tk" && v.Get("user") == "!room:example.org" && v.Get("priority") == "1" && v.Get("message") == "pool tank: degraded"
		}},
	}
	for _, c := range cases {
		s := Settings{Webhooks: []Webhook{{Name: c.format, URL: srv.URL, Format: c.format, Token: "tk", Target: "!room:example.org"}}}
		if errs := sd.Send(context.Background(), s, m); len(errs) > 0 {
			t.Fatalf("%s: %v", c.format, errs)
		}
		if !c.check(last) {
			t.Fatalf("%s: %v %q", c.format, last.hdr, last.body)
		}
	}
}

func TestMailMessage(t *testing.T) {
	e := Email{From: "NAS <nas@example.org>", To: []string{"a@example.org", "b@example.org"}}
	m := Message{Host: "nas", Time: time.Date(2026, 12, 7, 10, 0, 0, 0, time.UTC), Title: "[nas] Havuz doluluğu: %95",
		Issues: []Issue{{Subject: "pool tank", Text: "The pool is 95% full."}}}
	b := string(mailMessage(e, m))
	for _, want := range []string{"From: NAS <nas@example.org>\r\n", "To: a@example.org, b@example.org\r\n",
		"Subject: =?utf-8?q?", "Content-Transfer-Encoding: quoted-printable\r\n", "\r\n\r\npool tank: The pool is 95% full.", "--=20\r\n"} {
		if !strings.Contains(b, want) {
			t.Fatalf("missing %q in\n%s", want, b)
		}
	}
}

func TestDue(t *testing.T) {
	at := func(d, h, m int) time.Time { return time.Date(2026, 12, d, h, m, 0, 0, time.UTC) }
	if !Due("weekly", time.Time{}, 2, at(7, 2, 0)) {
		t.Fatal("never run: due in its hour")
	}
	if Due("weekly", time.Time{}, 2, at(7, 3, 0)) {
		t.Fatal("outside its hour")
	}
	if Due("weekly", at(1, 2, 10), 2, at(7, 2, 30)) {
		t.Fatal("six days later")
	}
	if !Due("weekly", at(1, 2, 10), 2, at(8, 2, 5)) {
		t.Fatal("a week later, a few minutes earlier in the hour")
	}
	if Due("off", time.Time{}, 2, at(7, 2, 0)) {
		t.Fatal("off")
	}
}

// A failed Telegram request must not put the bot token (it is in the URL) into logs.
func TestWebhookErrorHidesToken(t *testing.T) {
	s := Settings{Webhooks: []Webhook{{Name: "tg", URL: "http://127.0.0.1:1", Format: FormatTelegram, Token: "123:SECRET", Target: "42"}}}
	errs := Sender{}.Send(context.Background(), s, Message{Title: "x"})
	if len(errs) != 1 || strings.Contains(errs[0].Error(), "SECRET") {
		t.Fatalf("errors: %v", errs)
	}
}

func TestValidateNeedsTarget(t *testing.T) {
	base := DefaultSettings()
	for _, f := range []string{FormatTelegram, FormatMatrix, FormatPushover} {
		base.Webhooks = []Webhook{{Name: f, URL: "https://example.org", Format: f, Token: "t"}}
		if base.Validate() == nil {
			t.Errorf("%s without a target was accepted", f)
		}
		base.Webhooks[0].Target = "x"
		if err := base.Validate(); err != nil {
			t.Errorf("%s: %v", f, err)
		}
	}
}
