package app

import (
	"context"
	"strings"
	"time"

	"github.com/onurbaydas/haznedar/internal/jobs"
	"github.com/onurbaydas/haznedar/internal/shares"
	"github.com/onurbaydas/haznedar/internal/store"
	"github.com/onurbaydas/haznedar/internal/users"
)

func (a *App) shareColl() store.Coll[shares.Share] { return store.C[shares.Share](a.Store, "shares") }

// Shares lists the shares.
func (a *App) Shares() []shares.Share { return a.shareColl().List() }

// Share returns one share.
func (a *App) Share(name string) (shares.Share, bool) { return a.shareColl().Get(name) }

func (a *App) knownPrincipals(ctx context.Context) (map[string]bool, map[string]bool) {
	us, gs := users.List(ctx, a.Host.Runner, nil)
	u, g := map[string]bool{}, map[string]bool{}
	for _, x := range us {
		u[x.Name] = true
	}
	for _, x := range gs {
		g[x.Name] = true
	}
	// Groups below gid 1000 (users, staff …) are valid share groups too.
	for _, x := range []string{"users", "staff", "wheel", "sudo"} {
		if users.GroupExists(x) {
			g[x] = true
		}
	}
	return u, g
}

// SaveShare creates a share or changes an existing one.
func (a *App) SaveShare(ctx context.Context, s shares.Share, user string, wait bool) (*jobs.Job, error) {
	old, exists := a.shareColl().Get(s.Name)
	var prev *shares.Share
	if exists {
		prev = &old
		// What a share is (its pool and folder) does not change; only how it is shared.
		s.Pool, s.Path, s.Dataset, s.Subvolume, s.Created = old.Pool, old.Path, old.Dataset, old.Subvolume, old.Created
	} else {
		for _, o := range a.Shares() {
			if strings.EqualFold(o.Name, s.Name) {
				return nil, userErr("a share named %s already exists", o.Name)
			}
		}
		s.Created = time.Now().UTC()
	}
	p, ok := a.Pool(s.Pool)
	if !ok {
		return nil, userErr("choose a pool for the share (there is no pool %q)", s.Pool)
	}
	ku, kg := a.knownPrincipals(ctx)
	// Users and groups of a directory (AD, LDAP) are not listed locally but resolve by name.
	for u := range s.Users {
		if !ku[u] && systemName(ctx, a, "passwd", u) {
			ku[u] = true
		}
	}
	for g := range s.Groups {
		if !kg[g] && systemName(ctx, a, "group", g) {
			kg[g] = true
		}
	}
	if err := s.Validate(ku, kg); err != nil {
		return nil, &UserError{Msg: err.Error()}
	}
	sh := s
	plan := shares.Plan(a.Host, p, &sh, prev)
	save := func() error {
		if err := a.shareColl().Put(sh); err != nil {
			return err
		}
		go a.refreshServices()
		return nil
	}
	if wait {
		return a.Jobs.Run(plan, user, save), nil
	}
	return a.Jobs.Start(plan, user, save), nil
}

// DeleteShare removes a share; with deleteData its folder and files too (confirm = its name).
func (a *App) DeleteShare(name string, deleteData bool, confirm, user string, wait bool) (*jobs.Job, error) {
	s, ok := a.shareColl().Get(name)
	if !ok {
		return nil, userErr("there is no share %s", name)
	}
	if t := a.sharedTasks(name); len(t) > 0 {
		return nil, userErr("share %s has replication, backup or sync tasks (%s); delete them first", name, strings.Join(t, ", "))
	}
	if deleteData && confirm != name {
		return nil, userErr("type the share's name to confirm that its files are deleted")
	}
	plan := shares.RemovePlan(s, deleteData, a.Host.OS.Family)
	del := func() error {
		a.forgetSnapshots(name)
		if err := a.shareColl().Delete(name); err != nil {
			return err
		}
		go a.refreshServices()
		return nil
	}
	if wait {
		return a.Jobs.Run(plan, user, del), nil
	}
	return a.Jobs.Start(plan, user, del), nil
}
