// Package monitor watches pools and disks, keeps the list of open problems, and decides when
// people are told about them. It holds no host state: what it knows is rebuilt from the live
// system every few minutes, and only the alert history is kept.
package monitor

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/onurbaydas/haznedar/internal/storage"
)

// Severities.
const (
	Warning  = "warning"  // needs attention soon: a pool filling up, a wearing disk
	Critical = "critical" // data is at risk now: a degraded pool, a failing disk
)

// Issue is one problem, identified so that the same problem seen again is the same issue.
type Issue struct {
	ID       string `json:"id"`       // pool:tank:health, disk:WD-123:smart, pool:tank:full …
	Severity string `json:"severity"` // warning, critical
	Subject  string `json:"subject"`  // what it is about: "pool tank", "disk sdb (WDC …)"
	Text     string `json:"text"`     // a sentence a person can act on
}

// FullWarn and FullCritical are the used-space thresholds (percent) for pool alerts.
const (
	FullWarn     = 85
	FullCritical = 95
)

// PoolIssues lists the problems of one pool.
func PoolIssues(p storage.PoolStatus) []Issue {
	var out []Issue
	subj := "pool " + p.Name
	switch p.Health {
	case "online", "rebuilding", "locked":
		// rebuilding is reported as activity, locked is a person's choice (an encrypted pool
		// waiting for its passphrase).
	case "degraded":
		out = append(out, Issue{ID: "pool:" + p.Name + ":health", Severity: Critical, Subject: subj,
			Text: "The pool is degraded: it works, but one more failure can lose data. " + strings.Join(p.Problems, "; ")})
	default:
		out = append(out, Issue{ID: "pool:" + p.Name + ":health", Severity: Critical, Subject: subj,
			Text: fmt.Sprintf("The pool is %s. %s", p.Health, strings.Join(p.Problems, "; "))})
	}
	if p.Health == "online" || p.Health == "rebuilding" {
		// Problems of a working pool (data errors, error counters, a failed check).
		var errs []string
		for _, pr := range p.Problems {
			if !strings.Contains(pr, "full") {
				errs = append(errs, pr)
			}
		}
		if len(errs) > 0 {
			out = append(out, Issue{ID: "pool:" + p.Name + ":errors", Severity: Warning, Subject: subj,
				Text: "The pool reports errors: " + strings.Join(errs, "; ")})
		}
	}
	if p.Size > 0 {
		pct := int(p.Used * 100 / p.Size)
		switch {
		case pct >= FullCritical:
			out = append(out, Issue{ID: "pool:" + p.Name + ":full", Severity: Critical, Subject: subj,
				Text: fmt.Sprintf("The pool is %d%% full. Free space or add disks: writes fail when it is full, and copy-on-write file systems slow down well before that.", pct)})
		case pct >= FullWarn:
			out = append(out, Issue{ID: "pool:" + p.Name + ":full", Severity: Warning, Subject: subj,
				Text: fmt.Sprintf("The pool is %d%% full.", pct)})
		}
	}
	return out
}

// DiskID is a disk's identity for alerts: its serial when it has one (device names change).
func DiskID(name, serial string) string {
	if serial != "" {
		return serial
	}
	return name
}

// DiskIssues lists the problems SMART reports for one disk.
func DiskIssues(name, model, serial string, h storage.Health) []Issue {
	subj := "disk " + name
	if model != "" {
		subj += " (" + model + ")"
	}
	id := "disk:" + DiskID(name, serial) + ":smart"
	switch h.Status {
	case "failing":
		return []Issue{{ID: id, Severity: Critical, Subject: subj, Text: strings.Join(h.Problems, "; ")}}
	case "warning":
		return []Issue{{ID: id, Severity: Warning, Subject: subj, Text: strings.Join(h.Problems, "; ")}}
	}
	return nil
}

// Open is an issue that is still there.
type Open struct {
	Issue
	Since    time.Time `json:"since"`
	Notified time.Time `json:"notified,omitempty"` // last time people were told
}

// Event is one entry of the alert history.
type Event struct {
	Time  time.Time `json:"time"`
	Kind  string    `json:"kind"` // opened, resolved, changed
	Issue Issue     `json:"issue"`
}

// Changes is what a new look at the system found compared to the last one.
type Changes struct {
	Opened   []Issue // new problems
	Changed  []Issue // the same problem, now worse (warning → critical)
	Resolved []Issue // gone
}

// Empty says nothing changed.
func (c Changes) Empty() bool { return len(c.Opened)+len(c.Changed)+len(c.Resolved) == 0 }

// Track compares the issues found now with the open ones. keep says which open issues could not
// be checked this time (a disk asleep, SMART unreadable): they stay open as they were, so a
// sleeping disk neither raises nor clears an alert.
func Track(open map[string]Open, now []Issue, keep func(id string) bool, t time.Time) (map[string]Open, Changes) {
	next := map[string]Open{}
	var ch Changes
	seen := map[string]bool{}
	for _, is := range now {
		seen[is.ID] = true
		if o, ok := open[is.ID]; ok {
			if o.Severity == Warning && is.Severity == Critical {
				ch.Changed = append(ch.Changed, is)
				o.Notified = time.Time{}
			}
			o.Issue = is
			next[is.ID] = o
			continue
		}
		next[is.ID] = Open{Issue: is, Since: t}
		ch.Opened = append(ch.Opened, is)
	}
	for id, o := range open {
		if seen[id] {
			continue
		}
		if keep != nil && keep(id) {
			next[id] = o
			continue
		}
		ch.Resolved = append(ch.Resolved, o.Issue)
	}
	sortIssues(ch.Opened)
	sortIssues(ch.Changed)
	sortIssues(ch.Resolved)
	return next, ch
}

// Reminders are open critical issues last notified more than every ago (0: never remind).
func Reminders(open map[string]Open, every time.Duration, t time.Time) []Issue {
	if every <= 0 {
		return nil
	}
	var out []Issue
	for _, o := range open {
		if o.Severity == Critical && !o.Notified.IsZero() && t.Sub(o.Notified) >= every {
			out = append(out, o.Issue)
		}
	}
	sortIssues(out)
	return out
}

// Sorted returns the open issues, critical first.
func Sorted(open map[string]Open) []Open {
	out := make([]Open, 0, len(open))
	for _, o := range open {
		out = append(out, o)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Severity != out[j].Severity {
			return out[i].Severity == Critical
		}
		return out[i].ID < out[j].ID
	})
	return out
}

func sortIssues(s []Issue) { sort.Slice(s, func(i, j int) bool { return s[i].ID < s[j].ID }) }
