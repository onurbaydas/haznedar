package protect

import (
	"strings"
	"testing"
	"time"

	"github.com/onurbaydas/haznedar/internal/snapshots"
)

func TestScheduleDue(t *testing.T) {
	loc := time.UTC
	at := func(d, h, m int) time.Time { return time.Date(2026, 12, d, h, m, 0, 0, loc) }
	daily := Schedule{Every: "daily", Hour: 2, Minute: 30}
	if !daily.Due(at(8, 2, 31), at(7, 2, 30)) {
		t.Error("daily slot missed")
	}
	if daily.Due(at(8, 2, 31), at(8, 2, 30)) {
		t.Error("daily ran twice")
	}
	if daily.Due(at(8, 2, 29), at(7, 2, 30)) {
		t.Error("daily early")
	}
	if daily.Due(at(8, 15, 0), at(7, 2, 30)) {
		t.Error("a slot missed by more than 12 hours runs late")
	}
	hourly := Schedule{Every: "hourly", Minute: 15}
	if !hourly.Due(at(8, 10, 16), at(8, 9, 15)) || hourly.Due(at(8, 10, 10), at(8, 9, 15)) {
		t.Error("hourly")
	}
	weekly := Schedule{Every: "weekly", Weekday: 0, Hour: 3} // 2026-12-06 is a Sunday
	if !weekly.Due(at(6, 3, 1), at(1, 0, 0)) || weekly.Due(at(7, 3, 1), at(6, 3, 0)) {
		t.Error("weekly")
	}
	if (Schedule{Every: "manual"}).Due(at(8, 0, 0), time.Time{}) {
		t.Error("manual ran")
	}
}

func TestValidate(t *testing.T) {
	ok := []Task{
		{ID: "replicate-ab12", Name: "to nas2", Kind: KindReplicate, Schedule: Schedule{Every: "daily"}, Replicate: &Replicate{Remote: Remote{Host: "nas2.lan", User: "root"}, Target: "backup/media"}},
		{ID: "backup-1", Name: "usb", Kind: KindBackup, Schedule: Schedule{Every: "manual"}, Backup: &Backup{Repository: "/srv/haznedar/usb/restic"}},
		{ID: "sync-1", Name: "b2", Kind: KindSync, Schedule: Schedule{Every: "hourly"}, Sync: &Sync{Remote: "b2", Path: "bucket/x", Direction: "push", Mode: "copy"}},
		{ID: "replicate-btrfs", Name: "btrfs", Kind: KindReplicate, Schedule: Schedule{Every: "daily"}, Replicate: &Replicate{Target: "/srv/haznedar/data/copy-docs"}},
	}
	for _, x := range ok {
		if err := x.Validate(); err != nil {
			t.Errorf("%s: %v", x.ID, err)
		}
	}
	if ok[0].Replicate.KeepRemote != 30 || ok[1].Backup.Keep.Daily != 7 {
		t.Error("defaults not filled")
	}
	bad := []Task{
		{ID: "x", Name: "n", Kind: KindReplicate, Schedule: Schedule{Every: "daily"}, Replicate: &Replicate{Remote: Remote{Host: "-oProxyCommand=x"}, Target: "a/b"}},
		{ID: "x", Name: "n", Kind: KindReplicate, Schedule: Schedule{Every: "daily"}, Replicate: &Replicate{Target: "a/b@snap"}},
		{ID: "x", Name: "n", Kind: KindReplicate, Schedule: Schedule{Every: "daily"}, Replicate: &Replicate{Target: "/srv/../etc"}},
		{ID: "x", Name: "n", Kind: KindReplicate, Schedule: Schedule{Every: "daily"}, Replicate: &Replicate{Target: "-x"}},
		{ID: "x", Name: "n", Kind: KindBackup, Schedule: Schedule{Every: "daily"}, Backup: &Backup{Repository: "-x"}},
		{ID: "x", Name: "n", Kind: KindBackup, Schedule: Schedule{Every: "daily"}, Backup: &Backup{Repository: "/r", Env: map[string]string{"bad name": "1"}}},
		{ID: "x", Name: "n", Kind: KindSync, Schedule: Schedule{Every: "daily"}, Sync: &Sync{Remote: "b2", Path: "../x", Direction: "push", Mode: "copy"}},
		{ID: "x", Name: "n", Kind: KindSync, Schedule: Schedule{Every: "yearly"}, Sync: &Sync{Remote: "b2", Direction: "push", Mode: "copy"}},
		{ID: "X Y", Name: "n", Kind: KindSync, Schedule: Schedule{Every: "daily"}, Sync: &Sync{Remote: "b2", Direction: "push", Mode: "copy"}},
	}
	for i, x := range bad {
		if err := x.Validate(); err == nil {
			t.Errorf("bad task %d accepted", i)
		}
	}
}

func TestQuoteAndCommand(t *testing.T) {
	if Quote("backup/media") != "backup/media" || Quote("a b") != "'a b'" || Quote("it's") != `'it'"'"'s'` || Quote("") != "''" {
		t.Error("quote")
	}
	s := SSH{Dir: "/x"}
	c := s.Command(Remote{Host: "nas2", Port: 2222}, "zfs", "receive", "-u", "pool/a b")
	j := strings.Join(c, " ")
	if !strings.HasPrefix(j, "ssh -i /x/id_ed25519") || !strings.Contains(j, "-p 2222") || !strings.HasSuffix(j, "root@nas2 -- zfs receive -u 'pool/a b'") {
		t.Error(j)
	}
	if l := s.Command(Remote{}, "zfs", "list"); len(l) != 2 {
		t.Error("local command wrapped")
	}
}

func TestPruneAndCommon(t *testing.T) {
	n := func(d int) string { return snapshots.NameAt(time.Date(2026, 12, d, 0, 0, 0, 0, time.UTC)) }
	order := []string{n(1), "manual", n(2), n(3), n(4)}
	got := pruneList(order, 2, n(4))
	if len(got) != 2 || got[0] != n(1) || got[1] != n(2) {
		t.Errorf("%v", got)
	}
	local := []snapshots.Snapshot{{Name: n(5)}, {Name: n(4)}, {Name: n(3)}}
	if c := common(local, map[string]bool{n(3): true, n(4): true}, n(5)); c != n(4) {
		t.Errorf("common %s", c)
	}
}

func TestResticAtLeast(t *testing.T) {
	for v, want := range map[string]bool{
		"restic 0.14.0 compiled with go1.19.8 on linux/amd64": false,
		"restic 0.16.4 compiled with go1.22.2 on linux/amd64": true,
		"restic 0.18.0 compiled with go1.24 on linux/amd64":   true,
		"restic 1.0.0":   true,
		"something else": true,
	} {
		if got := resticAtLeast(v, 0, 16); got != want {
			t.Errorf("%q: %v", v, got)
		}
	}
}
