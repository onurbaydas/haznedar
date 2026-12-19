package app

import (
	"context"
	"path/filepath"
	"strings"

	"github.com/onurbaydas/haznedar/internal/engine"
	"github.com/onurbaydas/haznedar/internal/jobs"
	"github.com/onurbaydas/haznedar/internal/storage"
	"github.com/onurbaydas/haznedar/internal/sysrun"
)

// poolBusy refuses a change while a job on the same pool may still run.
func (a *App) poolBusy(name string) error {
	for _, j := range a.Jobs.List(50) {
		if j.Status == jobs.Running && (j.Owner == "pool:"+name || strings.HasSuffix(j.Title, " "+name)) {
			return userErr("another change of pool %s is still running", name)
		}
	}
	return nil
}

// CheckDiskChange says what a disk change would do, without doing it.
func (a *App) CheckDiskChange(ctx context.Context, name string, c storage.DiskChange) (string, error) {
	p, ok := a.Pool(name)
	if !ok {
		return "", userErr("there is no pool %s", name)
	}
	st := storage.Status(ctx, a.Host.Runner, p)
	exp := p.Type == storage.TypeZFS && storage.RaidzExpansion(ctx, a.Host.Runner, p.Name)
	what, err := storage.CheckChange(p, st, c, exp)
	if err != nil {
		return "", &UserError{Msg: err.Error()}
	}
	if len(c.Disks) > 0 {
		if _, err := storage.CheckDisksUsable(ctx, a.Host.Runner, c.Disks, c.EraseConfirm); err != nil {
			return "", &UserError{Msg: err.Error()}
		}
	}
	return what, nil
}

// ChangeDisks adds, replaces or removes disks of a pool.
func (a *App) ChangeDisks(ctx context.Context, name string, c storage.DiskChange, user string, wait bool) (*jobs.Job, error) {
	if _, err := a.CheckDiskChange(ctx, name, c); err != nil {
		return nil, err
	}
	if err := a.poolBusy(name); err != nil {
		return nil, err
	}
	p, _ := a.Pool(name)
	st := storage.Status(ctx, a.Host.Runner, p)
	var out storage.Pool
	plan := storage.ChangePlan(p, st, c, &out)
	return a.run(plan, user, wait, func() error { return a.pools().Put(out) }), nil
}

// managedIDs lists what Haznedar already manages, so adoption never offers it twice.
func (a *App) managedIDs(ctx context.Context) map[string]bool {
	m := map[string]bool{}
	for _, p := range a.pools().List() {
		switch p.Type {
		case storage.TypeZFS:
			m["zfs:"+p.Name] = true
			if p.Device != "" {
				m["zfs:"+p.Device] = true
			}
		case storage.TypeMD:
			if u, ok := strings.CutPrefix(filepath.Base(p.Array), "md-uuid-"); ok {
				m["md:"+u] = true
			}
		}
		if u, ok := strings.CutPrefix(p.Device, "UUID="); ok {
			m["fs:"+u] = true
		}
		if p.Mountpoint != "" {
			if out, err := sysrun.Run(ctx, a.Host.Runner, "findmnt", "-no", "UUID", p.Mountpoint); err == nil {
				if u := strings.TrimSpace(out); u != "" {
					m["fs:"+u] = true
				}
			}
		}
	}
	return m
}

// Adoptable lists pools and file systems on this server that Haznedar could manage.
func (a *App) Adoptable(ctx context.Context) []storage.Found {
	out := storage.FindAdoptable(ctx, a.Host.Runner, a.managedIDs(ctx))
	if out == nil {
		out = []storage.Found{}
	}
	return out
}

// AdoptPool takes an existing pool or file system under management. Nothing on it is
// changed, and forgetting it later leaves it exactly as it was.
func (a *App) AdoptPool(ctx context.Context, req storage.AdoptRequest, user string, wait bool) (*jobs.Job, error) {
	var f *storage.Found
	for _, x := range a.Adoptable(ctx) {
		if x.Kind == req.Kind && x.ID == req.ID {
			x := x
			f = &x
		}
	}
	if f == nil {
		return nil, userErr("nothing to adopt with that id (it may be managed already)")
	}
	if !f.Usable {
		return nil, userErr("%s cannot be adopted: %s", f.Label, f.Note)
	}
	if req.Name == "" {
		req.Name = strings.ToLower(f.Label)
	}
	var names []string
	for _, p := range a.pools().List() {
		names = append(names, p.Name)
	}
	// Reuse the new-pool name rules (and their reserved words).
	probe := storage.PoolRequest{Name: req.Name, Type: storage.TypeSingle, Layout: "single", Disks: []string{"x"}, FS: "ext4"}
	if err := probe.Validate(names); err != nil {
		return nil, &UserError{Msg: err.Error()}
	}
	if f.Kind == storage.TypeZFS && req.Name != f.ID {
		// A ZFS pool keeps its own name: renaming it is an export/import the person does.
		req.Name = f.ID
	}
	var p storage.Pool
	plan := storage.AdoptPlan(a.Host, *f, req, &p)
	return a.run(plan, user, wait, func() error { return a.pools().Put(p) }), nil
}

// GrowPool makes a pool's file system use all of its device (after a reshape or larger disks).
func (a *App) GrowPool(ctx context.Context, name, pass string) (bool, error) {
	p, ok := a.Pool(name)
	if !ok {
		return false, userErr("there is no pool %s", name)
	}
	keyfile := ""
	if p.AutoUnlock {
		keyfile = storage.KeyDir + "/" + p.Name + ".key"
	}
	grew, err := storage.GrowFS(ctx, a.Host.Runner, p, keyfile, pass)
	if err != nil {
		return false, err
	}
	if grew {
		a.Log.Info("pool file system grown", "pool", name)
	}
	return grew, nil
}

