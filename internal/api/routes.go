package api

import (
	"net/http"
	"os"
	"sync"
	"time"

	"github.com/onurbaydas/haznedar/internal/app"
	"github.com/onurbaydas/haznedar/internal/audit"
	"github.com/onurbaydas/haznedar/internal/auth"
	"github.com/onurbaydas/haznedar/internal/jobs"
	"github.com/onurbaydas/haznedar/internal/shares"
	"github.com/onurbaydas/haznedar/internal/snapshots"
	"github.com/onurbaydas/haznedar/internal/storage"
	"github.com/onurbaydas/haznedar/internal/users"
)

func (s *Server) routes() {
	m := s.mux
	g := s.guard
	m.HandleFunc("POST /api/v1/auth/login", s.login)
	m.HandleFunc("POST /api/v1/auth/logout", s.logout)
	m.HandleFunc("GET /api/v1/auth/me", g(s.me))
	m.HandleFunc("GET /api/v1/auth/tokens", g(s.listTokens))
	m.HandleFunc("POST /api/v1/auth/tokens", g(s.newToken))
	m.HandleFunc("DELETE /api/v1/auth/tokens/{id}", g(s.deleteToken))
	m.HandleFunc("POST /api/v1/auth/totp", g(s.totpBegin))
	m.HandleFunc("PUT /api/v1/auth/totp", g(s.totpConfirm))
	m.HandleFunc("DELETE /api/v1/auth/totp", g(s.totpOff))
	m.HandleFunc("GET /api/v1/auth/settings", g(s.authSettings))
	m.HandleFunc("PUT /api/v1/auth/settings", g(s.setAuthSettings))

	m.HandleFunc("GET /api/v1/system", g(s.system))
	m.HandleFunc("GET /api/v1/disks", g(s.disks))
	m.HandleFunc("GET /api/v1/disks/{name}/smart", g(s.diskSMART))
	m.HandleFunc("POST /api/v1/disks/{name}/selftest", g(s.diskSelfTest))

	m.HandleFunc("GET /api/v1/pools", g(s.pools))
	m.HandleFunc("POST /api/v1/pools/plan", g(s.planPool))
	m.HandleFunc("POST /api/v1/pools", g(s.createPool))
	m.HandleFunc("DELETE /api/v1/pools/{name}", g(s.removePool))

	m.HandleFunc("GET /api/v1/shares", g(s.listShares))
	m.HandleFunc("PUT /api/v1/shares/{name}", g(s.saveShare))
	m.HandleFunc("DELETE /api/v1/shares/{name}", g(s.deleteShare))
	m.HandleFunc("GET /api/v1/shares/{name}/snapshots", g(s.listSnapshots))
	m.HandleFunc("POST /api/v1/shares/{name}/snapshots", g(s.takeSnapshot))
	m.HandleFunc("DELETE /api/v1/shares/{name}/snapshots/{snap}", g(s.deleteSnapshot))
	m.HandleFunc("POST /api/v1/shares/{name}/snapshots/{snap}/restore", g(s.restoreSnapshot))
	m.HandleFunc("PUT /api/v1/shares/{name}/snapshot-policy", g(s.setSnapshotPolicy))

	m.HandleFunc("GET /api/v1/users", g(s.listUsers))
	m.HandleFunc("POST /api/v1/users", g(s.createUser))
	m.HandleFunc("PUT /api/v1/users/{name}/password", g(s.setPassword))
	m.HandleFunc("PUT /api/v1/users/{name}/groups", g(s.setGroups))
	m.HandleFunc("DELETE /api/v1/users/{name}", g(s.deleteUser))
	m.HandleFunc("POST /api/v1/groups", g(s.createGroup))
	m.HandleFunc("PUT /api/v1/groups/{name}/members", g(s.setMembers))
	m.HandleFunc("DELETE /api/v1/groups/{name}", g(s.deleteGroup))

	m.HandleFunc("GET /api/v1/jobs", g(s.listJobs))
	m.HandleFunc("GET /api/v1/jobs/{id}", g(s.getJob))
	m.HandleFunc("GET /api/v1/ledger", g(s.ledger))
	m.HandleFunc("GET /api/v1/commands", g(s.commands))

	s.extraRoutes(m, g)

	m.HandleFunc("GET /api/", func(w http.ResponseWriter, r *http.Request) { writeErr(w, http.StatusNotFound, "no such API endpoint") })
	m.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, 200, map[string]any{"ok": true, "version": app.Version})
	})
	m.HandleFunc("GET /", s.ui)
}

// --- auth ------------------------------------------------------------------------------------

