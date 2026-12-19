package storage

import (
	"strings"
	"testing"
)

const zpoolStatusAll = `  pool: tank
 state: ONLINE
config:

	NAME                          STATE     READ WRITE CKSUM
	tank                          ONLINE       0     0     0
	  mirror-0                    ONLINE       0     0     0
	    /dev/disk/by-id/virtio-a  ONLINE       0     0     0
	    /dev/disk/by-id/virtio-b  ONLINE       0     0     0
	  mirror-1                    ONLINE       0     0     0
	    /dev/disk/by-id/virtio-c  ONLINE       0     0     0
	    replacing-0               DEGRADED     0     0     0
	      /dev/disk/by-id/virtio-d  FAULTED    0     0     0
	      /dev/disk/by-id/virtio-e  ONLINE     0     0     0
	special
	  mirror-2                    ONLINE       0     0     0
	    /dev/disk/by-id/virtio-f  ONLINE       0     0     0
	    /dev/disk/by-id/virtio-g  ONLINE       0     0     0
	logs
	  /dev/disk/by-id/virtio-h    ONLINE       0     0     0
	cache
	  /dev/disk/by-id/virtio-i    ONLINE       0     0     0
	spares
	  /dev/disk/by-id/virtio-j    AVAIL

errors: No known data errors
`

func TestZpoolClasses(t *testing.T) {
	ms, _, _ := parseZpoolStatus(zpoolStatusAll, nil)
	want := map[string][2]string{
		"virtio-a": {"data", "mirror-0"}, "virtio-c": {"data", "mirror-1"}, "virtio-d": {"data", "mirror-1"},
		"virtio-e": {"data", "mirror-1"}, "virtio-f": {"special", "mirror-2"}, "virtio-h": {"log", ""},
		"virtio-i": {"cache", ""}, "virtio-j": {"spare", ""},
	}
	got := map[string][2]string{}
	for _, m := range ms {
		got[m.Path[strings.LastIndex(m.Path, "/")+1:]] = [2]string{m.Class, m.Group}
	}
	for k, v := range want {
		if got[k] != v {
			t.Errorf("%s: got %v want %v", k, got[k], v)
		}
	}
	if len(ms) != 10 {
		t.Errorf("members: %d", len(ms))
	}
	if w := zfsVdevWidth(PoolStatus{Members: ms}); w != 2 {
		t.Errorf("width %d", w)
	}
}

func TestCheckChange(t *testing.T) {
	ms, _, _ := parseZpoolStatus(zpoolStatusAll, nil)
	st := PoolStatus{Members: ms}
	z := Pool{Name: "tank", Type: TypeZFS, Layout: "mirror"}
	ok := []DiskChange{
		{Action: ChangeAdd, Disks: []string{"x", "y"}},
		{Action: ChangeAdd, Disks: []string{"x", "y", "z", "w"}},
		{Action: ChangeSpare, Disks: []string{"x"}},
		{Action: ChangeLog, Disks: []string{"x", "y"}},
		{Action: ChangeSpecial, Disks: []string{"x", "y"}},
		{Action: ChangeAttach, Disks: []string{"x"}, Member: "virtio-a"},
		{Action: ChangeReplace, Disks: []string{"x"}, Member: "virtio-b"},
		{Action: ChangeRemove, Member: "virtio-j"},
	}
	for _, c := range ok {
		if _, err := CheckChange(z, st, c, false); err != nil {
			t.Errorf("%+v: %v", c, err)
		}
	}
	bad := []DiskChange{
		{Action: ChangeAdd, Disks: []string{"x"}},           // a mirror grows by pairs
		{Action: ChangeAdd, Disks: []string{"x", "y", "z"}}, // nor by three
		{Action: ChangeSpecial, Disks: []string{"x"}},       // special must be mirrored
		{Action: ChangeRemove, Member: "virtio-a"},          // a data disk cannot leave
		{Action: ChangeAttach, Disks: []string{"x"}, Member: "raidz1-0"},
		{Action: ChangeReplace, Disks: []string{"x"}, Member: "nope"},
	}
	for _, c := range bad {
		if _, err := CheckChange(z, st, c, false); err == nil {
			t.Errorf("%+v accepted", c)
		}
	}
	md := Pool{Name: "m", Type: TypeMD, Layout: "raid0"}
	if _, err := CheckChange(md, PoolStatus{}, DiskChange{Action: ChangeAdd, Disks: []string{"x"}}, false); err == nil {
		t.Error("raid0 grow accepted")
	}
	b := Pool{Name: "b", Type: TypeBtrfs, Layout: "raid1", Encrypted: true}
	if _, err := CheckChange(b, PoolStatus{}, DiskChange{Action: ChangeAdd, Disks: []string{"x"}}, false); err == nil {
		t.Error("encrypted add without passphrase accepted")
	}
	b2 := Pool{Name: "b", Type: TypeBtrfs, Layout: "raid1"}
	two := PoolStatus{Members: []Member{{Path: "/dev/vdb"}, {Path: "/dev/vdc"}}}
	if _, err := CheckChange(b2, two, DiskChange{Action: ChangeRemove, Member: "vdb"}, false); err == nil {
		t.Error("raid1 below two disks accepted")
	}
}

