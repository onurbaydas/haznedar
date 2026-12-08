package api

import (
	"net/http"

	"github.com/onurbaydas/haznedar/internal/jobs"
)

func init() { registerModule((*Server).quotaRoutes) }

func (s *Server) quotaRoutes(m *http.ServeMux, g func(http.HandlerFunc) http.HandlerFunc) {
	m.HandleFunc("GET /api/v1/quotas", g(func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, 200, s.App.QuotaTargets(r.Context()))
	}))
	m.HandleFunc("PUT /api/v1/quotas", g(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Target string `json:"target"`
			Kind   string `json:"kind"`
			Name   string `json:"name"`
			Limit  int64  `json:"limit"`
		}
		if err := decode(r, &req); err != nil {
			s.fail(w, err)
			return
		}
		if err := s.App.SetQuota(r.Context(), req.Target, req.Kind, req.Name, req.Limit); err != nil {
			s.fail(w, err)
			return
		}
		writeJSON(w, 200, s.App.QuotaTargets(r.Context()))
	}))
	m.HandleFunc("POST /api/v1/pools/{name}/quotas", g(func(w http.ResponseWriter, r *http.Request) {
		s.startJob(w, func() (*jobs.Job, error) {
			return s.App.EnableQuotas(r.Context(), r.PathValue("name"), UserOf(r), false)
		})
	}))
}
