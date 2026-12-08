// Package api is Haznedar's HTTP interface: the JSON API under /api/v1 and the web UI. Every
// request is authenticated (session cookie + CSRF header, or an API token, or root over the
// local socket) and every action goes through the app layer.
package api

import (
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"log/slog"
	"net"
	"net/http"
	"path"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/onurbaydas/haznedar/internal/app"
	"github.com/onurbaydas/haznedar/internal/audit"
	"github.com/onurbaydas/haznedar/internal/auth"
)

// Server serves the API and the UI.
type Server struct {
	App  *app.App
	Auth *auth.Manager
	UI   fs.FS // the built web UI; nil serves a short notice
	Log  *slog.Logger
	mux  *http.ServeMux

	auditOnce sync.Once
	auditLog  *audit.Log
}

// Audit returns the audit log, kept in the state directory.
func (s *Server) Audit() *audit.Log {
	s.auditOnce.Do(func() { s.auditLog = audit.New(filepath.Join(s.App.StateDir, "audit.log")) })
	return s.auditLog
}

type statusWriter struct {
	http.ResponseWriter
	status int
}

func (w *statusWriter) WriteHeader(code int) { w.status = code; w.ResponseWriter.WriteHeader(code) }

// record runs h and writes the request to the audit log when it may change something.
func (s *Server) record(h http.HandlerFunc, w http.ResponseWriter, r *http.Request, user, from string) {
	if r.Method == http.MethodGet || r.Method == http.MethodHead {
		h(w, r)
		return
	}
	sw := &statusWriter{ResponseWriter: w, status: 200}
	h(sw, r)
	if err := s.Audit().Add(audit.Entry{User: user, From: from, Action: r.Method + " " + r.URL.Path, Status: sw.status}); err != nil && s.Log != nil {
		s.Log.Warn("audit log", "error", err)
	}
}

type ctxKey int

const userKey ctxKey = 1

// UserOf returns the signed-in user of a request.
func UserOf(r *http.Request) string {
	u, _ := r.Context().Value(userKey).(string)
	return u
}

// Handler builds the router.
func (s *Server) Handler() http.Handler {
	s.mux = http.NewServeMux()
	s.routes()
	return s.secure(s.mux)
}

func (s *Server) secure(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("X-Frame-Options", "DENY")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("Cross-Origin-Opener-Policy", "same-origin")
		h.Set("Permissions-Policy", "camera=(), microphone=(), geolocation=()")
		h.Set("Content-Security-Policy", "default-src 'self'; img-src 'self' data:; style-src 'self' 'unsafe-inline'; script-src 'self'; connect-src 'self'; frame-ancestors 'none'; base-uri 'none'; form-action 'self'")
		if r.TLS != nil {
			h.Set("Strict-Transport-Security", "max-age=31536000")
		}
		next.ServeHTTP(w, r)
	})
}

// guard requires a signed-in administrator. Cookie sessions must send the CSRF token in the
// X-CSRF-Token header on anything but GET/HEAD; API tokens (Authorization: Bearer) and the
// local root socket do not use cookies and need none.
func (s *Server) guard(h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if u, ok := r.Context().Value(userKey).(string); ok && u != "" {
			s.record(h, w, r, u, "local") // local socket, already authenticated by peer credentials
			return
		}
		if bearer, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer "); ok {
			u, ok := s.Auth.CheckToken(strings.TrimSpace(bearer))
			if !ok || !s.Auth.IsAdmin(u) {
				writeErr(w, http.StatusUnauthorized, "invalid API token")
				return
			}
			s.record(h, w, r.WithContext(context.WithValue(r.Context(), userKey, u)), u, clientAddr(r)+" (API token)")
			return
		}
		c, err := r.Cookie(sessionCookie)
		if err != nil {
			writeErr(w, http.StatusUnauthorized, "sign in first")
			return
		}
		sess, ok := s.Auth.Session(c.Value)
		if !ok {
			writeErr(w, http.StatusUnauthorized, "your session has ended; sign in again")
			return
		}
		if r.Method != http.MethodGet && r.Method != http.MethodHead && r.Header.Get("X-CSRF-Token") != sess.CSRF {
			writeErr(w, http.StatusForbidden, "missing or wrong CSRF token")
			return
		}
		s.record(h, w, r.WithContext(context.WithValue(r.Context(), userKey, sess.User)), sess.User, clientAddr(r))
	}
}

// WithUser marks requests from the local root socket as authenticated.
func WithUser(h http.Handler, user string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), userKey, user)))
	})
}

const sessionCookie = "hz_session"

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}

// fail maps an error to a response: request problems are 400 with their message, everything
// else is 500 with the message too (an admin tool must say what went wrong).
func (s *Server) fail(w http.ResponseWriter, err error) {
	var ue *app.UserError
	if errors.As(err, &ue) {
		writeErr(w, http.StatusBadRequest, ue.Msg)
		return
	}
	s.Log.Error("request failed", "err", err)
	writeErr(w, http.StatusInternalServerError, err.Error())
}

func decode(r *http.Request, v any) error {
	dec := json.NewDecoder(http.MaxBytesReader(nil, r.Body, 1<<20))
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		return &app.UserError{Msg: "the request is not valid JSON for this action: " + err.Error()}
	}
	return nil
}

// ui serves the single-page app: real files as they are, every other path gets index.html.
func (s *Server) ui(w http.ResponseWriter, r *http.Request) {
	if s.UI == nil {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		_, _ = w.Write([]byte("Haznedar is running. This build has no web interface; use the API or the haznedar command.\n"))
		return
	}
	p := strings.TrimPrefix(path.Clean(r.URL.Path), "/")
	if p == "" {
		p = "index.html"
	}
	if st, err := fs.Stat(s.UI, p); err != nil || st.IsDir() {
		p = "index.html"
	}
	if strings.HasPrefix(p, "assets/") {
		w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
	} else {
		w.Header().Set("Cache-Control", "no-cache")
	}
	http.ServeFileFS(w, r, s.UI, p)
}

func clientAddr(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		if r.RemoteAddr == "" || r.RemoteAddr == "@" {
			return "local" // the root socket (unix sockets have no address)
		}
		return r.RemoteAddr
	}
	return host
}

var startTime = time.Now()
