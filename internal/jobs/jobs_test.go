package jobs

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/onurbaydas/haznedar/internal/engine"
	"github.com/onurbaydas/haznedar/internal/platform"
	"github.com/onurbaydas/haznedar/internal/sysrun"
)

func newManager(t *testing.T, dir string) *Manager {
	t.Helper()
	h := &platform.Host{OS: platform.OSRelease{ID: "debian", Family: platform.Debian}, Runner: sysrun.NewFake()}
	e, err := engine.New(h, filepath.Join(dir, "engine"))
	if err != nil {
		t.Fatal(err)
	}
	e.Root = filepath.Join(dir, "fs")
	return New(e, dir)
}

func plan(title string, fail error) engine.Plan {
	return engine.Plan{Title: title, Owner: "test:" + title, Steps: []engine.Step{
		{Title: "first", Do: func(context.Context, *engine.Tx) error { return nil }},
		{Title: "second", Do: func(context.Context, *engine.Tx) error { return fail }},
	}}
}

func TestRunDoneAndFailed(t *testing.T) {
	m := newManager(t, t.TempDir())
	saved := 0
	j := m.Run(plan("ok", nil), "alice", func() error { saved++; return nil })
	if j.Status != Done || !j.Result.OK || j.End == nil || saved != 1 || j.User != "alice" || len(j.Steps) != 2 {
		t.Fatalf("ok job: %+v saved=%d", j, saved)
	}
	j = m.Run(plan("bad", errors.New("disk on fire")), "alice", func() error { saved++; return nil })
	if j.Status != Failed || j.Result.OK || saved != 1 {
		t.Fatalf("failed job: %+v; onSuccess ran %d times", j, saved)
	}
	if len(j.Events) == 0 {
		t.Fatal("no events kept")
	}
}

// When the changes were made but the caller could not save them, the job failed.
func TestOnSuccessErrorFailsTheJob(t *testing.T) {
	m := newManager(t, t.TempDir())
	j := m.Run(plan("ok", nil), "", func() error { return errors.New("store full") })
	if j.Status != Failed || j.Result.Error != "the changes were made but could not be saved: store full" {
		t.Fatalf("%+v", j.Result)
	}
}

func TestStartRunsInTheBackground(t *testing.T) {
	m := newManager(t, t.TempDir())
	release := make(chan struct{})
	finished := make(chan *Job, 1)
	m.After = func(j *Job) { finished <- j }
	p := engine.Plan{Title: "slow", Owner: "test:slow", Steps: []engine.Step{{Title: "wait", Do: func(context.Context, *engine.Tx) error { <-release; return nil }}}}
	j := m.Start(p, "bob", nil)
	if g, ok := m.Get(j.ID); !ok || g.Status != Running {
		t.Fatalf("while running: %+v %v", g, ok)
	}
	close(release)
	select {
	case <-finished:
	case <-time.After(5 * time.Second):
		t.Fatal("the job did not finish")
	}
	if g, _ := m.Get(j.ID); g.Status != Done {
		t.Fatalf("after: %s", g.Status)
	}
	if _, ok := m.Get("nope"); ok {
		t.Fatal("found a job that does not exist")
	}
}

func TestListNewestFirstWithLimit(t *testing.T) {
	m := newManager(t, t.TempDir())
	for _, n := range []string{"a", "b", "c"} {
		m.Run(plan(n, nil), "", nil)
	}
	l := m.List(2)
	if len(l) != 2 || l[0].Title != "c" || l[1].Title != "b" || l[0].Events != nil {
		t.Fatalf("%+v", l)
	}
}

func TestHistoryIsReadBack(t *testing.T) {
	dir := t.TempDir()
	m := newManager(t, dir)
	m.Run(plan("a", nil), "", nil)
	m.Run(plan("b", errors.New("x")), "", nil)
	l := newManager(t, dir).List(10)
	if len(l) != 2 || l[0].Title != "b" || l[0].Status != Failed || l[1].Status != Done {
		t.Fatalf("%+v", l)
	}
}

// A damaged line (a cut write) ends the history there instead of failing the start.
func TestDamagedHistory(t *testing.T) {
	dir := t.TempDir()
	m := newManager(t, dir)
	m.Run(plan("a", nil), "", nil)
	f, err := os.OpenFile(filepath.Join(dir, "jobs.jsonl"), os.O_APPEND|os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = f.WriteString(`{"id":"cut","title":`)
	f.Close()
	l := newManager(t, dir).List(10)
	if len(l) != 1 || l[0].Title != "a" {
		t.Fatalf("%+v", l)
	}
	if l := newManager(t, t.TempDir()).List(10); len(l) != 0 {
		t.Fatal("history without a file")
	}
}

func TestHistoryKeepsTheLast500(t *testing.T) {
	dir := t.TempDir()
	f, err := os.Create(filepath.Join(dir, "jobs.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 520; i++ {
		_, _ = f.WriteString(`{"id":"` + string(rune('a'+i%26)) + `","title":"t","status":"done"}` + "\n")
	}
	f.Close()
	m := newManager(t, dir)
	if n := len(m.List(1000)); n != 500 {
		t.Fatalf("%d jobs", n)
	}
}
