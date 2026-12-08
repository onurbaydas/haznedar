package app

import (
	"context"
	"errors"
	"os"
	"sync"
	"time"

	"github.com/onurbaydas/haznedar/internal/monitor"
	"github.com/onurbaydas/haznedar/internal/storage"
	"github.com/onurbaydas/haznedar/internal/store"
)

// alertState is the open problems and their history (one store object).
type alertState struct {
	Open      map[string]monitor.Open `json:"open"`
	History   []monitor.Event         `json:"history"`
	LastCheck time.Time               `json:"lastCheck"`
	LastSent  time.Time               `json:"lastSent,omitempty"`
	LastError string                  `json:"lastError,omitempty"` // the last delivery failure
}

func (alertState) Key() string { return "alerts" }

const historyMax = 500

func (a *App) notifyColl() store.Coll[monitor.Settings] {
	return store.C[monitor.Settings](a.Store, "notify")
}
func (a *App) maintColl() store.Coll[monitor.Maintenance] {
	return store.C[monitor.Maintenance](a.Store, "maintenance")
}
func (a *App) runsColl() store.Coll[monitor.Runs] {
	return store.C[monitor.Runs](a.Store, "maintenance-runs")
}
func (a *App) alertColl() store.Coll[alertState] { return store.C[alertState](a.Store, "alerts") }

// monMu serialises checks: the loop, "check now" and test messages.
var monMu sync.Mutex

// observed is the last look at pools and disks, shared with the metrics endpoint so that a
// scrape never runs smartctl (and never wakes a sleeping disk).
type observed struct {
	mu        sync.Mutex
	pools     []storage.PoolStatus
	disks     []DiskInfo
	at        time.Time
	smartAt   time.Time
	diskByKey map[string]DiskInfo // last SMART reading per disk id, kept while a disk sleeps
}

var obs = &observed{diskByKey: map[string]DiskInfo{}}

// NotifySettings returns the notification settings (defaults when none were saved).
func (a *App) NotifySettings() monitor.Settings {
	if s, ok := a.notifyColl().Get("notify"); ok {
		return s
	}
	return monitor.DefaultSettings()
}

// MaintenanceSettings returns the maintenance schedule (defaults when none was saved).
func (a *App) MaintenanceSettings() monitor.Maintenance {
	if m, ok := a.maintColl().Get("maintenance"); ok {
		return m
	}
	return monitor.DefaultMaintenance()
}

// SaveNotifySettings stores s. Secrets left empty keep their saved value, so the UI never has
// to show them.
func (a *App) SaveNotifySettings(s monitor.Settings) error {
	old := a.NotifySettings()
	if s.Email.Password == "" && s.Email.User != "" && s.Email.User == old.Email.User {
		s.Email.Password = old.Email.Password
	}
	for i, w := range s.Webhooks {
		if w.Token != "" {
			continue
		}
		for _, o := range old.Webhooks {
			if o.Name == w.Name && o.URL == w.URL {
				s.Webhooks[i].Token = o.Token
			}
		}
	}
	if s.Webhooks == nil {
		s.Webhooks = []monitor.Webhook{}
	}
	if err := s.Validate(); err != nil {
		return userErr("%s", err.Error())
	}
	return a.notifyColl().Put(s)
}

// SaveMaintenance stores the maintenance schedule.
func (a *App) SaveMaintenance(m monitor.Maintenance) error {
	if err := m.Validate(); err != nil {
		return userErr("%s", err.Error())
	}
	return a.maintColl().Put(m)
}

// MonitorView is everything the monitoring page shows.
type MonitorView struct {
	Open        []monitor.Open      `json:"open"`
	History     []monitor.Event     `json:"history"`
	LastCheck   time.Time           `json:"lastCheck"`
	LastSent    time.Time           `json:"lastSent,omitempty"`
	LastError   string              `json:"lastError,omitempty"`
	Notify      monitor.Settings    `json:"notify"` // secrets removed
	PasswordSet bool                `json:"passwordSet"`
	TokensSet   []string            `json:"tokensSet"` // webhooks with a saved token
	Maintenance monitor.Maintenance `json:"maintenance"`
	Tasks       []MaintenanceTask   `json:"tasks"`
}

