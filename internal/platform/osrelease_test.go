package platform

import (
	"os"
	"path/filepath"
	"testing"
)

func TestFamilyOf(t *testing.T) {
	cases := []struct {
		id   string
		like []string
		want Family
	}{
		{"debian", nil, Debian},
		{"ubuntu", []string{"debian"}, Debian},
		{"linuxmint", []string{"ubuntu", "debian"}, Debian},
		{"fedora", nil, Fedora},
		{"rocky", []string{"rhel", "centos", "fedora"}, RHEL},
		{"almalinux", []string{"rhel", "centos", "fedora"}, RHEL},
		{"centos", []string{"rhel", "fedora"}, RHEL},
		{"opensuse-tumbleweed", []string{"opensuse", "suse"}, SUSE},
		{"opensuse-leap", []string{"suse", "opensuse"}, SUSE},
		{"arch", nil, Arch},
		{"manjaro", []string{"arch"}, Arch},
		{"alpine", nil, Alpine},
		{"nixos", nil, Unknown},
	}
	for _, c := range cases {
		if got := FamilyOf(c.id, c.like); got != c.want {
			t.Errorf("%s %v: got %s want %s", c.id, c.like, got, c.want)
		}
	}
}

func TestReadOSRelease(t *testing.T) {
	p := filepath.Join(t.TempDir(), "os-release")
	os.WriteFile(p, []byte("NAME=\"Rocky Linux\"\nID=\"rocky\"\nID_LIKE=\"rhel centos fedora\"\nVERSION_ID=\"10.1\"\nPRETTY_NAME=\"Rocky Linux 10.1 (Red Quartz)\"\n# comment\n"), 0o644)
	o := ReadOSRelease(p)
	if o.ID != "rocky" || o.Version != "10.1" || o.Family != RHEL || len(o.IDLike) != 3 {
		t.Fatalf("%+v", o)
	}
}

func TestSpecForRHEL8(t *testing.T) {
	el8 := OSRelease{ID: "almalinux", Version: "8.10", Family: RHEL}
	el9 := OSRelease{ID: "almalinux", Version: "9.5", Family: RHEL}
	if s, ok := SpecFor(PkgRestic, el8); ok || s.Note == "" {
		t.Fatalf("restic on EL 8: %+v %v", s, ok)
	}
	if _, ok := SpecFor(PkgRestic, el9); !ok {
		t.Fatal("restic on EL 9 refused")
	}
	if _, ok := SpecFor(PkgSamba, el8); !ok {
		t.Fatal("samba on EL 8 refused")
	}
}

func TestSpecForLeapTargetcli(t *testing.T) {
	s, ok := SpecFor(PkgTarget, OSRelease{ID: "opensuse-leap", Version: "16.0", Family: SUSE})
	if !ok || s.Names[len(s.Names)-1] != "python3-curses" {
		t.Fatalf("%+v", s)
	}
	if s, _ := SpecFor(PkgTarget, OSRelease{ID: "opensuse-tumbleweed", Family: SUSE}); len(s.Names) != 1 {
		t.Fatalf("tumbleweed: %+v", s)
	}
}
