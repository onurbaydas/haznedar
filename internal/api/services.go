package api

import (
	"encoding/json"
	"net/http"

	"github.com/onurbaydas/haznedar/internal/iscsi"
	"github.com/onurbaydas/haznedar/internal/jobs"
)

func init() { registerModule((*Server).serviceRoutes) }

func (s *Server) serviceRoutes(m *http.ServeMux, g func(http.HandlerFunc) http.HandlerFunc) {
	m.HandleFunc("GET /api/v1/services", g(func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, 200, s.App.Services(r.Context()))
	}))
	m.HandleFunc("PUT /api/v1/services/{id}", g(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Enabled  bool            `json:"enabled"`
			Settings json.RawMessage `json:"settings"`
		}
		if err := decode(r, &req); err != nil {
			s.fail(w, err)
			return
		}
		s.startJob(w, func() (*jobs.Job, error) {
			return s.App.SaveService(r.Context(), r.PathValue("id"), req.Enabled, req.Settings, UserOf(r))
		})
	}))
	m.HandleFunc("GET /api/v1/iscsi", g(func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, 200, s.App.Volumes(r.Context()))
	}))
	m.HandleFunc("POST /api/v1/iscsi", g(func(w http.ResponseWriter, r *http.Request) {
		var v iscsi.Volume
		if err := decode(r, &v); err != nil {
			s.fail(w, err)
			return
		}
		s.startJob(w, func() (*jobs.Job, error) { return s.App.CreateVolume(r.Context(), v, UserOf(r)) })
	}))
	m.HandleFunc("DELETE /api/v1/iscsi/{name}", g(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		s.startJob(w, func() (*jobs.Job, error) {
			return s.App.DeleteVolume(r.PathValue("name"), q.Get("deleteData") == "1", q.Get("confirm"), UserOf(r))
		})
	}))
}
