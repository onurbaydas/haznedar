package app

import (
	"context"
	"encoding/json"
	"os"
	"strings"

	"github.com/onurbaydas/haznedar/internal/engine"
	"github.com/onurbaydas/haznedar/internal/iscsi"
	"github.com/onurbaydas/haznedar/internal/jobs"
	"github.com/onurbaydas/haznedar/internal/platform"
	"github.com/onurbaydas/haznedar/internal/services"
	"github.com/onurbaydas/haznedar/internal/storage"
	"github.com/onurbaydas/haznedar/internal/store"
)

// serviceConf is a service's stored state.
type serviceConf struct {
	ID       string          `json:"id"`
	Enabled  bool            `json:"enabled"`
	Settings json.RawMessage `json:"settings"`
}

func (s serviceConf) Key() string { return s.ID }

func (a *App) serviceColl() store.Coll[serviceConf] { return store.C[serviceConf](a.Store, "services") }

func (a *App) serviceEnv(id string) services.Env {
	bin, _ := os.Executable()
	if _, err := os.Stat(BinaryPath); err == nil {
		bin = BinaryPath
	}
	env := services.Env{Host: a.Host, Shares: a.Shares(), StateDir: a.StateDir, Hostname: hostname(), Binary: bin}
	seen := map[string]bool{}
	for _, r := range a.Engine.Ledger.Records(func(r engine.Record) bool {
		return strings.HasPrefix(r.Owner, services.Owner(id)+"/")
	}) {
		if !seen[r.Owner] {
			seen[r.Owner] = true
			env.Parts = append(env.Parts, r.Owner)
		}
	}
	return env
}

// ServiceView is a service as the UI shows it.
type ServiceView struct {
	ID        string `json:"id"`
	Title     string `json:"title"`
	Available bool   `json:"available"`
	Reason    string `json:"reason,omitempty"`
	Enabled   bool   `json:"enabled"`
	Settings  any    `json:"settings"`
	Status    any    `json:"status,omitempty"`
}

// secret fields per service: never sent back; an empty value on save keeps the stored one.
var serviceSecrets = map[string][]string{
	"ups":       {"serverPass", "clientPassword", "monitorPassword"},
	"directory": {"adminPass", "bindPassword"},
}

func stripSecrets(id string, raw json.RawMessage) map[string]any {
	m := map[string]any{}
	_ = json.Unmarshal(raw, &m)
	for _, k := range serviceSecrets[id] {
		if v, ok := m[k].(string); ok && v != "" {
			m[k] = ""
			m[k+"Set"] = true
		}
	}
	return m
}

// Services lists every service with its settings and state.
func (a *App) Services(ctx context.Context) []ServiceView {
	out := []ServiceView{}
	for _, d := range services.All() {
		v := ServiceView{ID: d.ID, Title: d.Title, Available: true}
		for _, p := range d.Pkgs {
			if a.Host.Pkgs == nil {
				v.Available, v.Reason = false, "no supported package manager"
			} else if sp, ok := platform.Spec(p, a.Host.OS.Family); !ok {
				v.Available, v.Reason = false, sp.Note
			}
		}
		c, ok := a.serviceColl().Get(d.ID)
		raw := c.Settings
		if !ok {
			raw, _ = json.Marshal(d.Default())
		}
		v.Enabled = c.Enabled
		v.Settings = stripSecrets(d.ID, raw)
		if c.Enabled && d.Status != nil {
			if s, err := services.Decode(d, raw); err == nil {
				v.Status = d.Status(ctx, a.serviceEnv(d.ID), s)
			}
		}
		out = append(out, v)
	}
	return out
}

