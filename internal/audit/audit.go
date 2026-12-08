// Package audit records who did what through Haznedar: sign-ins (refused ones too) and every
// request that changes something. The log is JSON lines in the state directory, kept to about
// 8 MiB (the current file and one older one), and can be exported as CSV.
package audit

import (
	"bufio"
	"encoding/csv"
	"encoding/json"
	"io"
	"os"
	"strconv"
	"sync"
	"time"
)

// Entry is one recorded action.
type Entry struct {
	Time   time.Time `json:"time"`
	User   string    `json:"user"`
	From   string    `json:"from,omitempty"`
	Action string    `json:"action"` // "sign-in", "sign-in refused", or "METHOD /path"
	Status int       `json:"status,omitempty"`
	Detail string    `json:"detail,omitempty"`
}

// Log is an append-only audit log.
type Log struct {
	mu   sync.Mutex
	path string
	max  int64
}

// New returns the log kept in path.
func New(path string) *Log { return &Log{path: path, max: 4 << 20} }

// Add records e. Failing to record never stops the action; it is reported to the caller.
func (l *Log) Add(e Entry) error {
	if e.Time.IsZero() {
		e.Time = time.Now().UTC()
	}
	b, err := json.Marshal(e)
	if err != nil {
		return err
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if st, err := os.Stat(l.path); err == nil && st.Size() > l.max {
		_ = os.Rename(l.path, l.path+".1")
	}
	f, err := os.OpenFile(l.path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	defer f.Close()
	_, err = f.Write(append(b, '\n'))
	return err
}

// Entries returns everything recorded, oldest first.
func (l *Log) Entries() []Entry {
	l.mu.Lock()
	defer l.mu.Unlock()
	var out []Entry
	for _, p := range []string{l.path + ".1", l.path} {
		f, err := os.Open(p)
		if err != nil {
			continue
		}
		sc := bufio.NewScanner(f)
		sc.Buffer(make([]byte, 64<<10), 1<<20)
		for sc.Scan() {
			var e Entry
			if json.Unmarshal(sc.Bytes(), &e) == nil {
				out = append(out, e)
			}
		}
		f.Close()
	}
	return out
}

// CSV writes entries as CSV with a header row.
func CSV(w io.Writer, entries []Entry) error {
	c := csv.NewWriter(w)
	_ = c.Write([]string{"time", "user", "from", "action", "status", "detail"})
	for _, e := range entries {
		st := ""
		if e.Status != 0 {
			st = strconv.Itoa(e.Status)
		}
		if err := c.Write([]string{e.Time.Format(time.RFC3339), e.User, e.From, e.Action, st, e.Detail}); err != nil {
			return err
		}
	}
	c.Flush()
	return c.Error()
}
