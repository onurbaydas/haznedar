package engine

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/onurbaydas/haznedar/internal/platform"
)

// Engine applies plans to a host. Only one transaction runs at a time: two flows changing
// smb.conf or the package database at once is exactly the half-done state the engine exists
// to prevent.
type Engine struct {
	Host   *platform.Host
	Ledger *Ledger
	mu     sync.Mutex
	// Root prefixes every path the engine touches; tests point it at a temporary directory.
	Root string
	// Last is the owner Uninstall undoes only after everything else is undone: Haznedar's own
	// installation, so that a change that cannot be undone leaves the program in place to run
	// the uninstall again once it is fixed.
	Last string
	kept []string
}

// TakeKept returns (and forgets) the changes deliberately left in place since the last call,
// with the reason for each: they are reported to the person, never silently dropped.
func (e *Engine) TakeKept() []string {
	k := e.kept
	e.kept = nil
	return k
}

// New returns an engine for host h keeping its ledger in stateDir.
func New(h *platform.Host, stateDir string) (*Engine, error) {
	l, err := OpenLedger(stateDir)
	if err != nil {
		return nil, err
	}
	return &Engine{Host: h, Ledger: l}, nil
}

// Step is one unit of a plan.
type Step struct {
	Title  string                                  `json:"title"`  // plain words for everyone: "Install the Samba file server"
	Detail string                                  `json:"detail"` // what exactly happens, for experts: files, commands
	Do     func(ctx context.Context, tx *Tx) error `json:"-"`
}

// Plan is everything one button press does.
type Plan struct {
	Title string `json:"title"`
	Owner string `json:"owner"` // the object the changes belong to ("share:media")
	Steps []Step `json:"steps"`
}

// EventStatus is the state of a step in a running plan.
type EventStatus string

const (
	StepRunning    EventStatus = "running"
	StepDone       EventStatus = "done"
	StepFailed     EventStatus = "failed"
	StepRolledBack EventStatus = "rolled-back"
	PlanDone       EventStatus = "plan-done"
	PlanFailed     EventStatus = "plan-failed"
)

// Event reports progress to whoever watches (the UI, the CLI).
type Event struct {
	Time    time.Time   `json:"time"`
	Step    int         `json:"step"` // 1-based; 0 for plan-level events
	Total   int         `json:"total"`
	Title   string      `json:"title"`
	Status  EventStatus `json:"status"`
	Message string      `json:"message,omitempty"`
}

// Result is how a plan ended.
type Result struct {
	OK         bool   `json:"ok"`
	FailedStep string `json:"failedStep,omitempty"`
	Error      string `json:"error,omitempty"`
	// RollbackErrors lists changes that could not be undone; they stay in the ledger so a
	// later retry (or uninstall) can still undo them.
	RollbackErrors []string `json:"rollbackErrors,omitempty"`
	Notes          []string `json:"notes,omitempty"`
}

// Apply runs plan p as one transaction. On any error every change made so far is undone in
// reverse order and the result says which step failed and why.
func (e *Engine) Apply(ctx context.Context, p Plan, emit func(Event)) Result {
	if emit == nil {
		emit = func(Event) {}
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	total := len(p.Steps)
	txID, err := e.Ledger.beginTx(p.Title, p.Owner)
	if err != nil {
		return Result{Error: "could not write the ledger: " + err.Error()}
	}
	tx := &Tx{e: e, id: txID, owner: p.Owner, notes: new([]string)}
	for i, s := range p.Steps {
		emit(Event{Time: time.Now(), Step: i + 1, Total: total, Title: s.Title, Status: StepRunning})
		err := ctx.Err()
		if err == nil {
			err = safeDo(ctx, s, tx)
		}
		if err != nil {
			emit(Event{Time: time.Now(), Step: i + 1, Total: total, Title: s.Title, Status: StepFailed, Message: err.Error()})
			// Roll back with a fresh context: a cancelled request must not stop the cleanup.
			rctx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
			rb := e.rollbackLocked(rctx, txID)
			cancel()
			for j := i; j >= 1; j-- {
				emit(Event{Time: time.Now(), Step: j, Total: total, Title: p.Steps[j-1].Title, Status: StepRolledBack})
			}
			msg := "Nothing was changed: every step was undone."
			if len(rb) > 0 {
				msg = "Some changes could not be undone; see the details."
			}
			emit(Event{Time: time.Now(), Total: total, Title: p.Title, Status: PlanFailed, Message: msg})
			return Result{FailedStep: s.Title, Error: err.Error(), RollbackErrors: rb, Notes: *tx.notes}
		}
		emit(Event{Time: time.Now(), Step: i + 1, Total: total, Title: s.Title, Status: StepDone})
	}
	if err := e.Ledger.endTx(txID); err != nil {
		return Result{Error: "the changes were made but the ledger could not be saved: " + err.Error()}
	}
	emit(Event{Time: time.Now(), Total: total, Title: p.Title, Status: PlanDone})
	return Result{OK: true, Notes: *tx.notes}
}

func safeDo(ctx context.Context, s Step, tx *Tx) (err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("internal error in step %q: %v", s.Title, r)
		}
	}()
	if s.Do == nil {
		return nil
	}
	return s.Do(ctx, tx)
}