func (s *Server) login(w http.ResponseWriter, r *http.Request) {
	var req struct {
		User     string `json:"user"`
		Password string `json:"password"`
		Code     string `json:"code"`
	}
	if err := decode(r, &req); err != nil {
		s.fail(w, err)
		return
	}
	sess, err := s.Auth.Login(r.Context(), req.User, req.Password, req.Code, clientAddr(r))
	if err != nil {
		status := http.StatusUnauthorized
		if err == auth.ErrLocked {
			status = http.StatusTooManyRequests
		}
		needs := s.Auth.NeedsTOTP(req.User) && req.Code == ""
		s.Log.Warn("sign-in refused", "user", req.User, "from", clientAddr(r), "reason", err.Error())
		_ = s.Audit().Add(audit.Entry{User: req.User, From: clientAddr(r), Action: "sign-in refused", Status: status, Detail: err.Error()})
		writeJSON(w, status, map[string]any{"error": err.Error(), "needsCode": needs})
		return
	}
	s.Log.Info("signed in", "user", sess.User, "from", clientAddr(r))
	_ = s.Audit().Add(audit.Entry{User: sess.User, From: clientAddr(r), Action: "sign-in", Status: 200})
	http.SetCookie(w, &http.Cookie{Name: sessionCookie, Value: sess.Token, Path: "/", HttpOnly: true, Secure: true, SameSite: http.SameSiteStrictMode})
	writeJSON(w, 200, map[string]any{"user": sess.User, "csrf": sess.CSRF})
}

func (s *Server) logout(w http.ResponseWriter, r *http.Request) {
	if c, err := r.Cookie(sessionCookie); err == nil {
		s.Auth.Logout(c.Value)
	}
	http.SetCookie(w, &http.Cookie{Name: sessionCookie, Value: "", Path: "/", MaxAge: -1, HttpOnly: true, Secure: true, SameSite: http.SameSiteStrictMode})
	writeJSON(w, 200, map[string]bool{"ok": true})
}

func (s *Server) me(w http.ResponseWriter, r *http.Request) {
	out := map[string]any{"user": UserOf(r), "totp": s.Auth.NeedsTOTP(UserOf(r))}
	if c, err := r.Cookie(sessionCookie); err == nil {
		if sess, ok := s.Auth.Session(c.Value); ok {
			out["csrf"] = sess.CSRF
		}
	}
	writeJSON(w, 200, out)
}

func (s *Server) listTokens(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, 200, s.Auth.Tokens())
}

func (s *Server) newToken(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name string `json:"name"`
	}
	if err := decode(r, &req); err != nil || req.Name == "" {
		writeErr(w, 400, "give the token a name (what will use it?)")
		return
	}
	t, secret, err := s.Auth.NewToken(UserOf(r), req.Name)
	if err != nil {
		s.fail(w, err)
		return
	}
	writeJSON(w, 201, map[string]any{"token": t, "secret": secret})
}

func (s *Server) deleteToken(w http.ResponseWriter, r *http.Request) {
	if err := s.Auth.DeleteToken(r.PathValue("id")); err != nil {
		s.fail(w, err)
		return
	}
	writeJSON(w, 200, map[string]bool{"ok": true})
}

// pending second-factor secrets waiting for their first code, per user.
var (
	pendingMu   sync.Mutex
	pendingTOTP = map[string]string{}
)

func (s *Server) totpBegin(w http.ResponseWriter, r *http.Request) {
	secret := auth.NewTOTPSecret()
	pendingMu.Lock()
	pendingTOTP[UserOf(r)] = secret
	pendingMu.Unlock()
	host, _ := os.Hostname()
	writeJSON(w, 200, map[string]string{"secret": secret, "uri": auth.TOTPURI(secret, UserOf(r), host)})
}

func (s *Server) totpConfirm(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Code string `json:"code"`
	}
	if err := decode(r, &req); err != nil {
		s.fail(w, err)
		return
	}
	pendingMu.Lock()
	secret := pendingTOTP[UserOf(r)]
	pendingMu.Unlock()
	if secret == "" || !auth.VerifyTOTP(secret, req.Code, time.Now()) {
		writeErr(w, 400, "the code does not match; check the time on your phone and try again")
		return
	}
	pendingMu.Lock()
	delete(pendingTOTP, UserOf(r))
	pendingMu.Unlock()
	if err := s.Auth.SetTOTP(UserOf(r), secret); err != nil {
		s.fail(w, err)
		return
	}
	writeJSON(w, 200, map[string]bool{"ok": true})
}

func (s *Server) totpOff(w http.ResponseWriter, r *http.Request) {
	if err := s.Auth.SetTOTP(UserOf(r), ""); err != nil {
		s.fail(w, err)
		return
	}
	writeJSON(w, 200, map[string]bool{"ok": true})
}

func (s *Server) authSettings(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, 200, map[string]any{"adminGroups": s.Auth.AdminGroups(), "pam": auth.SystemAvailable})
}

