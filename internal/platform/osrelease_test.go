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