// rollbackLocked undoes the records of transaction txID, newest first, then removes shared
// resources nobody needs any more. It returns the changes that could not be undone.
func (e *Engine) rollbackLocked(ctx context.Context, txID string) []string {
	recs := e.Ledger.Records(func(r Record) bool { return r.Tx == txID })
	errs := e.undoAll(ctx, recs, true)
	errs = append(errs, e.gcLocked(ctx, true)...)
	_ = e.Ledger.endTx(txID)
	return errs
}

func (e *Engine) undoAll(ctx context.Context, recs []Record, rollback bool) []string {
	var errs []string
	for i := len(recs) - 1; i >= 0; i-- {
		r := recs[i]
		if (r.Keep || r.RollbackOnly) && !rollback {
			continue
		}
		if err := e.undo(ctx, r, rollback); err != nil {
			var kept *KeptError
			if errors.As(err, &kept) {
				_ = e.Ledger.remove(r.ID) // deliberately left in place: not an error
				e.kept = append(e.kept, kept.Reason)
				continue
			}
			errs = append(errs, fmt.Sprintf("%s: %v", r.Title, err))
			continue
		}
		_ = e.Ledger.remove(r.ID)
	}
	return errs
}

// gcLocked undoes shared resources (packages, services, ports, include lines) that no owner
// needs any more.
func (e *Engine) gcLocked(ctx context.Context, rollback bool) []string {
	needed := map[string]bool{}
	for _, r := range e.Ledger.Records(func(r Record) bool { return r.Kind == KindNeed }) {
		needed[r.Key] = true
	}
	dead := map[string]bool{} // owners of shared resources nothing needs any more
	for _, r := range e.Ledger.Records(func(r Record) bool { return r.Kind != KindNeed && r.Key != "" }) {
		if !needed[r.Key] {
			dead[r.Owner] = true
		}
	}
	// A shared resource's own later changes (tx.As("shared:"+key), like the edit of zfs.repo
	// after zfs-release is installed) go with it, newest first, so they are undone before the
	// package that owns the file is removed.
	orphans := e.Ledger.Records(func(r Record) bool {
		if r.Kind == KindNeed {
			return false
		}
		if r.Key != "" {
			return !needed[r.Key]
		}
		return dead[r.Owner]
	})
	return e.undoAll(ctx, orphans, rollback)
}

// Recover rolls back transactions that were interrupted by a crash or power loss. The daemon
// calls it before it serves anything.
func (e *Engine) Recover(ctx context.Context) []string {
	e.mu.Lock()
	defer e.mu.Unlock()
	var errs []string
	for _, t := range e.Ledger.OpenTxs() {
		errs = append(errs, e.rollbackLocked(ctx, t.ID)...)
	}
	return errs
}

// RemoveOwner undoes every change that belongs to owner (a share being deleted, for example)
// as its own transaction. User data records (Keep) are left alone unless purgeData is set;
// even then only records that say how to remove them safely are undone.
func (e *Engine) RemoveOwner(ctx context.Context, owner string) []string {
	e.mu.Lock()
	defer e.mu.Unlock()
	recs := e.Ledger.Records(func(r Record) bool { return r.Owner == owner })
	errs := e.undoAll(ctx, recs, false)
	// Keep records of this owner are forgotten, not undone: the data stays.
	for _, r := range e.Ledger.Records(func(r Record) bool { return r.Owner == owner && r.Keep }) {
		_ = e.Ledger.remove(r.ID)
	}
	return append(errs, e.gcLocked(ctx, false)...)
}

