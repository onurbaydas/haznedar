package storage

import (
	"strings"
	"testing"
)

func TestValidate(t *testing.T) {
	ok := PoolRequest{Name: "tank", Type: TypeZFS, Layout: "mirror", Disks: []string{"a", "b"}}
	if err := ok.Validate(nil); err != nil {
		t.Fatal(err)
	}
	if ok.Mountpoint != "/srv/haznedar/tank" {
		t.Fatal(ok.Mountpoint)
	}
	bad := []PoolRequest{
		{Name: "Tank", Type: TypeZFS, Layout: "mirror", Disks: []string{"a", "b"}},
		{Name: "mirror", Type: TypeZFS, Layout: "mirror", Disks: []string{"a", "b"}},
		{Name: "tank", Type: TypeZFS, Layout: "raidz2", Disks: []string{"a", "b", "c"}},
		{Name: "tank", Type: TypeMD, Layout: "raid10", Disks: []string{"a", "b", "c", "d", "e"}},
		{Name: "tank", Type: TypeSingle, Layout: "single", Disks: []string{"a"}, Mountpoint: "/etc"},
		{Name: "tank", Type: TypeSingle, Layout: "single", Disks: []string{"a"}, Encrypt: true, Passphrase: "short"},
		{Name: "tank", Type: TypeMD, Layout: "raid1", Disks: []string{"a", "b"}, FS: "ntfs"},
	}
	for i, r := range bad {
		if err := r.Validate(nil); err == nil {
			t.Errorf("case %d accepted: %+v", i, r)
		}
	}
	dup := PoolRequest{Name: "tank", Type: TypeZFS, Layout: "stripe", Disks: []string{"a"}}
	if dup.Validate([]string{"tank"}) == nil {
		t.Fatal("duplicate name accepted")
	}
}

func TestRecommend(t *testing.T) {
	cases := []struct {
		n      int
		c      Capabilities
		typ, l string
	}{
		{2, Capabilities{ZFS: true}, TypeZFS, "mirror"},
		{4, Capabilities{ZFS: true}, TypeZFS, "raidz1"},
		{6, Capabilities{ZFS: true}, TypeZFS, "raidz2"},
		{2, Capabilities{Btrfs: true, MD: true}, TypeBtrfs, "raid1"},
		{1, Capabilities{MD: true}, TypeSingle, "single"},
		{2, Capabilities{MD: true}, TypeMD, "raid1"},
		{4, Capabilities{MD: true}, TypeMD, "raid5"},
		{6, Capabilities{MD: true}, TypeMD, "raid6"},
	}
	for _, c := range cases {
		r := Recommend(PoolRequest{Disks: make([]string, c.n)}, c.c, 4<<40)
		if r.Type != c.typ || r.Layout != c.l {
			t.Errorf("%d disks %+v: %s/%s, want %s/%s", c.n, c.c, r.Type, r.Layout, c.typ, c.l)
		}
		if err := r.Validate(nil); err != nil {
			t.Errorf("recommendation invalid: %v", err)
		}
	}
}

func TestUsable(t *testing.T) {
	if Usable(TypeZFS, "raidz2", 6, 10) != 40 || Usable(TypeBtrfs, "raid1", 3, 10) != 15 || Usable(TypeMD, "raid1", 3, 10) != 10 {
		t.Fatal("capacity math")
	}
}

func TestRecommendKeepsChosenType(t *testing.T) {
	all := Capabilities{ZFS: true, Btrfs: true, MD: true, LVM: true}
	cases := []struct {
		typ    string
		n      int
		layout string
	}{
		{TypeMD, 4, "raid5"}, {TypeMD, 2, "raid1"}, {TypeMD, 1, "raid1"},
		{TypeBtrfs, 2, "raid1"}, {TypeZFS, 3, "raidz1"}, {TypeSingle, 1, "single"}, {TypeLVM, 2, "linear"},
	}
	for _, c := range cases {
		r := Recommend(PoolRequest{Type: c.typ, Disks: make([]string, c.n)}, all, 1<<40)
		if r.Type != c.typ || r.Layout != c.layout {
			t.Errorf("%s with %d disks: got %s/%s, want %s/%s", c.typ, c.n, r.Type, r.Layout, c.typ, c.layout)
		}
	}
}

func TestExplainCountsBtrfsCopies(t *testing.T) {
	if got := Explain(TypeBtrfs, "raid1", 3); !strings.Contains(got, "any one disk") {
		t.Fatalf("Btrfs raid1 keeps two copies on any number of disks: %q", got)
	}
	if got := Explain(TypeMD, "raid1", 3); !strings.Contains(got, "2 of 3") {
		t.Fatalf("md raid1 mirrors to every disk: %q", got)
	}
}

func TestBtrfsScrubActivity(t *testing.T) {
	running := "UUID: x\nScrub started:    Mon Dec  7 17:34:39 2026\nStatus:           running\nTotal to scrub:   601.03MiB\nBytes scrubbed:   300.51MiB  (50.00%)\nError summary:    no errors found\n"
	if got := btrfsScrubActivity(running); got != "scrub 50%" {
		t.Fatalf("running: %q", got)
	}
	done := "UUID: x\nStatus:           finished\nTotal to scrub:   601.05MiB\nError summary:    no errors found\n"
	if got := btrfsScrubActivity(done); got != "" {
		t.Fatalf("finished: %q", got)
	}
	if got := btrfsScrubActivity("UUID: x\n\tno stats available\nTotal to scrub:   601.03MiB\n"); got != "" {
		t.Fatalf("never run: %q", got)
	}
}

// btrfs-progs 6.2 (Debian 12) with one disk of a RAID 1 pulled out of the running VM.
func TestParseBtrfsShowMissing(t *testing.T) {
	out := "Label: 'data'  uuid: fab2c5c7-7559-4d10-a7ec-823170fdf35e\n\tTotal devices 2 FS bytes used 210108416\n" +
		"\tdevid    1 size 4294967296 used 706281472 path /dev/vdb\n" +
		"\tdevid    2 size 0 used 0 path /dev/disk/by-id/virtio-HZLAB-deb12-C MISSING\n"
	m, h, p := parseBtrfsShow(out, "online", nil)
	if h != "degraded" || len(p) != 1 || len(m) != 2 || m[1].Path != "/dev/disk/by-id/virtio-HZLAB-deb12-C" || m[1].State != "missing" || m[0].State != "online" {
		t.Fatalf("%q %v %+v", h, p, m)
	}
	old := "\tdevid    1 size 4294967296 used 706281472 path /dev/vdb\n\t*** Some devices missing\n"
	if _, h, _ := parseBtrfsShow(old, "online", nil); h != "degraded" {
		t.Fatal("older btrfs-progs wording not seen")
	}
	if _, h, _ := parseBtrfsShow("\tdevid    1 size 4294967296 used 1 path /dev/vdb\n", "online", nil); h != "online" {
		t.Fatal("healthy pool marked degraded")
	}
}

func TestBtrfsDevIDOfMissingDisk(t *testing.T) {
	st := PoolStatus{Detail: "\tdevid    1 size 4294967296 used 706281472 path /dev/vdb\n" +
		"\tdevid    2 size 0 used 0 path /dev/disk/by-id/virtio-HZLAB-deb12-C MISSING\n"}
	for path, want := range map[string]string{"": "2", "/dev/disk/by-id/virtio-HZLAB-deb12-C": "2", "/dev/vdb": "1", "/dev/vdx": ""} {
		if got := btrfsDevID(st, path); got != want {
			t.Errorf("%q: devid %q, want %q", path, got, want)
		}
	}
}