func (s *Server) setAuthSettings(w http.ResponseWriter, r *http.Request) {
	var req struct {
		AdminGroups []string `json:"adminGroups"`
	}
	if err := decode(r, &req); err != nil {
		s.fail(w, err)
		return
	}
	for _, g := range req.AdminGroups {
		if users.ValidName(g) != nil {
			writeErr(w, 400, "invalid group name "+g)
			return
		}
	}
	if err := s.Auth.SetAdminGroups(req.AdminGroups); err != nil {
		s.fail(w, err)
		return
	}
	writeJSON(w, 200, map[string]bool{"ok": true})
}

// --- system, disks, pools --------------------------------------------------------------------

func (s *Server) system(w http.ResponseWriter, r *http.Request) {
	host, _ := os.Hostname()
	writeJSON(w, 200, map[string]any{
		"hostname": host, "version": app.Version, "host": s.App.Host, "pools": s.App.PoolCapabilities(),
		"uptime": time.Since(startTime).Seconds(), "features": s.App.Features(),
	})
}

func (s *Server) disks(w http.ResponseWriter, r *http.Request) {
	d, err := s.App.Disks(r.Context())
	if err != nil {
		s.fail(w, err)
		return
	}
	writeJSON(w, 200, d)
}

func (s *Server) diskSMART(w http.ResponseWriter, r *http.Request) {
	h := storage.SMART(r.Context(), s.App.Host.Runner, "/dev/"+r.PathValue("name"))
	writeJSON(w, 200, h)
}

func (s *Server) diskSelfTest(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Kind string `json:"kind"`
	}
	_ = decode(r, &req)
	if err := storage.SelfTest(r.Context(), s.App.Host.Runner, "/dev/"+r.PathValue("name"), req.Kind); err != nil {
		s.fail(w, err)
		return
	}
	writeJSON(w, 202, map[string]bool{"started": true})
}

func (s *Server) pools(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, 200, s.App.Pools(r.Context()))
}

func (s *Server) planPool(w http.ResponseWriter, r *http.Request) {
	var req storage.PoolRequest
	if err := decode(r, &req); err != nil {
		s.fail(w, err)
		return
	}
	full, plan, err := s.App.PlanPool(r.Context(), req)
	if err != nil {
		writeJSON(w, 400, map[string]any{"error": err.Error(), "request": full})
		return
	}
	full.Passphrase = ""
	var smallest int64
	if ds, err := storage.ListDisks(r.Context(), s.App.Host.Runner); err == nil {
		for _, d := range ds {
			for _, n := range full.Disks {
				if d.Name == n && (smallest == 0 || d.Size < smallest) {
					smallest = d.Size
				}
			}
		}
	}
	writeJSON(w, 200, map[string]any{
		"request": full, "steps": plan.Steps, "usable": storage.Usable(full.Type, full.Layout, len(full.Disks), smallest),
		"explain": storage.Explain(full.Type, full.Layout, len(full.Disks)), "layouts": storage.Layouts(full.Type),
	})
}

func (s *Server) createPool(w http.ResponseWriter, r *http.Request) {
	var req storage.PoolRequest
	if err := decode(r, &req); err != nil {
		s.fail(w, err)
		return
	}
	s.startJob(w, func() (*jobs.Job, error) { return s.App.CreatePool(r.Context(), req, UserOf(r), false) })
}

func (s *Server) removePool(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	s.startJob(w, func() (*jobs.Job, error) {
		return s.App.RemovePool(r.Context(), r.PathValue("name"), q.Get("destroy") == "1", q.Get("confirm"), UserOf(r))
	})
}

func (s *Server) startJob(w http.ResponseWriter, f func() (*jobs.Job, error)) {
	j, err := f()
	if err != nil {
		s.fail(w, err)
		return
	}
	writeJSON(w, 202, j)
}

// --- shares ----------------------------------------------------------------------------------

func (s *Server) listShares(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, 200, s.App.Shares())
}

func (s *Server) saveShare(w http.ResponseWriter, r *http.Request) {
	var sh shares.Share
	if err := decode(r, &sh); err != nil {
		s.fail(w, err)
		return
	}
	sh.Name = r.PathValue("name")
	s.startJob(w, func() (*jobs.Job, error) { return s.App.SaveShare(r.Context(), sh, UserOf(r), false) })
}

func (s *Server) deleteShare(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	s.startJob(w, func() (*jobs.Job, error) {
		return s.App.DeleteShare(r.PathValue("name"), q.Get("deleteData") == "1", q.Get("confirm"), UserOf(r), false)
	})
}

// --- users -----------------------------------------------------------------------------------

func (s *Server) listUsers(w http.ResponseWriter, r *http.Request) {
	u, g := s.App.Users(r.Context())
	writeJSON(w, 200, map[string]any{"users": u, "groups": g})
}