// Uninstall undoes every change Haznedar ever made, newest first, except user data.
func (e *Engine) Uninstall(ctx context.Context) []string {
	e.mu.Lock()
	defer e.mu.Unlock()
	var errs []string
	for _, t := range e.Ledger.OpenTxs() {
		errs = append(errs, e.rollbackLocked(ctx, t.ID)...)
	}
	for _, last := range []bool{false, true} {
		if len(errs) > 0 {
			break // a change could not be undone: the program stays, to try again
		}
		recs := e.Ledger.Records(func(r Record) bool {
			return (r.Kind == KindNeed || r.Key == "") && (e.Last != "" && r.Owner == e.Last) == last
		})
		errs = append(errs, e.undoAll(ctx, recs, false)...)
		errs = append(errs, e.gcLocked(ctx, false)...)
	}
	if len(errs) == 0 {
		// What is left holds user data (pools, datasets, keys): it stays on the system and
		// Haznedar stops tracking it.
		for _, r := range e.Ledger.Records(func(r Record) bool { return r.Keep }) {
			_ = e.Ledger.remove(r.ID)
		}
	}
	return errs
}

// KeptError says a change was deliberately not undone (another package now depends on a
// package Haznedar installed, the admin edited a file Haznedar wrote …).
type KeptError struct{ Reason string }

func (k *KeptError) Error() string { return k.Reason }

func decode[T any](r Record) (T, error) {
	var v T
	err := json.Unmarshal(r.Data, &v)
	return v, err
}

func encode(v any) json.RawMessage {
	b, _ := json.Marshal(v)
	return b
}

// Describe lists the steps of a plan without running it (the expert "what will happen" view).
func Describe(p Plan) []map[string]string {
	out := make([]map[string]string, 0, len(p.Steps))
	for _, s := range p.Steps {
		out = append(out, map[string]string{"title": s.Title, "detail": strings.TrimSpace(s.Detail)})
	}
	return out
}

// RemoveOwner undoes the records of another owner from inside this transaction (deleting a
// share undoes the share's own changes as one step of the deletion plan). Undone records are
// gone: put such steps last in a plan, after everything that can fail.
func (t *Tx) RemoveOwner(ctx context.Context, owner string) error {
	e := t.e
	recs := e.Ledger.Records(func(r Record) bool { return r.Owner == owner })
	errs := e.undoAll(ctx, recs, false)
	for _, r := range e.Ledger.Records(func(r Record) bool { return r.Owner == owner && r.Keep }) {
		_ = e.Ledger.remove(r.ID)
	}
	errs = append(errs, e.gcLocked(ctx, false)...)
	if len(errs) > 0 {
		return errors.New(strings.Join(errs, "; "))
	}
	return nil
}

// ForgetOwner drops another owner's records without undoing them (a share deleted while its
// folder and files are kept). Shared resources it needed are released.
func (t *Tx) ForgetOwner(ctx context.Context, owner string) error {
	for _, r := range t.e.Ledger.Records(func(r Record) bool { return r.Owner == owner }) {
		if err := t.e.Ledger.remove(r.ID); err != nil {
			return err
		}
	}
	if errs := t.e.gcLocked(ctx, false); len(errs) > 0 {
		return errors.New(strings.Join(errs, "; "))
	}
	return nil
}

// UndoFile undoes this owner's record of a file it wrote, as if it had never been written
// (the copy of the program install.sh put in /usr/local/bin, once a package provides it).
// Like RemoveOwner, put such a step last in a plan: an undone record is gone.
func (t *Tx) UndoFile(ctx context.Context, path string) error {
	recs := t.e.Ledger.Records(func(r Record) bool {
		if r.Owner != t.owner || r.Kind != KindFile {
			return false
		}
		d, err := decode[fileData](r)
		return err == nil && d.Path == path
	})
	if errs := t.e.undoAll(ctx, recs, false); len(errs) > 0 {
		return errors.New(strings.Join(errs, "; "))
	}
	return nil
}
