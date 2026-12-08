package app

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/onurbaydas/haznedar/internal/engine"
	"github.com/onurbaydas/haznedar/internal/jobs"
	"github.com/onurbaydas/haznedar/internal/monitor"
	"github.com/onurbaydas/haznedar/internal/platform"
	"github.com/onurbaydas/haznedar/internal/protect"
	"github.com/onurbaydas/haznedar/internal/snapshots"
	"github.com/onurbaydas/haznedar/internal/store"
)

// runRec is a stored task run (key: task/start).
type runRec struct{ protect.Run }

func (r runRec) Key() string { return r.Task + "/" + r.Start.UTC().Format(time.RFC3339Nano) }

func (a *App) taskColl() store.Coll[protect.Task] { return store.C[protect.Task](a.Store, "tasks") }
func (a *App) runColl() store.Coll[runRec]        { return store.C[runRec](a.Store, "task-runs") }
func (a *App) cloudColl() store.Coll[protect.CloudAccount] {
	return store.C[protect.CloudAccount](a.Store, "cloud-accounts")
}

// SSH is Haznedar's own SSH identity.
func (a *App) SSH() protect.SSH { return protect.SSH{Dir: filepath.Join(a.StateDir, "ssh")} }

func (a *App) rcloneConf() string { return filepath.Join(a.StateDir, "rclone.conf") }

var (
	taskMu  sync.Mutex
	running = map[string]context.CancelFunc{}
)

// TaskView is a task without its secrets, with its recent runs.
type TaskView struct {
	protect.Task
	SecretsSet []string      `json:"secretsSet,omitempty"` // which secrets are saved
	Runs       []protect.Run `json:"runs"`
	Running    bool          `json:"running"`
	Trusted    bool          `json:"trusted"` // the remote server's host key is known
}

func strip(t protect.Task) (protect.Task, []string) {
	var set []string
	if t.Backup != nil {
		b := *t.Backup
		if b.Password != "" {
			set = append(set, "password")
		}
		env := map[string]string{}
		for k, v := range b.Env {
			env[k] = ""
			if v != "" {
				set = append(set, "env:"+k)
			}
		}
		b.Password, b.Env = "", env
		t.Backup = &b
	}
	return t, set
}

