package api

import (
	"net/http"

	"github.com/onurbaydas/haznedar/internal/jobs"
	"github.com/onurbaydas/haznedar/internal/storage"
)

func init() { registerModule((*Server).poolOpsRoutes) }

func (s *Server) poolOpsRoutes(m *http.ServeMux, g func(http.HandlerFunc) http.HandlerFunc) {
	m.HandleFunc("POST /api/v1/pools/{name}/disks/check", g(s.checkDiskChange))
	m.HandleFunc("POST /api/v1/pools/{name}/disks", g(s.changeDisks))
	m.HandleFunc("POST /api/v1/pools/{name}/grow", g(s.growPool))
	m.HandleFunc("POST /api/v1/pools/{name}/mount-degraded", g(s.mountDegraded))
	m.HandleFunc("GET /api/v1/adoptable", g(s.adoptable))
	m.HandleFunc("POST /api/v1/pools/adopt", g(s.adoptPool))
}

func (s *Server) checkDiskChange(w http.ResponseWriter, r *http.Request) {
	var c storage.DiskChange
	if err := decode(r, &c); err != nil {
		s.fail(w, err)
		return
	}
	what, err := s.App.CheckDiskChange(r.Context(), r.PathValue("name"), c)
	if err != nil {
		s.fail(w, err)
		return
	}
	writeJSON(w, 200, map[string]string{"what": what})
}

func (s *Server) changeDisks(w http.ResponseWriter, r *http.Request) {
	var c storage.DiskChange
	if err := decode(r, &c); err != nil {
		s.fail(w, err)
		return
	}
	s.startJob(w, func() (*jobs.Job, error) {
		return s.App.ChangeDisks(r.Context(), r.PathValue("name"), c, UserOf(r), false)
	})
}

func (s *Server) growPool(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Passphrase string `json:"passphrase"`
	}
	if r.ContentLength > 0 {
		if err := decode(r, &req); err != nil {
			s.fail(w, err)
			return
		}
	}
	grew, err := s.App.GrowPool(r.Context(), r.PathValue("name"), req.Passphrase)
	if err != nil {
		s.fail(w, err)
		return
	}
	writeJSON(w, 200, map[string]bool{"grew": grew})
}

func (s *Server) mountDegraded(w http.ResponseWriter, r *http.Request) {
	if err := s.App.MountDegraded(r.Context(), r.PathValue("name")); err != nil {
		s.fail(w, err)
		return
	}
	writeJSON(w, 200, map[string]bool{"mounted": true})
}

func (s *Server) adoptable(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, 200, s.App.Adoptable(r.Context()))
}

func (s *Server) adoptPool(w http.ResponseWriter, r *http.Request) {
	var req storage.AdoptRequest
	if err := decode(r, &req); err != nil {
		s.fail(w, err)
		return
	}
	s.startJob(w, func() (*jobs.Job, error) { return s.App.AdoptPool(r.Context(), req, UserOf(r), false) })
}