// MaintenanceTask is one scheduled check of one disk or pool.
type MaintenanceTask struct {
	Kind     string    `json:"kind"`   // short, long, scrub
	Target   string    `json:"target"` // disk name or pool name
	Last     time.Time `json:"last,omitempty"`
	BySystem string    `json:"bySystem,omitempty"` // the system schedules this itself (where)
	NoSMART  bool      `json:"noSmart,omitempty"`  // the disk has no SMART: nothing to test
}

// Monitor returns the monitoring state.
func (a *App) Monitor(ctx context.Context) MonitorView {
	st, _ := a.alertColl().Get("alerts")
	v := MonitorView{Open: monitor.Sorted(st.Open), LastCheck: st.LastCheck, LastSent: st.LastSent, LastError: st.LastError}
	for i := len(st.History) - 1; i >= 0 && len(v.History) < 100; i-- {
		v.History = append(v.History, st.History[i])
	}
	n := a.NotifySettings()
	v.PasswordSet = n.Email.Password != ""
	n.Email.Password = ""
	v.TokensSet = []string{}
	for i, w := range n.Webhooks {
		if w.Token != "" {
			v.TokensSet = append(v.TokensSet, w.Name)
		}
		n.Webhooks[i].Token = ""
	}
	if n.Webhooks == nil {
		n.Webhooks = []monitor.Webhook{}
	}
	if n.Email.To == nil {
		n.Email.To = []string{}
	}
	v.Notify = n
	v.Maintenance = a.MaintenanceSettings()
	runs, _ := a.runsColl().Get("maintenance-runs")
	obs.mu.Lock()
	disks := append([]DiskInfo(nil), obs.disks...)
	obs.mu.Unlock()
	for _, d := range disks {
		id := monitor.DiskID(d.Name, d.Serial)
		no := !d.Health.Available && !d.Health.Standby
		v.Tasks = append(v.Tasks,
			MaintenanceTask{Kind: "short", Target: d.Name, Last: runs.Last["short:"+id], NoSMART: no},
			MaintenanceTask{Kind: "long", Target: d.Name, Last: runs.Last["long:"+id], NoSMART: no})
	}
	for _, p := range a.pools().List() {
		if !monitor.Scrubbable(p) {
			continue
		}
		v.Tasks = append(v.Tasks, MaintenanceTask{Kind: "scrub", Target: p.Name, Last: runs.Last["scrub:"+p.Name],
			BySystem: monitor.SystemScrub(ctx, a.Host.Runner, p)})
	}
	if v.Tasks == nil {
		v.Tasks = []MaintenanceTask{}
	}
	return v
}

func hostname() string {
	h, _ := os.Hostname()
	return h
}

