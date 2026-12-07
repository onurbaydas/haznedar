package snapshots

import (
	"fmt"
	"sort"
	"time"
)

// Schedules and how often each one takes a snapshot.
var Periods = map[string]time.Duration{
	"hourly":  time.Hour,
	"daily":   24 * time.Hour,
	"weekly":  7 * 24 * time.Hour,
	"monthly": 30 * 24 * time.Hour,
}

// ScheduleOrder is the order schedules are shown in.
var ScheduleOrder = []string{"hourly", "daily", "weekly", "monthly"}

// Policy is a share's automatic snapshot schedule: how many snapshots of each schedule to keep
// (0 or missing: that schedule is off).
type Policy struct {
	Share string         `json:"share"`
	Keep  map[string]int `json:"keep"`
}

func (p Policy) Key() string { return p.Share }

// Recommended is what most people want: a day of hourly snapshots, two weeks of daily ones,
// two months of weekly and a year of monthly ones.
func Recommended(share string) Policy {
	return Policy{Share: share, Keep: map[string]int{"hourly": 24, "daily": 14, "weekly": 8, "monthly": 12}}
}

// Validate checks schedule names and counts.
func (p Policy) Validate() error {
	for s, n := range p.Keep {
		if _, ok := Periods[s]; !ok {
			return fmt.Errorf("unknown schedule %q (hourly, daily, weekly, monthly)", s)
		}
		if n < 0 || n > 1000 {
			return fmt.Errorf("keep between 0 and 1000 %s snapshots", s)
		}
	}
	return nil
}

// Meta is what Haznedar remembers about a snapshot it took: for which schedules (a snapshot
// can serve several), or that a person took it (never deleted automatically).
type Meta struct {
	Share     string    `json:"share"`
	Name      string    `json:"name"`
	Time      time.Time `json:"time"`
	Schedules []string  `json:"schedules,omitempty"`
	Manual    bool      `json:"manual,omitempty"`
	Note      string    `json:"note,omitempty"`
}

func (m Meta) Key() string { return m.Share + "@" + m.Name }

// Due returns the schedules of p that need a snapshot at now, given the snapshots taken for
// them. A schedule is due when its newest snapshot is at least one period old (a minute of
// slack, so an hourly snapshot taken at 10:00:30 does not wait until 11:01).
func Due(p Policy, metas []Meta, now time.Time) []string {
	var due []string
	for _, s := range ScheduleOrder {
		if p.Keep[s] <= 0 {
			continue
		}
		var last time.Time
		for _, m := range metas {
			if m.Share == p.Share && contains(m.Schedules, s) && m.Time.After(last) {
				last = m.Time
			}
		}
		if last.IsZero() || now.Sub(last) >= Periods[s]-time.Minute {
			due = append(due, s)
		}
	}
	return due
}

// Prune applies the keep counts: each schedule keeps its newest Keep snapshots and lets go of
// older ones. It returns the updated metadata and the snapshots no schedule needs any more
// (and that no person took), which are to be deleted. Schedules that are off release nothing:
// turning a schedule off does not delete its history.
func Prune(p Policy, metas []Meta) (keep []Meta, remove []Meta) {
	var mine []Meta
	for _, m := range metas {
		if m.Share == p.Share {
			m.Schedules = append([]string(nil), m.Schedules...)
			mine = append(mine, m)
		} else {
			keep = append(keep, m)
		}
	}
	sort.Slice(mine, func(i, j int) bool { return mine[i].Time.After(mine[j].Time) })
	for _, s := range ScheduleOrder {
		n := p.Keep[s]
		if n <= 0 {
			continue
		}
		seen := 0
		for i := range mine {
			if !contains(mine[i].Schedules, s) {
				continue
			}
			seen++
			if seen > n {
				mine[i].Schedules = without(mine[i].Schedules, s)
			}
		}
	}
	for _, m := range mine {
		if len(m.Schedules) == 0 && !m.Manual {
			remove = append(remove, m)
		} else {
			keep = append(keep, m)
		}
	}
	return keep, remove
}

func contains(l []string, s string) bool {
	for _, x := range l {
		if x == s {
			return true
		}
	}
	return false
}

func without(l []string, s string) []string {
	var out []string
	for _, x := range l {
		if x != s {
			out = append(out, x)
		}
	}
	return out
}
