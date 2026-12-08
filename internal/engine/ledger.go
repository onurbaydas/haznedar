// Package engine applies changes to the host as transactions that either finish completely or
// leave no trace.
//
// Every change Haznedar makes outside its own state directory (a file it writes, a line it adds
// to someone else's file, a package, a service it enables, a firewall port, a user) is first
// written down as a Record in the ledger, then made. A record knows how to undo itself. This
// gives three guarantees with one mechanism:
//
//   - A transaction that fails undoes its own records in reverse order, so nothing is left
//     half done (a crash in the middle is rolled back the next time the daemon starts).
//   - Deleting a share, a schedule or any other object undoes the records it owns, and only
//     those; packages, services and firewall ports shared by several objects are reference
//     counted and go away with the last one that needs them.
//   - Uninstalling Haznedar undoes every record, newest first, which returns the system to the
//     state it was in before. Records that hold user data (pools, file systems, volumes, the
//     files in shares) are marked Keep and are never undone by an uninstall.
package engine

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"sync"
	"time"

	"github.com/onurbaydas/haznedar/internal/atomicfile"
)

// Kind names what a record changed; each kind has an undo handler (undo.go).
type Kind string

const (
	KindFile    Kind = "file"    // a whole file Haznedar wrote (previous content kept in backups/)
	KindLine    Kind = "line"    // one line Haznedar added to a file it does not own
	KindDir     Kind = "dir"     // a directory Haznedar created (removed only if empty)
	KindPkg     Kind = "pkg"     // distribution packages Haznedar installed, dependencies included
	KindService Kind = "service" // a service Haznedar enabled or started (previous state kept)
	KindPort    Kind = "port"    // a firewall port Haznedar opened
	KindExec    Kind = "exec"    // a command with an exact inverse command
	KindBool    Kind = "bool"    // an SELinux boolean switched persistently (sebool.go)
	KindNeed    Kind = "need"    // "owner needs shared resource X": the reference behind shared records
)

// Record is one change made to the host.
type Record struct {
	ID    string          `json:"id"`
	Tx    string          `json:"tx"`
	Kind  Kind            `json:"kind"`
	Owner string          `json:"owner"`         // "share:media", "core", or "shared:<key>"
	Key   string          `json:"key,omitempty"` // shared resource key ("pkg:samba", "port:445/tcp")
	Title string          `json:"title"`         // human description for the expert view
	Time  time.Time       `json:"time"`
	Data  json.RawMessage `json:"data,omitempty"`
	// Pending is set while the change is being made: undo must cope with a change that may
	// only partly have happened.
	Pending bool `json:"pending,omitempty"`
	// Keep marks user data. Uninstall never undoes it; only the rollback of the transaction
	// that created it (before anything was stored there) does.
	Keep bool `json:"keep,omitempty"`
	// RollbackOnly records are undone only if their own transaction fails, and dropped when
	// it commits (a snapshot of tool state that only the latest change may restore).
	RollbackOnly bool `json:"rollbackOnly,omitempty"`
}

// TxInfo is a transaction's entry in the ledger.
type TxInfo struct {
	ID    string    `json:"id"`
	Title string    `json:"title"`
	Owner string    `json:"owner"`
	Start time.Time `json:"start"`
	Open  bool      `json:"open"` // still running, or interrupted by a crash
}

type ledgerFile struct {
	Version int      `json:"version"`
	Seq     uint64   `json:"seq"`
	Records []Record `json:"records"`
	Txs     []TxInfo `json:"txs"`
}

// Ledger is the persistent list of records. All methods are safe for concurrent use; every
// change is written to disk (atomically) before the method returns.
type Ledger struct {
	mu   sync.Mutex
	path string
	dir  string
	f    ledgerFile
}

// OpenLedger loads (or creates) the ledger in dir.
func OpenLedger(dir string) (*Ledger, error) {
	if err := os.MkdirAll(filepath.Join(dir, "backups"), 0o700); err != nil {
		return nil, err
	}
	l := &Ledger{path: filepath.Join(dir, "ledger.json"), dir: dir, f: ledgerFile{Version: 1}}
	b, err := os.ReadFile(l.path)
	if errors.Is(err, os.ErrNotExist) {
		return l, l.saveLocked()
	}
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(b, &l.f); err != nil {
		// Never silently start over: the ledger is what makes uninstall exact.
		return nil, fmt.Errorf("the ledger %s is damaged (%v); it was not changed. Restore it from %s.bak or repair it by hand", l.path, err, l.path)
	}
	return l, nil
}

