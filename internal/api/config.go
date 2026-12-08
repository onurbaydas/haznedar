package api

import (
	"fmt"
	"net/http"
	"time"

	"github.com/onurbaydas/haznedar/internal/app"
	"github.com/onurbaydas/haznedar/internal/audit"
)

func init() { registerModule((*Server).configRoutes) }

func (s *Server) configRoutes(m *http.ServeMux, g func(http.HandlerFunc) http.HandlerFunc) {
	// GET, but it hands out the settings (with ?secrets=1 also passwords): recorded as well.
	m.HandleFunc("GET /api/v1/config/export", g(func(w http.ResponseWriter, r *http.Request) {
		secrets := r.URL.Query().Get("secrets") == "1"
		c := s.App.ExportConfig(secrets)
		_ = s.Audit().Add(audit.Entry{User: UserOf(r), From: clientAddr(r), Action: "GET " + r.URL.Path, Status: 200, Detail: fmt.Sprintf("secrets=%v", secrets)})
		w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="haznedar-%s-%s.json"`, c.Host, time.Now().Format("2006-01-02")))
		writeJSON(w, 200, c)
	}))
	m.HandleFunc("POST /api/v1/config/import", g(func(w http.ResponseWriter, r *http.Request) {
		r.Body = http.MaxBytesReader(w, r.Body, 16<<20)
		var c app.Config
		if err := decode(r, &c); err != nil {
			s.fail(w, err)
			return
		}
		steps, err := s.App.ImportConfig(r.Context(), c, UserOf(r))
		if err != nil {
			s.fail(w, err)
			return
		}
		writeJSON(w, 200, steps)
	}))
	m.HandleFunc("GET /api/v1/audit", g(func(w http.ResponseWriter, r *http.Request) {
		es := s.Audit().Entries()
		if r.URL.Query().Get("format") == "csv" {
			w.Header().Set("Content-Type", "text/csv; charset=utf-8")
			w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="haznedar-audit-%s.csv"`, time.Now().Format("2006-01-02")))
			_ = audit.CSV(w, es)
			return
		}
		// newest first, at most the last 1000 for the screen
		out := make([]audit.Entry, 0, min(len(es), 1000))
		for i := len(es) - 1; i >= 0 && len(out) < 1000; i-- {
			out = append(out, es[i])
		}
		writeJSON(w, 200, out)
	}))
}