func (s *Server) createUser(w http.ResponseWriter, r *http.Request) {
	var req users.Request
	if err := decode(r, &req); err != nil {
		s.fail(w, err)
		return
	}
	s.startJob(w, func() (*jobs.Job, error) { return s.App.CreateUser(req, UserOf(r), false) })
}

func (s *Server) setPassword(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Password string `json:"password"`
	}
	if err := decode(r, &req); err != nil {
		s.fail(w, err)
		return
	}
	s.startJob(w, func() (*jobs.Job, error) {
		return s.App.SetPassword(r.PathValue("name"), req.Password, UserOf(r), false)
	})
}

func (s *Server) setGroups(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Groups []string `json:"groups"`
	}
	if err := decode(r, &req); err != nil {
		s.fail(w, err)
		return
	}
	s.startJob(w, func() (*jobs.Job, error) {
		return s.App.SetUserGroups(r.PathValue("name"), req.Groups, UserOf(r), false)
	})
}

func (s *Server) deleteUser(w http.ResponseWriter, r *http.Request) {
	s.startJob(w, func() (*jobs.Job, error) { return s.App.DeleteUser(r.Context(), r.PathValue("name"), UserOf(r), false) })
}

func (s *Server) createGroup(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name    string   `json:"name"`
		Members []string `json:"members"`
	}
	if err := decode(r, &req); err != nil {
		s.fail(w, err)
		return
	}
	s.startJob(w, func() (*jobs.Job, error) { return s.App.CreateGroup(req.Name, req.Members, UserOf(r), false) })
}

func (s *Server) setMembers(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Members []string `json:"members"`
	}
	if err := decode(r, &req); err != nil {
		s.fail(w, err)
		return
	}
	s.startJob(w, func() (*jobs.Job, error) { return s.App.SetMembers(r.PathValue("name"), req.Members, UserOf(r), false) })
}

func (s *Server) deleteGroup(w http.ResponseWriter, r *http.Request) {
	s.startJob(w, func() (*jobs.Job, error) { return s.App.DeleteGroup(r.PathValue("name"), UserOf(r), false) })
}

// --- jobs and the expert view ----------------------------------------------------------------

func (s *Server) listJobs(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, 200, s.App.Jobs.List(200))
}

func (s *Server) getJob(w http.ResponseWriter, r *http.Request) {
	j, ok := s.App.Jobs.Get(r.PathValue("id"))
	if !ok {
		writeErr(w, 404, "no such job")
		return
	}
	writeJSON(w, 200, j)
}

func (s *Server) ledger(w http.ResponseWriter, r *http.Request) {
	recs := s.App.Engine.Ledger.Records(nil)
	for i := range recs {
		recs[i].Data = nil // backups and hashes are internal; titles say what changed
	}
	writeJSON(w, 200, recs)
}

func (s *Server) commands(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, 200, s.App.Commands())
}

// --- snapshots -------------------------------------------------------------------------------

func (s *Server) listSnapshots(w http.ResponseWriter, r *http.Request) {
	v, err := s.App.Snapshots(r.Context(), r.PathValue("name"))
	if err != nil {
		s.fail(w, err)
		return
	}
	writeJSON(w, 200, v)
}

func (s *Server) takeSnapshot(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Note string `json:"note"`
	}
	if r.ContentLength != 0 {
		if err := decode(r, &req); err != nil {
			s.fail(w, err)
			return
		}
	}
	name, err := s.App.TakeSnapshot(r.Context(), r.PathValue("name"), req.Note)
	if err != nil {
		s.fail(w, err)
		return
	}
	writeJSON(w, 201, map[string]string{"name": name})
}

func (s *Server) deleteSnapshot(w http.ResponseWriter, r *http.Request) {
	if err := s.App.DeleteSnapshot(r.Context(), r.PathValue("name"), r.PathValue("snap")); err != nil {
		s.fail(w, err)
		return
	}
	writeJSON(w, 200, map[string]bool{"ok": true})
}

func (s *Server) restoreSnapshot(w http.ResponseWriter, r *http.Request) {
	s.startJob(w, func() (*jobs.Job, error) {
		return s.App.RestoreSnapshot(r.Context(), r.PathValue("name"), r.PathValue("snap"), UserOf(r), false)
	})
}

func (s *Server) setSnapshotPolicy(w http.ResponseWriter, r *http.Request) {
	var p snapshots.Policy
	if err := decode(r, &p); err != nil {
		s.fail(w, err)
		return
	}
	p.Share = r.PathValue("name")
	if err := s.App.SetSnapshotPolicy(p); err != nil {
		s.fail(w, err)
		return
	}
	writeJSON(w, 200, p)
}