// MountDegraded mounts a Btrfs pool that could not be mounted at boot because a disk is missing.
func (a *App) MountDegraded(ctx context.Context, name string) error {
	p, ok := a.Pool(name)
	if !ok {
		return userErr("there is no pool %s", name)
	}
	if err := storage.MountDegraded(ctx, a.Host.Runner, p); err != nil {
		return userErr("%v", err)
	}
	a.Log.Warn("pool mounted degraded: replace the missing disk", "pool", name)
	return nil
}

// tidyPools is the monitor's housekeeping after disk changes: a finished mdraid hot replace
// lets the old disk go, a finished reshape grows the file system, and every pool's disk list
// follows what the pool really has (a ZFS resilver detaches the old disk by itself).
func (a *App) tidyPools(ctx context.Context, live []storage.PoolStatus) {
	byKernel := map[string]string{}
	if ds, err := storage.ListDisks(ctx, a.Host.Runner); err == nil {
		for _, d := range ds {
			byKernel[d.Name] = d.DevPath()
			for _, pt := range d.Parts {
				byKernel[pt.Name] = d.DevPath()
			}
			if d.ByID != "" {
				byKernel[filepath.Base(d.ByID)] = d.DevPath()
			}
		}
	}
	for _, st := range live {
		p, ok := a.Pool(st.Name)
		if !ok || st.Health == "unavailable" || st.Health == "locked" || st.Activity != "" || a.poolBusy(p.Name) != nil {
			continue
		}
		changed := false
		removed := map[string]bool{} // members taken out of the array in this pass
		if p.Type == storage.TypeMD && len(p.Replacing) > 0 {
			// Each replacement on its own: the old disk goes once mdadm has marked it failed
			// (the copy is complete); one whose old disk is no longer in the array is done.
			left := map[string]string{}
			for old, repl := range p.Replacing {
				var m *storage.Member
				for i := range st.Members {
					if st.Members[i].Path == old || byKernel[filepath.Base(st.Members[i].Path)] == old || byKernel[filepath.Base(old)] == st.Members[i].Path {
						m = &st.Members[i]
					}
				}
				switch {
				case m == nil:
					// Gone from the array already.
				case m.State == "faulted":
					if _, err := sysrun.Run(ctx, a.Host.Runner, "mdadm", storage.MDNode(p), "--remove", m.Path); err == nil {
						a.Log.Info("replaced disk left the array", "pool", p.Name, "disk", m.Path)
						removed[m.Path] = true
					} else {
						left[old] = repl
					}
				default:
					left[old] = repl // still copying
				}
			}
			if len(left) != len(p.Replacing) {
				p.Replacing = left
				if len(left) == 0 {
					p.Replacing = nil
				}
				changed = true
			}
		}
		if p.Type == storage.TypeZFS && len(p.Replacing) > 0 && st.Health == "online" {
			// The resilver is done (busy pools were skipped above): larger disks are used in full.
			p.Replacing = nil
			changed = true
			if _, err := a.GrowPool(ctx, p.Name, ""); err != nil {
				a.Log.Warn("pool could not grow", "pool", p.Name, "error", err)
			}
		}
		if p.Type == storage.TypeMD {
			if grew, err := a.GrowPool(ctx, p.Name, ""); err != nil {
				a.Log.Warn("pool file system could not grow", "pool", p.Name, "error", err)
			} else if grew {
				changed = true
			}
		}
		if p.Type == storage.TypeBtrfs && p.Replacing != nil && st.Health == "online" {
			p.Replacing = nil
			_, _ = a.GrowPool(ctx, p.Name, "")
			changed = true
		}
		// The disk list follows the live members (encrypted pools list the disks under their
		// LUKS mappers, which the live view cannot see).
		if len(removed) > 0 {
			var keep []storage.Member
			for _, m := range st.Members {
				if !removed[m.Path] {
					keep = append(keep, m)
				}
			}
			st.Members = keep
		}
		if !p.Encrypted || p.Type == storage.TypeZFS {
			var disks []string
			for _, m := range st.Members {
				if d := byKernel[filepath.Base(m.Path)]; d != "" {
					disks = append(disks, d)
				} else if real, err := filepath.EvalSymlinks(m.Path); err == nil && byKernel[filepath.Base(real)] != "" {
					disks = append(disks, byKernel[filepath.Base(real)])
				}
			}
			if len(disks) > 0 && strings.Join(disks, ",") != strings.Join(p.Disks, ",") && len(disks) >= len(st.Members) {
				roles := map[string]string{}
				for _, m := range st.Members {
					d := byKernel[filepath.Base(m.Path)]
					if m.Class != "" && m.Class != "data" && d != "" {
						roles[d] = m.Class
					}
				}
				p.Disks, p.Roles = disks, roles
				changed = true
			}
		}
		if changed {
			_ = a.pools().Put(p)
		}
	}
}

// removePoolOwners undoes the records a pool's disk changes made under their own owners.
func removePoolOwners(ctx context.Context, tx *engine.Tx, e *engine.Engine, p storage.Pool) error {
	seen := map[string]bool{}
	for _, r := range e.Ledger.Records(func(r engine.Record) bool { return strings.HasPrefix(r.Owner, p.Owner()+"/") }) {
		if seen[r.Owner] {
			continue
		}
		seen[r.Owner] = true
		if err := tx.RemoveOwner(ctx, r.Owner); err != nil {
			return err
		}
	}
	return nil
}
