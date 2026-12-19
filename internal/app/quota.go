package app

import (
	"context"
	"os"
	"strings"

	"github.com/onurbaydas/haznedar/internal/jobs"
	"github.com/onurbaydas/haznedar/internal/storage"
)

// QuotaTarget is a place user and group quotas apply to: a share on ZFS (a dataset of its own)
// or a whole ext4/XFS pool.
type QuotaTarget struct {
	ID        string          `json:"id"` // share:NAME or pool:NAME
	Label     string          `json:"label"`
	Available bool            `json:"available"`
	Enabled   bool            `json:"enabled"`          // ext4/XFS: quotas are on
	Reason    string          `json:"reason,omitempty"` // why not available
	Quotas    []storage.Quota `json:"quotas"`
}

// QuotaTargets lists where quotas can be set, with the current limits and use.
func (a *App) QuotaTargets(ctx context.Context) []QuotaTarget {
	r := a.Host.Runner
	out := []QuotaTarget{}
	for _, s := range a.Shares() {
		p, _ := a.Pool(s.Pool)
		if p.Type != storage.TypeZFS {
			continue
		}
		t := QuotaTarget{ID: "share:" + s.Name, Label: s.Name, Quotas: []storage.Quota{}}
		if s.Dataset == "" {
			t.Reason = "the share is a folder inside another dataset, not a dataset of its own"
		} else if q, err := storage.ZFSQuotas(ctx, r, s.Dataset); err == nil {
			t.Available, t.Enabled, t.Quotas = true, true, nonNil(q)
		} else {
			t.Reason = err.Error()
		}
		out = append(out, t)
	}
	for _, p := range a.pools().List() {
		t := QuotaTarget{ID: "pool:" + p.Name, Label: p.Name, Quotas: []storage.Quota{}}
		switch {
		case p.Type == storage.TypeZFS:
			continue // per share, above
		case p.FS == "btrfs" || p.Type == storage.TypeBtrfs:
			t.Reason = "Btrfs has no user or group quotas, only size limits per share (set in the share)"
		case p.Type == storage.TypeLVM || p.Mountpoint == "":
			continue
		case p.FS != "ext4" && p.FS != "xfs":
			t.Reason = "quotas need ext4 or XFS"
		default:
			t.Available = true
			t.Enabled = storage.FSQuotaOn(ctx, r, p.Mountpoint)
			if t.Enabled {
				if q, err := storage.FSQuotas(ctx, r, p.Mountpoint); err == nil {
					t.Quotas = nonNil(q)
				} else {
					t.Reason = err.Error()
				}
			}
		}
		out = append(out, t)
	}
	return out
}

func nonNil(q []storage.Quota) []storage.Quota {
	if q == nil {
		return []storage.Quota{}
	}
	return q
}

// EnableQuotas turns quotas on for an ext4/XFS pool (it is unmounted for a moment).
func (a *App) EnableQuotas(ctx context.Context, pool, user string, wait bool) (*jobs.Job, error) {
	p, ok := a.Pool(pool)
	if !ok {
		return nil, userErr("there is no pool %s", pool)
	}
	if p.FS != "ext4" && p.FS != "xfs" {
		return nil, userErr("quotas can be turned on for ext4 and XFS pools; ZFS has them per share")
	}
	if p.Adopted && p.Mountpoint != "" {
		own := "/etc/systemd/system/" + storage.UnitName(p.Mountpoint, "mount")
		if a.Host.Init == "openrc" {
			own = "/etc/init.d/" + storage.OpenRCMountName(p.Name)
		}
		if _, err := os.Stat(own); err != nil {
			return nil, userErr("pool %s is mounted by the system, not by Haznedar: add usrquota,grpquota to its entry in /etc/fstab", pool)
		}
	}
	var out storage.Pool
	plan := storage.EnableQuotaPlan(a.Host, p, &out)
	return a.run(plan, user, wait, func() error { return a.pools().Put(out) }), nil
}

// SetQuota sets or clears (limit 0) a user's or group's quota on a target.
func (a *App) SetQuota(ctx context.Context, target, kind, name string, limit int64) error {
	if err := storage.ValidQuota(kind, name, limit); err != nil {
		return &UserError{Msg: err.Error()}
	}
	if kind == "user" {
		if u, _ := a.knownPrincipals(ctx); !u[name] && !systemName(ctx, a, "passwd", name) {
			return userErr("there is no user %s", name)
		}
	} else if _, g := a.knownPrincipals(ctx); !g[name] && !systemName(ctx, a, "group", name) {
		return userErr("there is no group %s", name)
	}
	r := a.Host.Runner
	if s, ok := strings.CutPrefix(target, "share:"); ok {
		sh, ok := a.Share(s)
		if !ok || sh.Dataset == "" {
			return userErr("share %s cannot have user quotas (it needs to be on ZFS)", s)
		}
		return storage.SetZFSQuota(ctx, r, sh.Dataset, kind, name, limit)
	}
	if pn, ok := strings.CutPrefix(target, "pool:"); ok {
		p, ok := a.Pool(pn)
		if !ok {
			return userErr("there is no pool %s", pn)
		}
		if !storage.FSQuotaOn(ctx, r, p.Mountpoint) {
			return userErr("quotas are off on pool %s; turn them on first", pn)
		}
		return storage.SetFSQuota(ctx, r, p.Mountpoint, kind, name, limit)
	}
	return userErr("unknown quota target %q", target)
}

// systemName says whether getent knows a user or group (directory users included).
func systemName(ctx context.Context, a *App, db, name string) bool {
	_, err := a.Host.Runner.Run(ctx, sysCmd("getent", db, name))
	return err == nil
}
