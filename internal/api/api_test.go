package api

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/onurbaydas/haznedar/internal/app"
	"github.com/onurbaydas/haznedar/internal/auth"
	"github.com/onurbaydas/haznedar/internal/engine"
	"github.com/onurbaydas/haznedar/internal/jobs"
	"github.com/onurbaydas/haznedar/internal/platform"
	"github.com/onurbaydas/haznedar/internal/store"
	"github.com/onurbaydas/haznedar/internal/sysrun"
)

type onePassword struct{}

func (onePassword) Authenticate(_ context.Context, u, p string) error {
	if u == "root" && p == "right" {
		return nil
	}
	return auth.ErrBadCredentials
}

func newTestServer(t *testing.T) *httptest.Server {
	t.Helper()
	dir := t.TempDir()
	h := &platform.Host{OS: platform.OSRelease{ID: "debian", Family: platform.Debian, Pretty: "Debian 13"}, Runner: sysrun.NewFake()}
	e, err := engine.New(h, dir+"/engine")
	if err != nil {
		t.Fatal(err)
	}
	st, _ := store.Open(dir)
	a := &app.App{Host: h, Engine: e, Store: st, Jobs: jobs.New(e, dir), StateDir: dir}
	am, _ := auth.NewManager(onePassword{}, dir)
	s := &Server{App: a, Auth: am, Log: slog.New(slog.NewTextHandler(io.Discard, nil))}
	return httptest.NewServer(s.Handler())
}

func TestGuardAndCSRF(t *testing.T) {
	srv := newTestServer(t)
	defer srv.Close()
	c := srv.Client()

	resp, _ := c.Get(srv.URL + "/api/v1/shares")
	if resp.StatusCode != 401 {
		t.Fatalf("unauthenticated read: %d", resp.StatusCode)
	}
	resp, _ = c.Post(srv.URL+"/api/v1/auth/login", "application/json", strings.NewReader(`{"user":"root","password":"wrong"}`))
	if resp.StatusCode != 401 {
		t.Fatalf("wrong password: %d", resp.StatusCode)
	}
	resp, _ = c.Post(srv.URL+"/api/v1/auth/login", "application/json", strings.NewReader(`{"user":"root","password":"right"}`))
	if resp.StatusCode != 200 {
		t.Fatalf("login: %d", resp.StatusCode)
	}
	var login struct{ CSRF string }
	json.NewDecoder(resp.Body).Decode(&login)
	cookie := resp.Cookies()[0]
	if !cookie.HttpOnly || cookie.SameSite != http.SameSiteStrictMode {
		t.Fatal("session cookie must be HttpOnly and SameSite=Strict")
	}

	req, _ := http.NewRequest("GET", srv.URL+"/api/v1/shares", nil)
	req.AddCookie(cookie)
	resp, _ = c.Do(req)
	if resp.StatusCode != 200 {
		t.Fatalf("read with session: %d", resp.StatusCode)
	}
	req, _ = http.NewRequest("POST", srv.URL+"/api/v1/auth/tokens", strings.NewReader(`{"name":"x"}`))
	req.AddCookie(cookie)
	resp, _ = c.Do(req)
	if resp.StatusCode != 403 {
		t.Fatalf("write without CSRF header: %d", resp.StatusCode)
	}
	req, _ = http.NewRequest("POST", srv.URL+"/api/v1/auth/tokens", strings.NewReader(`{"name":"x"}`))
	req.AddCookie(cookie)
	req.Header.Set("X-CSRF-Token", login.CSRF)
	resp, _ = c.Do(req)
	if resp.StatusCode != 201 {
		t.Fatalf("write with CSRF header: %d", resp.StatusCode)
	}
	var tok struct{ Secret string }
	json.NewDecoder(resp.Body).Decode(&tok)

	req, _ = http.NewRequest("GET", srv.URL+"/api/v1/shares", nil)
	req.Header.Set("Authorization", "Bearer "+tok.Secret)
	resp, _ = c.Do(req)
	if resp.StatusCode != 200 {
		t.Fatalf("API token: %d", resp.StatusCode)
	}
	req, _ = http.NewRequest("GET", srv.URL+"/api/v1/shares", nil)
	req.Header.Set("Authorization", "Bearer hzt_forged")
	resp, _ = c.Do(req)
	if resp.StatusCode != 401 {
		t.Fatalf("forged token: %d", resp.StatusCode)
	}
	if resp.Header.Get("Content-Security-Policy") == "" || resp.Header.Get("X-Frame-Options") != "DENY" {
		t.Fatal("security headers missing")
	}
}

func TestUnknownFieldsRejected(t *testing.T) {
	srv := newTestServer(t)
	defer srv.Close()
	resp, _ := srv.Client().Post(srv.URL+"/api/v1/auth/login", "application/json", strings.NewReader(`{"user":"root","password":"right","admin":true}`))
	if resp.StatusCode == 200 {
		t.Fatal("request with unknown field accepted")
	}
}