// BackupDir is where previous contents of overwritten files are kept.
func (l *Ledger) BackupDir() string { return filepath.Join(l.dir, "backups") }

func (l *Ledger) saveLocked() error {
	b, err := json.MarshalIndent(&l.f, "", " ")
	if err != nil {
		return err
	}
	// Keep the previous good version next to it: a second line of defence for uninstall.
	if old, err := os.ReadFile(l.path); err == nil && json.Valid(old) {
		_ = atomicfile.Write(l.path+".bak", old, 0o600)
	}
	return atomicfile.Write(l.path, b, 0o600)
}

func (l *Ledger) nextID(prefix string) string {
	l.f.Seq++
	return fmt.Sprintf("%s%06d", prefix, l.f.Seq)
}

func (l *Ledger) beginTx(title, owner string) (string, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	id := l.nextID("tx")
	l.f.Txs = append(l.f.Txs, TxInfo{ID: id, Title: title, Owner: owner, Start: time.Now().UTC(), Open: true})
	return id, l.saveLocked()
}

func (l *Ledger) endTx(id string) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	recs := l.f.Records[:0]
	for _, r := range l.f.Records {
		if !(r.Tx == id && r.RollbackOnly) {
			recs = append(recs, r)
		}
	}
	l.f.Records = recs
	for i := range l.f.Txs {
		if l.f.Txs[i].ID == id {
			l.f.Txs[i].Open = false
		}
	}
	// Committed transactions with no records left are history noise: drop them.
	keep := l.f.Txs[:0]
	used := map[string]bool{}
	for _, r := range l.f.Records {
		used[r.Tx] = true
	}
	for _, t := range l.f.Txs {
		if t.Open || used[t.ID] {
			keep = append(keep, t)
		}
	}
	l.f.Txs = keep
	return l.saveLocked()
}

func (l *Ledger) add(r Record) (Record, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	r.ID = l.nextID("r")
	r.Time = time.Now().UTC()
	l.f.Records = append(l.f.Records, r)
	return r, l.saveLocked()
}

func (l *Ledger) update(r Record) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	for i := range l.f.Records {
		if l.f.Records[i].ID == r.ID {
			l.f.Records[i] = r
			return l.saveLocked()
		}
	}
	return fmt.Errorf("ledger: no record %s", r.ID)
}

func (l *Ledger) remove(id string) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	for i := range l.f.Records {
		if l.f.Records[i].ID == id {
			l.f.Records = append(l.f.Records[:i], l.f.Records[i+1:]...)
			return l.saveLocked()
		}
	}
	return nil
}

// Records returns a copy of the records matching keep (all when keep is nil), oldest first.
func (l *Ledger) Records(keep func(Record) bool) []Record {
	l.mu.Lock()
	defer l.mu.Unlock()
	var out []Record
	for _, r := range l.f.Records {
		if keep == nil || keep(r) {
			out = append(out, r)
		}
	}
	return out
}

// OpenTxs lists transactions that never finished (the daemon crashed or lost power).
func (l *Ledger) OpenTxs() []TxInfo {
	l.mu.Lock()
	defer l.mu.Unlock()
	var out []TxInfo
	for _, t := range l.f.Txs {
		if t.Open {
			out = append(out, t)
		}
	}
	return out
}

// sharedRecord finds the record that holds shared resource key.
func (l *Ledger) sharedRecord(key string) (Record, bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	for _, r := range l.f.Records {
		if r.Kind != KindNeed && r.Key == key {
			return r, true
		}
	}
	return Record{}, false
}

// needs counts the owners that still need shared resource key.
func (l *Ledger) needs(key string) int {
	l.mu.Lock()
	defer l.mu.Unlock()
	n := 0
	for _, r := range l.f.Records {
		if r.Kind == KindNeed && r.Key == key {
			n++
		}
	}
	return n
}

// Owners lists every owner with records, sorted.
func (l *Ledger) Owners() []string {
	set := map[string]bool{}
	for _, r := range l.Records(nil) {
		set[r.Owner] = true
	}
	var out []string
	for o := range set {
		out = append(out, o)
	}
	sort.Strings(out)
	return out
}
