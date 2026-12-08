package api

import (
	"net/http"

	"github.com/onurbaydas/haznedar/internal/protect"
)

func init() { registerModule((*Server).protectRoutes) }

func (s *Server) protectRoutes(m *http.ServeMux, g func(http.HandlerFunc) http.HandlerFunc) {
	m.HandleFunc("GET /api/v1/tasks", g(func(w http.ResponseWriter, r *http.Request) { writeJSON(w, 200, s.App.Tasks()) }))
	m.HandleFunc("PUT /api/v1/tasks", g(s.saveTask))
	m.HandleFunc("DELETE /api/v1/tasks/{id}", g(func(w http.ResponseWriter, r *http.Request) {
		s.done(w, s.App.DeleteTask(r.PathValue("id")))
	}))
	m.HandleFunc("POST /api/v1/tasks/{id}/run", g(func(w http.ResponseWriter, r *http.Request) {
		s.done(w, s.App.RunTask(r.PathValue("id"), true))
	}))
	m.HandleFunc("POST /api/v1/tasks/{id}/stop", g(func(w http.ResponseWriter, r *http.Request) {
		s.done(w, s.App.StopTask(r.PathValue("id")))
	}))
	m.HandleFunc("GET /api/v1/tasks/{id}/runs/{start}", g(func(w http.ResponseWriter, r *http.Request) {
		run, ok := s.App.RunLog(r.PathValue("id"), r.PathValue("start"))
		if !ok {
			writeErr(w, 404, "no such run")
			return
		}
		writeJSON(w, 200, run)
	}))
	m.HandleFunc("GET /api/v1/tasks/{id}/backups", g(func(w http.ResponseWriter, r *http.Request) {
		v, err := s.App.BackupSnapshots(r.Context(), r.PathValue("id"))
		if err != nil {
			s.fail(w, err)
			return
		}
		writeJSON(w, 200, v)
	}))
	m.HandleFunc("POST /api/v1/tasks/{id}/backups/{snap}/restore", g(func(w http.ResponseWriter, r *http.Request) {
		dest, err := s.App.RestoreBackup(r.PathValue("id"), r.PathValue("snap"))
		if err != nil {
			s.fail(w, err)
			return
		}
		writeJSON(w, 202, map[string]string{"target": dest})
	}))
	m.HandleFunc("POST /api/v1/tasks/test-replication", g(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Share     string            `json:"share"`
			Replicate protect.Replicate `json:"replicate"`
		}
		if err := decode(r, &req); err != nil {
			s.fail(w, err)
			return
		}
		msg, err := s.App.TestReplication(r.Context(), req.Share, req.Replicate)
		if err != nil {
			s.fail(w, err)
			return
		}
		writeJSON(w, 200, map[string]string{"message": msg})
	}))

	m.HandleFunc("GET /api/v1/ssh", g(func(w http.ResponseWriter, r *http.Request) {
		k, err := s.App.SSH().PublicKey(r.Context())
		if err != nil {
			s.fail(w, err)
			return
		}
		writeJSON(w, 200, map[string]string{"publicKey": k})
	}))
	m.HandleFunc("POST /api/v1/ssh/scan", g(func(w http.ResponseWriter, r *http.Request) {
		var rm protect.Remote
		if err := decode(r, &rm); err != nil {
			s.fail(w, err)
			return
		}
		keys, fps, err := s.App.ServerKeys(r.Context(), rm)
		if err != nil {
			s.fail(w, err)
			return
		}
		writeJSON(w, 200, map[string]any{"keys": keys, "fingerprints": fps, "trusted": s.App.SSH().Trusted(rm)})
	}))
	m.HandleFunc("POST /api/v1/ssh/trust", g(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			protect.Remote
			Keys string `json:"keys"`
		}
		if err := decode(r, &req); err != nil {
			s.fail(w, err)
			return
		}
		s.done(w, s.App.TrustServer(req.Remote, req.Keys))
	}))

	m.HandleFunc("GET /api/v1/cloud", g(func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, 200, map[string]any{"accounts": s.App.CloudAccounts(), "types": protect.CloudTypes})
	}))
	m.HandleFunc("PUT /api/v1/cloud", g(func(w http.ResponseWriter, r *http.Request) {
		var c protect.CloudAccount
		if err := decode(r, &c); err != nil {
			s.fail(w, err)
			return
		}
		s.done(w, s.App.SaveCloudAccount(r.Context(), c))
	}))
	m.HandleFunc("POST /api/v1/cloud/{name}/test", g(func(w http.ResponseWriter, r *http.Request) {
		s.done(w, s.App.TestCloudAccount(r.Context(), r.PathValue("name")))
	}))
	m.HandleFunc("DELETE /api/v1/cloud/{name}", g(func(w http.ResponseWriter, r *http.Request) {
		s.done(w, s.App.DeleteCloudAccount(r.Context(), r.PathValue("name")))
	}))
}

func (s *Server) saveTask(w http.ResponseWriter, r *http.Request) {
	var t protect.Task
	if err := decode(r, &t); err != nil {
		s.fail(w, err)
		return
	}
	j, err := s.App.SaveTask(r.Context(), t, UserOf(r))
	if err != nil {
		s.fail(w, err)
		return
	}
	if j == nil {
		writeJSON(w, 200, map[string]bool{"ok": true})
		return
	}
	writeJSON(w, 202, j)
}

// done answers an action with no result: 200 {"ok":true}, or the error.
func (s *Server) done(w http.ResponseWriter, err error) {
	if err != nil {
		s.fail(w, err)
		return
	}
	writeJSON(w, 200, map[string]bool{"ok": true})
}
