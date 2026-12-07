package app

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/onurbaydas/haznedar/internal/engine"
	"github.com/onurbaydas/haznedar/internal/jobs"
	"github.com/onurbaydas/haznedar/internal/platform"
	"github.com/onurbaydas/haznedar/internal/shares"
	"github.com/onurbaydas/haznedar/internal/snapshots"
	"github.com/onurbaydas/haznedar/internal/store"
)

func (a *App) snapPolicies() store.Coll[snapshots.Policy] {
	return store.C[snapshots.Policy](a.Store, "snapshot-policies")
}
func (a *App) snapMeta() store.Coll[snapshots.Meta] {
	return store.C[snapshots.Meta](a.Store, "snapshot-meta")
}

// snapMu serialises snapshot work: the scheduler and people pressing buttons.
var snapMu sync.Mutex

func target(s shares.Share) snapshots.Target {
	return snapshots.Target{Path: s.Path, Dataset: s.Dataset, Subvolume: s.Subvolume}
}

// SnapshotView is a share's snapshots with what Haznedar knows about each.
type SnapshotView struct {
	Supported bool              `json:"supported"`
	Reason    string            `json:"reason,omitempty"`
	Policy    snapshots.Policy  `json:"policy"`
	Snapshots []SnapshotWithTag `json:"snapshots"`
}

// SnapshotWithTag is a snapshot and its schedules / note.
type SnapshotWithTag struct {
	snapshots.Snapshot
	Schedules []string `json:"schedules,omitempty"`
	Manual    bool     `json:"manual,omitempty"`
	Note      string   `json:"note,omitempty"`
}

// Snapshots lists a share's snapshots.
func (a *App) Snapshots(ctx context.Context, share string) (SnapshotView, error) {
	s, ok := a.Share(share)
	if !ok {
		return SnapshotView{}, userErr("there is no share %s", share)
	}
	v := SnapshotView{Policy: snapshots.Policy{Share: share, Keep: map[string]int{}}}
	if p, ok := a.snapPolicies().Get(share); ok {
		v.Policy = p
	}
	v.Supported, v.Reason = snapshots.Supported(target(s))
	if !v.Supported {
		return v, nil
	}
	list, err := snapshots.List(ctx, a.Host.Runner, target(s))
	if err != nil {
		return v, err
	}
	for _, sn := range list {
		t := SnapshotWithTag{Snapshot: sn}
		if m, ok := a.snapMeta().Get(share + "@" + sn.Name); ok {
			t.Schedules, t.Manual, t.Note = m.Schedules, m.Manual, m.Note
		}
		v.Snapshots = append(v.Snapshots, t)
	}
	return v, nil
}

// TakeSnapshot takes a snapshot now (a person's: never deleted automatically).
func (a *App) TakeSnapshot(ctx context.Context, share, note string) (string, error) {
	snapMu.Lock()
	defer snapMu.Unlock()
	s, ok := a.Share(share)
	if !ok {
		return "", userErr("there is no share %s", share)
	}
	if len(note) > 200 {
		return "", userErr("keep the note under 200 characters")
	}
	if ok, why := snapshots.Supported(target(s)); !ok {
		return "", userErr("%s", why)
	}
	now := time.Now().UTC()
	name, err := snapshots.Create(ctx, a.Host.Runner, target(s), now)
	if err != nil {
		return "", err
	}
	t, _ := snapshots.TimeOf(name)
	a.Log.Info("snapshot taken", "share", share, "name", name)
	return name, a.snapMeta().Put(snapshots.Meta{Share: share, Name: name, Time: t, Manual: true, Note: note})
}

// DeleteSnapshot deletes one snapshot.
func (a *App) DeleteSnapshot(ctx context.Context, share, name string) error {
	snapMu.Lock()
	defer snapMu.Unlock()
	s, ok := a.Share(share)
	if !ok {
		return userErr("there is no share %s", share)
	}
	if err := snapshots.ValidName(name); err != nil {
		return &UserError{Msg: err.Error()}
	}
	if err := snapshots.Destroy(ctx, a.Host.Runner, target(s), name); err != nil {
		return err
	}
	a.Log.Info("snapshot deleted", "share", share, "name", name)
	return a.snapMeta().Delete(share + "@" + name)
}

// SetSnapshotPolicy sets a share's schedule; the scheduler applies it within a minute.
func (a *App) SetSnapshotPolicy(p snapshots.Policy) error {
	s, ok := a.Share(p.Share)
	if !ok {
		return userErr("there is no share %s", p.Share)
	}
	if ok, why := snapshots.Supported(target(s)); !ok {
		return userErr("%s", why)
	}
	if err := p.Validate(); err != nil {
		return &UserError{Msg: err.Error()}
	}
	return a.snapPolicies().Put(p)
}

// forgetSnapshots drops a deleted share's schedule and metadata (snapshots that stay on the
// pool with its files are the person's to keep).
func (a *App) forgetSnapshots(share string) {
	_ = a.snapPolicies().Delete(share)
	for _, m := range a.snapMeta().List() {
		if m.Share == share {
			_ = a.snapMeta().Delete(m.Key())
		}
	}
}

