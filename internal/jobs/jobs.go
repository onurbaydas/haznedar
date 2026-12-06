// Package jobs runs plans in the background and keeps their progress for the UI and the CLI
// to follow. The history of finished jobs is the activity log ("who did what, when, and did
// it work") and is kept in jobs.jsonl.
package jobs

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/onurbaydas/haznedar/internal/engine"
)

// Status of a job.
type Status string

const (
	Running Status = "running"
	Done    Status = "done"
	Failed  Status = "failed"
)

// Job is one plan being applied (or already applied).
type Job struct {
	ID     string              `json:"id"`
	Title  string              `json:"title"`
	Owner  string              `json:"owner"`
	User   string              `json:"user"`
	Status Status              `json:"status"`
	Steps  []map[string]string `json:"steps"`
	Events []engine.Event      `json:"events"`
	Result *engine.Result      `json:"result,omitempty"`
	Start  time.Time           `json:"start"`
	End    *time.Time          `json:"end,omitempty"`
}

// Manager runs and remembers jobs.
type Manager struct {
	mu   sync.Mutex
	jobs []*Job
	eng  *engine.Engine
	log  string
	// After runs when a job finishes (the caller saves state, refreshes caches …).
	After func(j *Job)
}

// New returns a manager applying plans with eng and logging to dir/jobs.jsonl.
func New(eng *engine.Engine, dir string) *Manager {
	m := &Manager{eng: eng, log: filepath.Join(dir, "jobs.jsonl")}
	m.loadHistory()
	return m
}

func (m *Manager) loadHistory() {
	b, err := os.ReadFile(m.log)
	if err != nil {
		return
	}
	dec := json.NewDecoder(bytesReader(b))
	for dec.More() {
		var j Job
		if dec.Decode(&j) != nil {
			break
		}
		m.jobs = append(m.jobs, &j)
	}
	if len(m.jobs) > 500 {
		m.jobs = m.jobs[len(m.jobs)-500:]
	}
}

func newID() string {
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// Start applies p in the background; onSuccess runs (inside the job) after the plan
// succeeded and before the job is marked done, typically to save the object in the store.
func (m *Manager) Start(p engine.Plan, user string, onSuccess func() error) *Job {
	j := &Job{ID: newID(), Title: p.Title, Owner: p.Owner, User: user, Status: Running, Steps: engine.Describe(p), Start: time.Now().UTC()}
	m.mu.Lock()
	m.jobs = append(m.jobs, j)
	m.mu.Unlock()
	go m.run(j, p, onSuccess)
	return j
}

// Run applies p and waits for it (the CLI and tests).
func (m *Manager) Run(p engine.Plan, user string, onSuccess func() error) *Job {
	j := &Job{ID: newID(), Title: p.Title, Owner: p.Owner, User: user, Status: Running, Steps: engine.Describe(p), Start: time.Now().UTC()}
	m.mu.Lock()
	m.jobs = append(m.jobs, j)
	m.mu.Unlock()
	m.run(j, p, onSuccess)
	return j
}

func (m *Manager) run(j *Job, p engine.Plan, onSuccess func() error) {
	res := m.eng.Apply(context.Background(), p, func(e engine.Event) {
		m.mu.Lock()
		j.Events = append(j.Events, e)
		m.mu.Unlock()
	})
	if res.OK && onSuccess != nil {
		if err := onSuccess(); err != nil {
			res.OK = false
			res.Error = "the changes were made but could not be saved: " + err.Error()
		}
	}
	now := time.Now().UTC()
	m.mu.Lock()
	j.Result = &res
	j.End = &now
	j.Status = Done
	if !res.OK {
		j.Status = Failed
	}
	b, _ := json.Marshal(j)
	m.mu.Unlock()
	if f, err := os.OpenFile(m.log, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600); err == nil {
		_, _ = f.Write(append(b, '\n'))
		_ = f.Close()
	}
	if m.After != nil {
		m.After(j)
	}
}

// Get returns a copy of job id.
func (m *Manager) Get(id string) (Job, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, j := range m.jobs {
		if j.ID == id {
			c := *j
			c.Events = append([]engine.Event(nil), j.Events...)
			return c, true
		}
	}
	return Job{}, false
}

// List returns the newest jobs first, without their event lists.
func (m *Manager) List(limit int) []Job {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []Job
	for i := len(m.jobs) - 1; i >= 0 && len(out) < limit; i-- {
		c := *m.jobs[i]
		c.Events = nil
		out = append(out, c)
	}
	return out
}