// CheckNow looks at every pool (and, at most every 30 minutes or when forced, every disk's
// SMART data), updates the open problems and tells people about changes.
func (a *App) CheckNow(ctx context.Context, forceSMART bool) error {
	monMu.Lock()
	defer monMu.Unlock()
	now := time.Now()
	pools := a.Pools(ctx)
	a.tidyPools(ctx, pools)
	ds, err := storage.ListDisks(ctx, a.Host.Runner)
	if err != nil {
		return err
	}
	owner := map[string]string{}
	for _, p := range a.pools().List() {
		for _, d := range p.Disks {
			owner[d] = p.Name
		}
	}
	readSMART := a.Host.Runner.LookPath("smartctl") && (forceSMART || now.Sub(obs.smartAt) >= 30*time.Minute)
	var issues []monitor.Issue
	asleep := map[string]bool{}
	disks := make([]DiskInfo, 0, len(ds))
	obs.mu.Lock()
	for _, d := range ds {
		id := monitor.DiskID(d.Name, d.Serial)
		di := DiskInfo{Disk: d, Pool: owner[d.DevPath()]}
		if di.Pool == "" {
			di.Pool = owner[d.Path]
		}
		if readSMART {
			di.Health = storage.SMARTIfAwake(ctx, a.Host.Runner, d.Path)
			di.Health.Raw = nil
		} else {
			di.Health = storage.Health{Status: "unknown"}
		}
		prev, had := obs.diskByKey[id]
		if (!readSMART || di.Health.Standby) && had {
			// Not read this time: keep the last reading, and the alerts it raised.
			standby := di.Health.Standby
			di.Health = prev.Health
			di.Health.Standby = standby || prev.Health.Standby
			asleep["disk:"+id+":smart"] = true
		} else if di.Health.Standby || !readSMART {
			asleep["disk:"+id+":smart"] = true
		}
		obs.diskByKey[id] = di
		issues = append(issues, monitor.DiskIssues(d.Name, d.Model, d.Serial, di.Health)...)
		disks = append(disks, di)
	}
	obs.pools, obs.disks, obs.at = pools, disks, now
	if readSMART {
		obs.smartAt = now
	}
	obs.mu.Unlock()
	for _, p := range pools {
		issues = append(issues, monitor.PoolIssues(p)...)
	}
	issues = append(issues, a.taskIssues()...)

	st, _ := a.alertColl().Get("alerts")
	next, ch := monitor.Track(st.Open, issues, func(id string) bool { return asleep[id] }, now)
	for _, is := range ch.Opened {
		st.History = append(st.History, monitor.Event{Time: now, Kind: "opened", Issue: is})
	}
	for _, is := range ch.Changed {
		st.History = append(st.History, monitor.Event{Time: now, Kind: "changed", Issue: is})
	}
	for _, is := range ch.Resolved {
		st.History = append(st.History, monitor.Event{Time: now, Kind: "resolved", Issue: is})
	}
	if len(st.History) > historyMax {
		st.History = st.History[len(st.History)-historyMax:]
	}
	prevOpen := st.Open
	st.Open, st.LastCheck = next, now

	s := a.NotifySettings()
	if s.Configured() {
		// Problems nobody was told about yet (new ones, and ones from before a channel was set
		// up or while delivery failed) go out as "opened".
		pending := ch
		pending.Opened = nil
		for _, o := range monitor.Sorted(next) {
			if o.Notified.IsZero() {
				pending.Opened = append(pending.Opened, o.Issue)
			}
		}
		pending.Changed = nil // changed issues had Notified reset: they are in pending.Opened
		pending.Resolved = nil
		for _, is := range ch.Resolved {
			if !prevOpen[is.ID].Notified.IsZero() { // only say "resolved" about what was announced
				pending.Resolved = append(pending.Resolved, is)
			}
		}
		remind := monitor.Reminders(next, time.Duration(s.RemindHours)*time.Hour, now)
		if m, ok := monitor.Compose(hostname(), s, pending, remind, now); ok {
			errs := monitor.Sender{}.Send(ctx, s, m)
			if len(errs) == 0 {
				st.LastSent, st.LastError = now, ""
				for _, is := range m.Issues {
					if o, ok := next[is.ID]; ok {
						o.Notified = now
						next[is.ID] = o
					}
				}
			} else {
				st.LastError = errors.Join(errs...).Error()
				a.Log.Warn("alert delivery failed", "err", st.LastError)
			}
		}
	}
	return a.alertColl().Put(st)
}

// TestNotification sends a test message to every configured channel.
func (a *App) TestNotification(ctx context.Context) error {
	s := a.NotifySettings()
	if !s.Configured() {
		return userErr("set up e-mail or a webhook first")
	}
	h := hostname()
	m := monitor.Message{Host: h, Time: time.Now(), Event: "test", Severity: "info",
		Title:  "[" + h + "] Haznedar test message",
		Issues: []monitor.Issue{{Subject: "Haznedar", Text: "Alerts from this server reach you here."}}}
	if errs := (monitor.Sender{}).Send(ctx, s, m); len(errs) > 0 {
		return userErr("%s", errors.Join(errs...).Error())
	}
	return nil
}

// Scrub starts a pool check now.
func (a *App) Scrub(ctx context.Context, pool string) error {
	p, ok := a.pools().Get(pool)
	if !ok {
		return userErr("there is no pool %s", pool)
	}
	if !monitor.Scrubbable(p) {
		return userErr("%s pools have no scrub; the file system is checked by the system's own tools", p.Type)
	}
	s := storage.Status(ctx, a.Host.Runner, p)
	if s.Activity != "" {
		return userErr("the pool is busy: %s", s.Activity)
	}
	if err := monitor.StartScrub(ctx, a.Host.Runner, p, s.Activity); err != nil {
		return err
	}
	a.noteRun("scrub:"+p.Name, time.Now())
	return nil
}

