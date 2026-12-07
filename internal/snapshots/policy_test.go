package snapshots

import (
	"strings"
	"testing"
	"time"
)

func TestNames(t *testing.T) {
	at := time.Date(2026, 12, 7, 14, 5, 9, 0, time.FixedZone("TRT", 3*3600))
	n := NameAt(at)
	if n != "hz-2026-12-07_11.05.09" {
		t.Fatalf("name %s (must be UTC, shadow_copy2 format)", n)
	}
	back, ok := TimeOf(n)
	if !ok || !back.Equal(at) {
		t.Fatalf("parse %v %v", back, ok)
	}
	if _, ok := TimeOf("autosnap_2026"); ok {
		t.Fatal("foreign name parsed")
	}
	for _, bad := range []string{"", "a/b", "x@y", "-rf", "..", "a b"} {
		if ValidName(bad) == nil {
			t.Errorf("%q accepted", bad)
		}
	}
}

func TestDue(t *testing.T) {
	now := time.Date(2026, 12, 7, 12, 0, 0, 0, time.UTC)
	p := Policy{Share: "a", Keep: map[string]int{"hourly": 3, "daily": 2}}
	if d := Due(p, nil, now); len(d) != 2 {
		t.Fatalf("nothing taken yet: %v", d)
	}
	metas := []Meta{{Share: "a", Name: "x", Time: now.Add(-59*time.Minute - 30*time.Second), Schedules: []string{"hourly", "daily"}}}
	if d := Due(p, metas, now); len(d) != 1 || d[0] != "hourly" {
		t.Fatalf("hourly due within the minute of slack: %v", d)
	}
	metas[0].Time = now.Add(-30 * time.Minute)
	if d := Due(p, metas, now); len(d) != 0 {
		t.Fatalf("nothing due: %v", d)
	}
	other := []Meta{{Share: "b", Time: now, Schedules: []string{"hourly"}}}
	if d := Due(p, other, now); len(d) != 2 {
		t.Fatalf("another share's snapshot counted: %v", d)
	}
}

func TestPrune(t *testing.T) {
	base := time.Date(2026, 12, 7, 0, 0, 0, 0, time.UTC)
	var metas []Meta
	for i := 0; i < 5; i++ {
		s := []string{"hourly"}
		if i == 0 {
			s = append(s, "daily")
		}
		metas = append(metas, Meta{Share: "a", Name: NameAt(base.Add(time.Duration(i) * time.Hour)), Time: base.Add(time.Duration(i) * time.Hour), Schedules: s})
	}
	metas = append(metas, Meta{Share: "a", Name: "manual", Time: base.Add(-time.Hour), Manual: true},
		Meta{Share: "b", Name: "other", Time: base.Add(-time.Hour), Schedules: []string{"hourly"}})
	keep, remove := Prune(Policy{Share: "a", Keep: map[string]int{"hourly": 2, "daily": 1}}, metas)
	// hours 4 and 3 stay (hourly), hour 0 stays (daily), hours 1 and 2 go; manual and share b stay.
	if len(remove) != 2 || remove[0].Time.Hour() != 2 || remove[1].Time.Hour() != 1 {
		t.Fatalf("remove %+v", remove)
	}
	if len(keep) != 5 {
		t.Fatalf("keep %d", len(keep))
	}
	for _, m := range keep {
		if m.Time.Hour() == 0 && m.Share == "a" && !m.Manual && (len(m.Schedules) != 1 || m.Schedules[0] != "daily") {
			t.Fatalf("hour 0 keeps only daily: %v", m.Schedules)
		}
	}
	// A schedule that is off releases nothing.
	_, remove = Prune(Policy{Share: "a", Keep: map[string]int{}}, metas)
	if len(remove) != 0 {
		t.Fatalf("off schedule deleted %d", len(remove))
	}
}

func TestRestoreArgs(t *testing.T) {
	got := RestoreArgs(Target{Path: "/srv/haznedar/data/docs/", Subvolume: true}, "/srv/haznedar/data/docs/.snapshots/hz-x")
	want := "rsync -aHAX --checksum --delete --exclude=/.snapshots/ --exclude=/.zfs/ /srv/haznedar/data/docs/.snapshots/hz-x/ /srv/haznedar/data/docs/"
	if s := strings.Join(got, " "); s != want {
		t.Fatalf("got %s", s)
	}
}