// SaveService turns a service on with the given settings (or applies changed ones), or off.
func (a *App) SaveService(ctx context.Context, id string, enabled bool, raw json.RawMessage, user string) (*jobs.Job, error) {
	d, ok := services.Get(id)
	if !ok {
		return nil, userErr("there is no service %s", id)
	}
	old, had := a.serviceColl().Get(id)
	if !enabled {
		if !had || !old.Enabled {
			return nil, userErr("%s is off already", d.Title)
		}
		parts := a.serviceEnv(id).Parts
		plan := services.OffPlan(a.serviceEnv(id), d, parts)
		old.Enabled = false
		return a.run(plan, user, false, func() error { return a.serviceColl().Put(old) }), nil
	}
	// Secrets left empty keep their stored values.
	if had && len(serviceSecrets[id]) > 0 {
		m, prev := map[string]any{}, map[string]any{}
		_ = json.Unmarshal(raw, &m)
		_ = json.Unmarshal(old.Settings, &prev)
		for _, k := range serviceSecrets[id] {
			if v, _ := m[k].(string); v == "" {
				if pv, ok := prev[k]; ok {
					m[k] = pv
				}
			}
			delete(m, k+"Set")
		}
		raw, _ = json.Marshal(m)
	}
	s, err := services.Decode(d, raw)
	if err != nil {
		return nil, &UserError{Msg: err.Error()}
	}
	env := a.serviceEnv(id)
	if err := d.Check(env, s); err != nil {
		return nil, &UserError{Msg: err.Error()}
	}
	plan := d.Plan(env, s)
	if dir, ok := s.(*services.Directory); ok {
		s = dir.Public() // the join account's password is used once, never stored
		if dir.Kind == "ldap" {
			s = dir // the bind password is needed again when settings change
		}
	}
	stored, _ := json.Marshal(s)
	conf := serviceConf{ID: id, Enabled: true, Settings: stored}
	return a.run(plan, user, false, func() error { return a.serviceColl().Put(conf) }), nil
}

// refreshServices re-applies the services that depend on the shares (announcements of Time
// Machine shares, WebDAV permissions) after a share changed.
func (a *App) refreshServices() {
	for _, id := range []string{"discovery", "webdav", "dlna"} {
		c, ok := a.serviceColl().Get(id)
		if !ok || !c.Enabled {
			continue
		}
		d, _ := services.Get(id)
		s, err := services.Decode(d, c.Settings)
		if err != nil {
			continue
		}
		env := a.serviceEnv(id)
		if d.Check(env, s) != nil {
			continue // a share it used is gone: the person decides what to do
		}
		a.Jobs.Start(d.Plan(env, s), "haznedar", nil)
	}
}

// --- iSCSI -------------------------------------------------------------------------------------

func (a *App) iscsiColl() store.Coll[iscsi.Volume] { return store.C[iscsi.Volume](a.Store, "iscsi") }

// VolumeView is a volume with who is connected.
type VolumeView struct {
	iscsi.Volume
	Sessions []iscsi.Session `json:"sessions"`
}

// Volumes lists the iSCSI volumes (CHAP secrets hidden).
func (a *App) Volumes(ctx context.Context) []VolumeView {
	out := []VolumeView{}
	for _, v := range a.iscsiColl().List() {
		v.CHAPPassword = ""
		s := iscsi.Sessions(ctx, a.Host.Runner, a.StateDir, v.IQN)
		if s == nil {
			s = []iscsi.Session{}
		}
		out = append(out, VolumeView{Volume: v, Sessions: s})
	}
	return out
}

// CreateVolume creates and exports an iSCSI volume.
func (a *App) CreateVolume(ctx context.Context, v iscsi.Volume, user string) (*jobs.Job, error) {
	if err := v.Validate(); err != nil {
		return nil, &UserError{Msg: err.Error()}
	}
	if _, ok := a.iscsiColl().Get(v.Name); ok {
		return nil, userErr("a volume named %s exists", v.Name)
	}
	p, ok := a.Pool(v.Pool)
	if !ok {
		return nil, userErr("there is no pool %s", v.Pool)
	}
	if _, ok := platform.Spec(platform.PkgTarget, a.Host.OS.Family); !ok {
		sp, _ := platform.Spec(platform.PkgTarget, a.Host.OS.Family)
		return nil, userErr("iSCSI is not available here: %s", sp.Note)
	}
	if p.Type != storage.TypeZFS && p.Type != storage.TypeLVM && p.Mountpoint == "" {
		return nil, userErr("pool %s cannot hold a volume", p.Name)
	}
	plan := iscsi.CreatePlan(a.Host, a.StateDir, hostname(), p, &v)
	return a.run(plan, user, false, func() error { return a.iscsiColl().Put(v) }), nil
}

// DeleteVolume stops exporting a volume; with deleteData (confirm = its name) its data goes too.
func (a *App) DeleteVolume(name string, deleteData bool, confirm, user string) (*jobs.Job, error) {
	v, ok := a.iscsiColl().Get(name)
	if !ok {
		return nil, userErr("there is no volume %s", name)
	}
	if deleteData && confirm != name {
		return nil, userErr("type the volume's name to confirm that its data is destroyed")
	}
	plan := iscsi.DeletePlan(a.StateDir, v, deleteData)
	return a.run(plan, user, false, func() error { return a.iscsiColl().Delete(name) }), nil
}