func (a *App) noteRun(key string, t time.Time) {
	runs, _ := a.runsColl().Get("maintenance-runs")
	if runs.Last == nil {
		runs.Last = map[string]time.Time{}
	}
	runs.Last[key] = t
	if err := a.runsColl().Put(runs); err != nil {
		a.Log.Warn("could not record maintenance run", "err", err)
	}
}

// RunMaintenance starts the SMART self-tests and scrubs that are due at t.
func (a *App) RunMaintenance(ctx context.Context, t time.Time) {
	m := a.MaintenanceSettings()
	runs, _ := a.runsColl().Get("maintenance-runs")
	if runs.Last == nil {
		runs.Last = map[string]time.Time{}
	}
	changed := false
	first := func(key string, offset time.Duration) time.Time {
		// A target seen for the first time: stagger long tests and scrubs so the first night
		// does not run everything at once (short tests may start right away).
		if _, ok := runs.Last[key]; !ok && offset > 0 {
			runs.Last[key] = t.Add(-offset)
			changed = true
		}
		return runs.Last[key]
	}
	obs.mu.Lock()
	disks := append([]DiskInfo(nil), obs.disks...)
	obs.mu.Unlock()
	for _, d := range disks {
		if !d.Health.Available || d.Health.TestRunning {
			continue
		}
		id := monitor.DiskID(d.Name, d.Serial)
		lk, sk := "long:"+id, "short:"+id
		kind := ""
		switch {
		case monitor.Due(m.SmartLong, first(lk, 15*24*time.Hour), m.Hour, t):
			kind = "long"
		case monitor.Due(m.SmartShort, runs.Last[sk], m.Hour, t):
			kind = "short"
		}
		if kind == "" {
			continue
		}
		if err := storage.SelfTest(ctx, a.Host.Runner, d.Path, kind); err != nil {
			a.Log.Warn("could not start a SMART self-test", "disk", d.Name, "kind", kind, "err", err)
			continue
		}
		a.Log.Info("SMART self-test started", "disk", d.Name, "kind", kind)
		runs.Last[kind+":"+id] = t
		if kind == "long" {
			runs.Last[sk] = t // a long test includes what a short one checks
		}
		changed = true
	}
	for _, p := range a.pools().List() {
		key := "scrub:" + p.Name
		if !monitor.Scrubbable(p) || !monitor.Due(m.Scrub, first(key, time.Nanosecond), m.Hour, t) {
			continue
		}
		if by := monitor.SystemScrub(ctx, a.Host.Runner, p); by != "" {
			continue
		}
		s := storage.Status(ctx, a.Host.Runner, p)
		if s.Health != "online" {
			continue // a degraded pool is not stressed further; the alert says what to do
		}
		if err := monitor.StartScrub(ctx, a.Host.Runner, p, s.Activity); err != nil {
			a.Log.Warn("could not start a scrub", "pool", p.Name, "err", err)
			continue
		}
		a.Log.Info("scrub started", "pool", p.Name)
		runs.Last[key] = t
		changed = true
	}
	if changed {
		if err := a.runsColl().Put(runs); err != nil {
			a.Log.Warn("could not record maintenance runs", "err", err)
		}
	}
}

// MonitorLoop checks the system every five minutes and runs maintenance when it is due.
func (a *App) MonitorLoop(ctx context.Context) {
	select {
	case <-ctx.Done():
		return
	case <-time.After(30 * time.Second): // let the system settle after boot
	}
	tk := time.NewTicker(5 * time.Minute)
	defer tk.Stop()
	for {
		if err := a.CheckNow(ctx, false); err != nil && !errors.Is(err, context.Canceled) {
			a.Log.Warn("health check failed", "err", err)
		}
		a.RunMaintenance(ctx, time.Now())
		select {
		case <-ctx.Done():
			return
		case <-tk.C:
		}
	}
}

// Observed returns the last look at pools and disks, for metrics.
func (a *App) Observed() (pools []storage.PoolStatus, disks []DiskInfo, at time.Time, open []monitor.Open) {
	obs.mu.Lock()
	pools, disks, at = obs.pools, obs.disks, obs.at
	obs.mu.Unlock()
	st, _ := a.alertColl().Get("alerts")
	return pools, disks, at, monitor.Sorted(st.Open)
}