// Tasks lists every replication, backup and sync task.
func (a *App) Tasks() []TaskView {
	runs := a.runColl().List()
	sort.Slice(runs, func(i, j int) bool { return runs[i].Start.After(runs[j].Start) })
	taskMu.Lock()
	defer taskMu.Unlock()
	out := []TaskView{}
	for _, t := range a.taskColl().List() {
		st, set := strip(t)
		v := TaskView{Task: st, SecretsSet: set, Runs: []protect.Run{}, Running: running[t.ID] != nil}
		for _, r := range runs {
			if r.Task == t.ID && len(v.Runs) < 20 {
				r.Log = "" // fetched one at a time
				v.Runs = append(v.Runs, r.Run)
			}
		}
		if t.Replicate != nil {
			v.Trusted = t.Replicate.Remote.Local() || a.SSH().Trusted(t.Replicate.Remote)
		}
		if t.Backup != nil && strings.HasPrefix(t.Backup.Repository, "sftp:") {
			h, p := sftpHostPort(t.Backup.Repository)
			v.Trusted = a.SSH().Trusted(protect.Remote{Host: h, Port: p})
		}
		out = append(out, v)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

func sftpHostPort(repo string) (string, int) {
	r := strings.TrimPrefix(strings.TrimPrefix(repo, "sftp:"), "//")
	if i := strings.Index(r, "@"); i >= 0 {
		r = r[i+1:]
	}
	h := r
	if i := strings.IndexAny(r, ":/"); i >= 0 {
		h = r[:i]
	}
	return h, 0
}

// RunLog returns one run's log.
func (a *App) RunLog(task, start string) (protect.Run, bool) {
	for _, r := range a.runColl().List() {
		if r.Task == task && r.Start.UTC().Format(time.RFC3339Nano) == start {
			return r.Run, true
		}
	}
	return protect.Run{}, false
}

func newID(prefix string) string {
	b := make([]byte, 3)
	_, _ = rand.Read(b)
	return prefix + "-" + hex.EncodeToString(b)
}

// SaveTask creates or changes a task. Secrets left empty keep their saved values. The tools
// the task needs (restic, rclone) are installed first.
func (a *App) SaveTask(ctx context.Context, t protect.Task, user string) (*jobs.Job, error) {
	if t.ID == "" {
		t.ID = newID(t.Kind)
	}
	if t.Created.IsZero() {
		t.Created = time.Now().UTC()
	}
	old, exists := a.taskColl().Get(t.ID)
	if exists {
		t.Created = old.Created
		if t.Kind != old.Kind {
			return nil, userErr("a task's kind cannot change")
		}
		if t.Backup != nil && old.Backup != nil {
			if t.Backup.Password == "" {
				t.Backup.Password = old.Backup.Password
			}
			for k, v := range t.Backup.Env {
				if v == "" {
					t.Backup.Env[k] = old.Backup.Env[k]
				}
			}
		}
	}
	if err := t.Validate(); err != nil {
		return nil, &UserError{Msg: err.Error()}
	}
	s, ok := a.Share(t.Share)
	if !ok {
		return nil, userErr("there is no share %s", t.Share)
	}
	tg := target(s)
	var pk []platform.Pkg
	switch t.Kind {
	case protect.KindReplicate:
		if ok, why := snapshots.Supported(tg); !ok {
			return nil, userErr("replication sends snapshots: %s", why)
		}
		if !t.Replicate.Remote.Local() && !a.SSH().Trusted(t.Replicate.Remote) {
			return nil, userErr("confirm the server's identity first (Connect to %s)", t.Replicate.Remote.Host)
		}
		if t.Replicate.Remote.Local() {
			for _, o := range a.taskColl().List() {
				if o.ID != t.ID && o.Replicate != nil && o.Replicate.Remote.Local() && o.Replicate.Target == t.Replicate.Target {
					return nil, userErr("task %s already replicates to %s", o.Name, o.Replicate.Target)
				}
			}
			if s.Dataset != "" && (t.Replicate.Target == s.Dataset || strings.HasPrefix(t.Replicate.Target, s.Dataset+"/")) {
				return nil, userErr("the destination cannot be inside the share itself")
			}
		}
	case protect.KindBackup:
		if t.Backup.Password == "" {
			return nil, userErr("set a password for the backup repository (keep it somewhere safe: without it the backups cannot be read)")
		}
		if strings.HasPrefix(t.Backup.Repository, "/") && strings.HasPrefix(filepath.Clean(t.Backup.Repository)+"/", s.Path+"/") {
			return nil, userErr("the repository cannot be inside the share it backs up")
		}
		pk = append(pk, platform.PkgRestic)
		if strings.HasPrefix(t.Backup.Repository, "rclone:") {
			pk = append(pk, platform.PkgRclone)
		}
	case protect.KindSync:
		if _, ok := a.cloudColl().Get(t.Sync.Remote); !ok {
			return nil, userErr("there is no cloud account %s", t.Sync.Remote)
		}
		pk = append(pk, platform.PkgRclone)
	}
	save := func() error { return a.taskColl().Put(t) }
	if len(pk) == 0 {
		if err := save(); err != nil {
			return nil, err
		}
		return nil, nil
	}
	plan := engine.Plan{Title: "Set up task " + t.Name, Owner: "tools", Steps: []engine.Step{{
		Title: "Install the tools the task needs", Detail: fmt.Sprint(pk),
		Do: func(ctx context.Context, tx *engine.Tx) error { return tx.NeedPackages(ctx, pk...) },
	}}}
	return a.Jobs.Start(plan, user, save), nil
}

// DeleteTask removes a task (copies already made stay where they are).
func (a *App) DeleteTask(id string) error {
	t, ok := a.taskColl().Get(id)
	if !ok {
		return userErr("there is no task %s", id)
	}
	taskMu.Lock()
	if c := running[id]; c != nil {
		c()
	}
	taskMu.Unlock()
	if t.Replicate != nil {
		// Its snapshots are kept only for it: let them go like any expired snapshot.
		a.releaseReplSnapshots(context.Background(), t, "")
	}
	for _, r := range a.runColl().List() {
		if r.Task == id {
			_ = a.runColl().Delete(r.Key())
		}
	}
	return a.taskColl().Delete(id)
}

// RunTask starts a run now; it continues in the background.
func (a *App) RunTask(id string, manual bool) error {
	t, ok := a.taskColl().Get(id)
	if !ok {
		return userErr("there is no task %s", id)
	}
	taskMu.Lock()
	if running[id] != nil {
		taskMu.Unlock()
		return userErr("task %s is running already", t.Name)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 48*time.Hour)
	running[id] = cancel
	taskMu.Unlock()
	run := protect.Run{Task: id, Start: time.Now().UTC(), Running: true, Manual: manual}
	_ = a.runColl().Put(runRec{run})
	go func() {
		defer func() {
			cancel()
			taskMu.Lock()
			delete(running, id)
			taskMu.Unlock()
		}()
		log := &protect.Log{}
		summary, bytes, err := a.execute(ctx, t, log)
		run.Running, run.End, run.Summary, run.Bytes, run.Log = false, time.Now().UTC(), summary, bytes, log.String()
		run.OK = err == nil
		if err != nil {
			run.Error = err.Error()
			a.Log.Warn("task failed", "task", t.Name, "error", err)
		} else {
			a.Log.Info("task done", "task", t.Name, "summary", summary)
		}
		_ = a.runColl().Put(runRec{run})
		a.trimRuns(id)
	}()
	return nil
}

// StopTask cancels a running task.
func (a *App) StopTask(id string) error {
	taskMu.Lock()
	defer taskMu.Unlock()
	c := running[id]
	if c == nil {
		return userErr("the task is not running")
	}
	c()
	return nil
}

func (a *App) trimRuns(id string) {
	var mine []runRec
	for _, r := range a.runColl().List() {
		if r.Task == id {
			mine = append(mine, r)
		}
	}
	sort.Slice(mine, func(i, j int) bool { return mine[i].Start.After(mine[j].Start) })
	for i := 50; i < len(mine); i++ {
		_ = a.runColl().Delete(mine[i].Key())
	}
}

func (a *App) execute(ctx context.Context, t protect.Task, log *protect.Log) (string, int64, error) {
	s, ok := a.Share(t.Share)
	if !ok {
		return "", 0, fmt.Errorf("share %s is gone", t.Share)
	}
	host := hostname()
	switch t.Kind {
	case protect.KindReplicate:
		return a.replicate(ctx, t, s.Name, target(s), log)
	case protect.KindBackup:
		x := protect.Restic{B: *t.Backup, Task: t.ID, CacheDir: filepath.Join(a.StateDir, "cache", "restic"), SSH: a.SSH()}
		sum, err := x.Run(ctx, host, s.Path, log)
		msg := ""
		if sum.SnapshotID != "" {
			msg = fmt.Sprintf("backup %s: %d files (%d new, %d changed), %s added", shortID(sum.SnapshotID), sum.TotalFiles, sum.FilesNew, sum.FilesChanged, human(sum.DataAdded))
		}
		return msg, sum.DataAdded, err
	case protect.KindSync:
		if err := a.writeRcloneConf(ctx); err != nil {
			return "", 0, err
		}
		res, err := a.rclone(t.Sync.Remote).Run(ctx, *t.Sync, s.Path, log)
		msg := fmt.Sprintf("%d files copied (%s), %d deleted", res.Transfers, human(res.Bytes), res.Deletes)
		if res.Errors > 0 {
			msg += fmt.Sprintf(", %d errors", res.Errors)
		}
		return msg, res.Bytes, err
	}
	return "", 0, fmt.Errorf("unknown task kind")
}

func shortID(s string) string {
	if len(s) > 8 {
		return s[:8]
	}
	return s
}

func human(n int64) string {
	u := []string{"B", "KB", "MB", "GB", "TB"}
	f := float64(n)
	i := 0
	for f >= 1000 && i < len(u)-1 {
		f /= 1000
		i++
	}
	if i == 0 {
		return fmt.Sprintf("%d B", n)
	}
	return fmt.Sprintf("%.1f %s", f, u[i])
}

func replTag(t protect.Task) string { return "repl:" + t.ID }

// replicate takes a snapshot for the task, sends it, and lets the task's older snapshots go
// (the newest sent one stays: it is the base of the next increment).
func (a *App) replicate(ctx context.Context, t protect.Task, share string, tg snapshots.Target, log *protect.Log) (string, int64, error) {
	snapMu.Lock()
	name, err := snapshots.Create(ctx, a.Host.Runner, tg, time.Now().UTC())
	if err == nil {
		ts, _ := snapshots.TimeOf(name)
		err = a.snapMeta().Put(snapshots.Meta{Share: share, Name: name, Time: ts, Schedules: []string{replTag(t)}})
	}
	snapMu.Unlock()
	if err != nil {
		return "", 0, fmt.Errorf("could not take the snapshot to send: %w", err)
	}
	res, err := protect.RunReplication(ctx, a.SSH(), a.Host.Runner, tg, *t.Replicate, name, log)
	if err != nil {
		// The new snapshot is no base: the last one that arrived stays the base.
		a.dropReplTag(ctx, t, share, tg, name)
		return "", res.Bytes, err
	}
	a.releaseReplSnapshots(ctx, t, name)
	kind := "changes since " + res.Base
	if res.Base == "" {
		kind = "full copy"
	}
	msg := fmt.Sprintf("%s sent (%s, %s)", name, kind, human(res.Bytes))
	if len(res.PrunedThere) > 0 {
		msg += fmt.Sprintf("; %d old snapshot(s) deleted at the destination", len(res.PrunedThere))
	}
	return msg, res.Bytes, nil
}

// dropReplTag removes the task's tag from one snapshot and deletes it if nothing else keeps it.
func (a *App) dropReplTag(ctx context.Context, t protect.Task, share string, tg snapshots.Target, name string) {
	snapMu.Lock()
	defer snapMu.Unlock()
	m, ok := a.snapMeta().Get(share + "@" + name)
	if !ok {
		return
	}
	var keep []string
	for _, s := range m.Schedules {
		if s != replTag(t) {
			keep = append(keep, s)
		}
	}
	m.Schedules = keep
	if len(keep) == 0 && !m.Manual {
		if err := snapshots.Destroy(ctx, a.Host.Runner, tg, name); err == nil {
			_ = a.snapMeta().Delete(m.Key())
		}
		return
	}
	_ = a.snapMeta().Put(m)
}

// releaseReplSnapshots drops the task's tag from all its snapshots but keep.
func (a *App) releaseReplSnapshots(ctx context.Context, t protect.Task, keep string) {
	s, ok := a.Share(t.Share)
	if !ok {
		return
	}
	for _, m := range a.snapMeta().List() {
		if m.Share == s.Name && m.Name != keep {
			for _, sc := range m.Schedules {
				if sc == replTag(t) {
					a.dropReplTag(ctx, t, s.Name, target(s), m.Name)
					break
				}
			}
		}
	}
}

// TaskScheduler starts due tasks; the daemon runs it every minute.
func (a *App) TaskScheduler(ctx context.Context) {
	tk := time.NewTicker(time.Minute)
	defer tk.Stop()
	// A run that was going when the daemon stopped did not finish.
	for _, r := range a.runColl().List() {
		if r.Running {
			r.Running, r.End, r.Error = false, time.Now().UTC(), "interrupted: Haznedar stopped during the run"
			_ = a.runColl().Put(r)
		}
	}
	for {
		select {
		case <-ctx.Done():
			taskMu.Lock()
			for _, c := range running {
				c()
			}
			taskMu.Unlock()
			return
		case <-tk.C:
		}
		now := time.Now()
		last := map[string]time.Time{}
		for _, r := range a.runColl().List() {
			if r.Start.After(last[r.Task]) {
				last[r.Task] = r.Start
			}
		}
		for _, t := range a.taskColl().List() {
			if t.Enabled && t.Schedule.Due(now, last[t.ID]) {
				if err := a.RunTask(t.ID, false); err != nil {
					a.Log.Warn("scheduled task not started", "task", t.Name, "error", err)
				}
			}
		}
	}
}

// taskIssues are the monitor's problems about tasks: the last run of an enabled task failed.
func (a *App) taskIssues() []monitor.Issue {
	last := map[string]protect.Run{}
	for _, r := range a.runColl().List() {
		if !r.Running && r.Start.After(last[r.Task].Start) {
			last[r.Task] = r.Run
		}
	}
	var out []monitor.Issue
	for _, t := range a.taskColl().List() {
		r, ok := last[t.ID]
		if !t.Enabled || !ok || r.OK {
			continue
		}
		out = append(out, monitor.Issue{ID: "task:" + t.ID + ":failed", Severity: monitor.Warning,
			Subject: "task " + t.Name, Text: "The last run failed: " + firstLine(r.Error)})
	}
	return out
}

func firstLine(s string) string {
	s, _, _ = strings.Cut(s, "\n")
	if len(s) > 300 {
		s = s[:300] + "…"
	}
	return s
}

// --- backups ---------------------------------------------------------------------------------

// BackupSnapshots lists a backup task's backups in its repository.
func (a *App) BackupSnapshots(ctx context.Context, id string) ([]protect.Snapshot, error) {
	t, ok := a.taskColl().Get(id)
	if !ok || t.Backup == nil {
		return nil, userErr("there is no backup task %s", id)
	}
	x := protect.Restic{B: *t.Backup, Task: t.ID, CacheDir: filepath.Join(a.StateDir, "cache", "restic"), SSH: a.SSH()}
	s, err := x.Snapshots(ctx)
	if s == nil {
		s = []protect.Snapshot{}
	}
	return s, err
}

// RestoreBackup restores a backup into a new folder in its share ("restored-<time>"), as a run
// of the task. Nothing in the share is overwritten.
func (a *App) RestoreBackup(id, snapshot string) (string, error) {
	t, ok := a.taskColl().Get(id)
	if !ok || t.Backup == nil {
		return "", userErr("there is no backup task %s", id)
	}
	s, ok := a.Share(t.Share)
	if !ok {
		return "", userErr("share %s is gone", t.Share)
	}
	if !hexID(snapshot) {
		return "", userErr("%q is not a backup id", snapshot)
	}
	dest := filepath.Join(s.Path, "restored-"+time.Now().Format("2006-01-02_15.04.05"))
	taskMu.Lock()
	if running[id] != nil {
		taskMu.Unlock()
		return "", userErr("the task is running; restore when it is done")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 48*time.Hour)
	running[id] = cancel
	taskMu.Unlock()
	run := protect.Run{Task: id, Start: time.Now().UTC(), Running: true, Manual: true, Summary: "restoring " + shortID(snapshot) + " to " + dest}
	_ = a.runColl().Put(runRec{run})
	go func() {
		defer func() {
			cancel()
			taskMu.Lock()
			delete(running, id)
			taskMu.Unlock()
		}()
		log := &protect.Log{}
		x := protect.Restic{B: *t.Backup, Task: t.ID, CacheDir: filepath.Join(a.StateDir, "cache", "restic"), SSH: a.SSH()}
		err := x.Restore(ctx, snapshot, s.Path, dest, log)
		run.Running, run.End, run.Log, run.OK = false, time.Now().UTC(), log.String(), err == nil
		if err != nil {
			run.Error = err.Error()
		} else {
			run.Summary = "restored " + shortID(snapshot) + " to " + dest
		}
		_ = a.runColl().Put(runRec{run})
	}()
	return dest, nil
}

func hexID(s string) bool {
	if len(s) < 8 || len(s) > 64 {
		return false
	}
	for _, c := range s {
		if !strings.ContainsRune("0123456789abcdef", c) {
			return false
		}
	}
	return true
}

// --- remote servers ----------------------------------------------------------------------------

// ServerKeys reads a server's host keys to show their fingerprints before they are trusted.
func (a *App) ServerKeys(ctx context.Context, r protect.Remote) (string, []string, error) {
	if err := r.Validate(); err != nil || r.Local() {
		return "", nil, userErr("give a server name or address")
	}
	k, fp, err := a.SSH().Scan(ctx, r)
	if err != nil {
		return "", nil, &UserError{Msg: err.Error()}
	}
	return k, fp, nil
}

// TrustServer stores a server's host keys (after the person compared the fingerprints).
func (a *App) TrustServer(r protect.Remote, keys string) error {
	if err := r.Validate(); err != nil || r.Local() {
		return userErr("give a server name or address")
	}
	return a.SSH().Trust(r, keys)
}

// TestReplication checks a replication destination before the task is saved.
func (a *App) TestReplication(ctx context.Context, share string, rep protect.Replicate) (string, error) {
	s, ok := a.Share(share)
	if !ok {
		return "", userErr("there is no share %s", share)
	}
	if err := rep.Remote.Validate(); err != nil {
		return "", &UserError{Msg: err.Error()}
	}
	if !rep.Remote.Local() && !a.SSH().Trusted(rep.Remote) {
		return "", userErr("confirm the server's identity first")
	}
	msg, err := protect.CheckDestination(ctx, a.SSH(), target(s), rep)
	if err != nil {
		return "", &UserError{Msg: err.Error()}
	}
	return msg, nil
}

// --- cloud accounts ----------------------------------------------------------------------------

// CloudAccounts lists the cloud accounts without their secrets.
func (a *App) CloudAccounts() []map[string]any {
	out := []map[string]any{}
	for _, c := range a.cloudColl().List() {
		set := []string{}
		st := map[string]string{}
		for k, v := range c.Settings {
			if protect.Secret(c.Type, k) {
				if v != "" {
					set = append(set, k)
				}
				st[k] = ""
				continue
			}
			st[k] = v
		}
		out = append(out, map[string]any{"name": c.Name, "type": c.Type, "settings": st, "secretsSet": set})
	}
	return out
}

// SaveCloudAccount stores an account (empty secrets keep the saved ones) and checks it.
func (a *App) SaveCloudAccount(ctx context.Context, c protect.CloudAccount) error {
	if old, ok := a.cloudColl().Get(c.Name); ok && old.Type == c.Type {
		for k, v := range c.Settings {
			if v == "" && protect.Secret(c.Type, k) {
				c.Settings[k] = old.Settings[k]
			}
		}
	}
	if c.Settings == nil {
		c.Settings = map[string]string{}
	}
	if err := c.Validate(); err != nil {
		return &UserError{Msg: err.Error()}
	}
	if !a.Host.Runner.LookPath("rclone") {
		j := a.Jobs.Run(engine.Plan{Title: "Install rclone", Owner: "tools", Steps: []engine.Step{{Title: "Install rclone", Detail: "rclone",
			Do: func(ctx context.Context, tx *engine.Tx) error { return tx.NeedPackages(ctx, platform.PkgRclone) }}}}, "root", nil)
		if j.Result != nil && !j.Result.OK {
			return fmt.Errorf("rclone could not be installed: %s", j.Result.Error)
		}
	}
	if err := a.cloudColl().Put(c); err != nil {
		return err
	}
	return a.writeRcloneConf(ctx)
}

// TestCloudAccount lists the top of the account.
func (a *App) TestCloudAccount(ctx context.Context, name string) error {
	if _, ok := a.cloudColl().Get(name); !ok {
		return userErr("there is no cloud account %s", name)
	}
	if err := a.writeRcloneConf(ctx); err != nil {
		return err
	}
	if err := a.rclone(name).Test(ctx, name); err != nil {
		return &UserError{Msg: err.Error()}
	}
	return nil
}

// DeleteCloudAccount removes an account no task uses.
func (a *App) DeleteCloudAccount(ctx context.Context, name string) error {
	for _, t := range a.taskColl().List() {
		if t.Sync != nil && t.Sync.Remote == name {
			return userErr("task %s uses this account", t.Name)
		}
	}
	if err := a.cloudColl().Delete(name); err != nil {
		return err
	}
	return a.writeRcloneConf(ctx)
}

func (a *App) writeRcloneConf(ctx context.Context) error {
	accts := a.cloudColl().List()
	if len(accts) == 0 {
		_ = os.Remove(a.rcloneConf())
		return nil
	}
	return protect.RcloneConfig(ctx, a.rcloneConf(), accts)
}

// sharedTasks lists the tasks of a share (a share with tasks cannot be deleted).
func (a *App) sharedTasks(share string) []string {
	var out []string
	for _, t := range a.taskColl().List() {
		if t.Share == share {
			out = append(out, t.Name)
		}
	}
	return out
}

// rclone runs rclone for cloud account name.
func (a *App) rclone(name string) protect.Rclone {
	c, _ := a.cloudColl().Get(name)
	return protect.Rclone{Config: a.rcloneConf(), Insecure: c.Settings[protect.SkipTLSVerify] == "true"}
}