// RestoreSnapshot makes the share's files those of the snapshot again, after taking a
// snapshot of the current state so the restore itself can be undone.
func (a *App) RestoreSnapshot(ctx context.Context, share, name, user string, wait bool) (*jobs.Job, error) {
	s, ok := a.Share(share)
	if !ok {
		return nil, userErr("there is no share %s", share)
	}
	if err := snapshots.ValidName(name); err != nil {
		return nil, &UserError{Msg: err.Error()}
	}
	list, err := snapshots.List(ctx, a.Host.Runner, target(s))
	if err != nil {
		return nil, err
	}
	var snap *snapshots.Snapshot
	for i := range list {
		if list[i].Name == name {
			snap = &list[i]
		}
	}
	if snap == nil {
		return nil, userErr("share %s has no snapshot %s", share, name)
	}
	plan := engine.Plan{Title: fmt.Sprintf("Restore share %s to %s", share, snap.Time.Local().Format("2006-01-02 15:04")), Owner: "restore:" + share}
	var safety string
	plan.Steps = []engine.Step{
		{Title: "Install the copying tool", Detail: "rsync", Do: func(ctx context.Context, tx *engine.Tx) error {
			// Owned by "tools": kept until uninstall, whatever happens to this share.
			return tx.As("tools").NeedPackages(ctx, platform.PkgRsync)
		}},
		{Title: "Take a snapshot of the files as they are now", Detail: "so this restore can be undone too", Do: func(ctx context.Context, tx *engine.Tx) error {
			n, err := a.TakeSnapshot(ctx, share, "before restoring "+name)
			if err == nil {
				safety = n
				tx.Note("The files as they were before the restore are in snapshot %s.", n)
			}
			return err
		}},
		{Title: "Copy the files of the snapshot back", Detail: fmt.Sprint(snapshots.RestoreArgs(target(s), snap.Path)), Do: func(ctx context.Context, tx *engine.Tx) error {
			if _, err := tx.Run(ctx, snapshots.RestoreArgs(target(s), snap.Path)...); err != nil {
				// Copying cannot be rolled back file by file; the snapshot taken before can.
				return fmt.Errorf("%w; the files as they were before the restore are in snapshot %s", err, safety)
			}
			return nil
		}},
	}
	return a.run(plan, user, wait, nil), nil
}

// RunSnapshotSchedules takes the snapshots that are due and deletes the ones no schedule keeps
// any more. The daemon calls it every minute.
func (a *App) RunSnapshotSchedules(ctx context.Context, now time.Time) {
	snapMu.Lock()
	defer snapMu.Unlock()
	for _, p := range a.snapPolicies().List() {
		s, ok := a.Share(p.Share)
		if !ok {
			continue
		}
		t := target(s)
		if ok, _ := snapshots.Supported(t); !ok {
			continue
		}
		// Forget snapshots someone deleted by hand.
		live, err := snapshots.List(ctx, a.Host.Runner, t)
		if err != nil {
			a.Log.Warn("snapshots: cannot list", "share", s.Name, "error", err)
			continue
		}
		exists := map[string]bool{}
		for _, sn := range live {
			exists[sn.Name] = true
		}
		var metas []snapshots.Meta
		for _, m := range a.snapMeta().List() {
			if m.Share == s.Name && !exists[m.Name] {
				_ = a.snapMeta().Delete(m.Key())
				continue
			}
			metas = append(metas, m)
		}
		if due := snapshots.Due(p, metas, now); len(due) > 0 {
			name, err := snapshots.Create(ctx, a.Host.Runner, t, now)
			if err != nil {
				a.Log.Warn("snapshots: cannot take", "share", s.Name, "error", err)
				continue
			}
			ts, _ := snapshots.TimeOf(name)
			m := snapshots.Meta{Share: s.Name, Name: name, Time: ts, Schedules: due}
			_ = a.snapMeta().Put(m)
			metas = append(metas, m)
			a.Log.Info("scheduled snapshot", "share", s.Name, "name", name, "schedules", due)
		}
		keep, remove := snapshots.Prune(p, metas)
		for _, m := range keep {
			if m.Share == s.Name {
				_ = a.snapMeta().Put(m)
			}
		}
		for _, m := range remove {
			if err := snapshots.Destroy(ctx, a.Host.Runner, t, m.Name); err != nil {
				a.Log.Warn("snapshots: cannot delete expired", "share", s.Name, "name", m.Name, "error", err)
				continue
			}
			_ = a.snapMeta().Delete(m.Key())
			a.Log.Info("expired snapshot deleted", "share", s.Name, "name", m.Name)
		}
	}
}

// SnapshotScheduler runs the schedules every minute until ctx ends.
func (a *App) SnapshotScheduler(ctx context.Context) {
	t := time.NewTicker(time.Minute)
	defer t.Stop()
	for {
		a.RunSnapshotSchedules(ctx, time.Now().UTC())
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}