func TestParseZpoolImport(t *testing.T) {
	out := `   pool: old
     id: 1234
  state: ONLINE
 status: The pool was last accessed by another system.
 action: The pool can be imported using its name or numeric identifier and
	the '-f' flag.
 config:

	old         ONLINE
	  mirror-0  ONLINE
	    vdb     ONLINE
	    vdc     ONLINE

   pool: gone
     id: 99
  state: UNAVAIL
 config:

	gone        UNAVAIL  insufficient replicas
	  vdd       UNAVAIL
`
	f := parseZpoolImport(out, map[string]bool{})
	if len(f) != 2 || f[0].ID != "old" || !f[0].Usable || !strings.Contains(f[0].Note, "another system") || len(f[0].Devices) != 2 {
		t.Fatalf("%+v", f)
	}
	if f[1].Usable {
		t.Errorf("unavailable pool offered: %+v", f[1])
	}
}

func TestQuotaParsers(t *testing.T) {
	z := parseZFSSpace("user", "root\t1024\tnone\nalice\t5000\t1073741824\nbob\t10\tnone\n")
	if len(z) != 2 || z[0].Name != "alice" || z[0].Limit != 1<<30 || z[1].Limit != 0 {
		t.Fatalf("%+v", z)
	}
	rq := `*** Report for user quotas on device /dev/md127
Block grace time: 7days; Inode grace time: 7days
                        Block limits                File limits
User            used    soft    hard  grace    used  soft  hard  grace
----------------------------------------------------------------------
root      --      20       0       0              2     0     0
alice     +-  102400       0  102400  none       10     0     0
#1005     --       4       0    2048              1     0     0
bob       --       0       0       0              0     0     0
carol     --       0       0    1024              0     0     0
dave      --       8       0       0              1     0     0
`
	q := parseRepquota("user", rq)
	if len(q) != 4 || q[0].Name != "alice" || q[0].Limit != 102400*1024 || q[0].Used != 102400*1024 || q[1].Name != "1005" || q[2].Name != "carol" || q[3].Name != "dave" {
		t.Fatalf("%+v", q)
	}
}

func TestWholeDisk(t *testing.T) {
	for in, want := range map[string]string{
		"/dev/disk/by-id/virtio-HZLAB-x-D-part1": "/dev/disk/by-id/virtio-HZLAB-x-D",
		"/dev/sdb1":                              "/dev/sdb",
		"/dev/vdc9":                              "/dev/vdc",
		"/dev/nvme0n1p2":                         "/dev/nvme0n1",
		"/dev/disk/by-id/ata-WDC_1234":           "/dev/disk/by-id/ata-WDC_1234",
		"/dev/mapper/hz-data-1":                  "/dev/mapper/hz-data-1",
	} {
		if got := wholeDisk(in); got != want {
			t.Errorf("wholeDisk(%s) = %s, want %s", in, got, want)
		}
	}
	if l := removeDisk([]string{"/dev/disk/by-id/a-B", "/dev/disk/by-id/a-D"}, "/dev/disk/by-id/a-D-part1"); len(l) != 1 || l[0] != "/dev/disk/by-id/a-B" {
		t.Errorf("removeDisk: %v", l)
	}
}

// A disk that is being replaced cannot be replaced again, and an array that is rebuilding takes
// no other disk change until it is done (seen on Debian 12: the second replace left the new
// disk behind as a spare).
func TestCheckChangeRefusesOverlappingWork(t *testing.T) {
	md := Pool{Name: "data", Type: TypeMD, Layout: "raid1", Replacing: map[string]string{"/dev/vdb": "/dev/disk/by-id/virtio-X"}}
	st := PoolStatus{Pool: md, Health: "online", Members: []Member{{Path: "/dev/vdb", State: "online"}, {Path: "/dev/vdc", State: "online"}}}
	if _, err := CheckChange(md, st, DiskChange{Action: ChangeReplace, Member: "/dev/vdb", Disks: []string{"vde"}}, false); err == nil || !strings.Contains(err.Error(), "being replaced") {
		t.Fatalf("replacing a disk twice: %v", err)
	}
	md.Replacing = nil
	st.Activity = "recovery 38%"
	if _, err := CheckChange(md, st, DiskChange{Action: ChangeReplace, Member: "/dev/vdc", Disks: []string{"vde"}}, false); err == nil || !strings.Contains(err.Error(), "busy") {
		t.Fatalf("a change during a rebuild: %v", err)
	}
	if _, err := CheckChange(md, st, DiskChange{Action: ChangeSpare, Disks: []string{"vde"}}, false); err != nil {
		t.Fatalf("a spare during a rebuild is fine: %v", err)
	}
	st.Activity = ""
	if _, err := CheckChange(md, st, DiskChange{Action: ChangeReplace, Member: "/dev/vdc", Disks: []string{"vde"}}, false); err != nil {
		t.Fatalf("an ordinary replace: %v", err)
	}
}
