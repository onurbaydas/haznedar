package shares

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestValidate(t *testing.T) {
	users := map[string]bool{"alice": true, "bob": true}
	groups := map[string]bool{"family": true}
	ok := Share{Name: "Media", SMB: SMB{Enabled: true}, Users: map[string]string{"alice": "rw"}}
	if err := ok.Validate(users, groups); err != nil {
		t.Fatal(err)
	}
	bad := []Share{
		{Name: "global", SMB: SMB{Enabled: true, Guest: "ro"}},
		{Name: "x", SMB: SMB{Enabled: true}},
		{Name: "x", SMB: SMB{Enabled: true}, Users: map[string]string{"mallory": "rw"}},
		{Name: "x", SMB: SMB{Enabled: true, Guest: "ro", Extra: map[string]string{"root preexec": "/bin/sh"}}},
		{Name: "x", SMB: SMB{Enabled: true, Guest: "ro", Extra: map[string]string{"comment": "a\n[evil]"}}},
		{Name: "x", NFS: NFS{Enabled: true}},
		{Name: "x", NFS: NFS{Enabled: true, Clients: []NFSClient{{Host: "a b", Access: "rw"}}}},
		{Name: "x", NFS: NFS{Enabled: true, Clients: []NFSClient{{Host: "10.0.0.0/8", Access: "rw", Extra: "rw)(evil"}}}},
		{Name: "x", SMB: SMB{Enabled: true, Guest: "ro"}, Comment: "line\nbreak"},
	}
	for i, s := range bad {
		if s.Validate(users, groups) == nil {
			t.Errorf("case %d accepted", i)
		}
	}
}

func TestSMBConf(t *testing.T) {
	s := Share{Name: "media", Path: "/srv/haznedar/tank/media", Dataset: "tank/media",
		Users: map[string]string{"alice": "rw", "bob": "ro"}, Groups: map[string]string{"family": "rw"},
		SMB: SMB{Enabled: true, RecycleBin: true, PreviousVersions: true, TimeMachine: true}}
	c := SMBConf(s)
	for _, want := range []string{"[media]", "valid users = alice bob @family", "write list = alice @family", "read list = bob",
		"vfs objects = catia fruit streams_xattr shadow_copy2 recycle", "shadow:snapdir = .zfs/snapshot", "read only = yes"} {
		if !strings.Contains(c, want) {
			t.Errorf("missing %q in\n%s", want, c)
		}
	}
}

func TestExports(t *testing.T) {
	f := false
	s := Share{Name: "vm", Path: "/srv/haznedar/tank/vm images", NFS: NFS{Enabled: true, Clients: []NFSClient{
		{Host: "192.168.1.0/24", Access: "rw", Squash: "none", Security: "sys"},
		{Host: "*", Access: "ro", Squash: "all", MapTo: "alice", Sync: &f, Security: "sys"}}}}
	e := Exports(s, func(string) (int, int, bool) { return 1001, 100, true })
	want := `"/srv/haznedar/tank/vm images" 192.168.1.0/24(rw,sync,no_root_squash,no_subtree_check,sec=sys) *(ro,async,all_squash,anonuid=1001,anongid=100,no_subtree_check,sec=sys)`
	if !strings.Contains(e, want) {
		t.Fatalf("%s", e)
	}
}

func TestACLSpec(t *testing.T) {
	s := Share{Users: map[string]string{"bob": "ro", "alice": "rw"}}
	if got := ACLSpec(s); got != "u:alice:rwX,d:u:alice:rwX,u:bob:rX,d:u:bob:rX,m::rwx,d:m::rwx" {
		t.Fatal(got)
	}
}

// Every name Validate accepts gives a folder directly inside the pool.
func FuzzShareNameStaysInPool(f *testing.F) {
	for _, s := range []string{"media", "a..b", "..", ".", "../etc", "a/b", "Media.2026", "x-y_z", "a/../b"} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, name string) {
		s := Share{Name: name, Users: map[string]string{"alice": "rw"}}
		if s.Validate(map[string]bool{"alice": true}, nil) != nil {
			return
		}
		p := filepath.Join("/srv/pool", s.Name)
		if filepath.Dir(p) != "/srv/pool" || filepath.Base(p) != s.Name {
			t.Fatalf("share %q maps to %q, outside the pool", name, p)
		}
	})
}
