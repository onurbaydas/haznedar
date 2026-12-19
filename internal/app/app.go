// Package app is Haznedar's service layer: every action the web UI, the API and the CLI offer
// is a method here, so all three behave the same and are checked the same way.
package app

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"sync"

	"github.com/onurbaydas/haznedar/internal/engine"
	"github.com/onurbaydas/haznedar/internal/jobs"
	"github.com/onurbaydas/haznedar/internal/platform"
	"github.com/onurbaydas/haznedar/internal/store"
	"github.com/onurbaydas/haznedar/internal/sysrun"
)

// Version is set at build time (-ldflags "-X …/app.Version=1.0.0").
var Version = "dev"

// App holds the running system.
type App struct {
	Host     *platform.Host
	Engine   *engine.Engine
	Store    *store.Store
	Jobs     *jobs.Manager
	StateDir string
	Log      *slog.Logger

	mu     sync.Mutex
	cmdLog []string // the last commands run, for the expert view
}

// Open detects the host, opens the state directory and rolls back any transaction a crash
// interrupted.
func Open(ctx context.Context, stateDir string, log *slog.Logger) (*App, error) {
	if err := os.MkdirAll(stateDir, 0o700); err != nil {
		return nil, err
	}
	a := &App{StateDir: stateDir, Log: log}
	runner := &sysrun.Host{Log: a.logCmd}
	a.Host = platform.Detect(ctx, runner)
	eng, err := engine.New(a.Host, filepath.Join(stateDir, "engine"))
	if err != nil {
		return nil, err
	}
	eng.Last = CoreOwner
	a.Engine = eng
	if errs := eng.Recover(ctx); len(errs) > 0 {
		log.Warn("some changes of an interrupted transaction could not be undone", "errors", errs)
	}
	st, err := store.Open(stateDir)
	if err != nil {
		return nil, err
	}
	a.Store = st
	a.Jobs = jobs.New(eng, stateDir)
	return a, nil
}

func (a *App) logCmd(line string) {
	a.mu.Lock()
	a.cmdLog = append(a.cmdLog, line)
	if len(a.cmdLog) > 300 {
		a.cmdLog = a.cmdLog[len(a.cmdLog)-300:]
	}
	a.mu.Unlock()
	if a.Log != nil {
		a.Log.Debug("run", "cmd", line)
	}
}

// Commands returns the most recent host commands, newest last.
func (a *App) Commands() []string {
	a.mu.Lock()
	defer a.mu.Unlock()
	return append([]string(nil), a.cmdLog...)
}

// UserError is a request problem the person can fix (shown as is, HTTP 400/409).
type UserError struct{ Msg string }

func (e *UserError) Error() string { return e.Msg }

func userErr(format string, a ...any) error { return &UserError{Msg: fmt.Sprintf(format, a...)} }
