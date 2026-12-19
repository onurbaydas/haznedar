package storage

import (
	"strings"
	"testing"
)

func TestUnitName(t *testing.T) {
	cases := map[string]string{
		"/srv/haznedar/tank":    "srv-haznedar-tank.mount",
		"/srv/haznedar/my-pool": `srv-haznedar-my\x2dpool.mount`,
		"/mnt/a b":              `mnt-a\x20b.mount`,
		"/":                     "-.mount",
	}
	for in, want := range cases {
		if got := UnitName(in, "mount"); got != want {
			t.Errorf("%s: %s want %s", in, got, want)
		}
	}
}

func TestOpenRCMountScript(t *testing.T) {
	s := OpenRCMountScript("Haznedar pool data", "UUID=1234-ab", "/srv/haznedar/data", "btrfs", "defaults,noatime", []string{"btrfs device scan"})
	for _, want := range []string{
		"#!/sbin/openrc-run\n",
		"\tneed localmount\n\tafter modules\n",
		"\tbtrfs device scan >/dev/null 2>&1\n\tdev=",
		"\tbefore samba nfs haznedar haznedar-webdav haznedar-s3 vsftpd minidlna targetcli\n",
		`dev="$(blkid -U '1234-ab')"`,
		`mount -t 'btrfs' -o 'defaults,noatime' "$dev" '/srv/haznedar/data'`,
		"umount '/srv/haznedar/data'",
	} {
		if !strings.Contains(s, want) {
			t.Errorf("missing %q in:\n%s", want, s)
		}
	}
	if s := OpenRCMountScript("x", "/dev/mapper/a'b", "/srv/x", "ext4", "", nil); !strings.Contains(s, `dev='/dev/mapper/a'\''b'`) || strings.Contains(s, "scan") {
		t.Errorf("quoting or after:\n%s", s)
	}
	// A volume group: activated, nothing mounted or unmounted.
	s = OpenRCMountScript("Haznedar pool vg", "vg", "", "", "", []string{"vgchange -ay 'vg'"})
	if !strings.Contains(s, "\tvgchange -ay 'vg' >/dev/null 2>&1\n\teend $?") || strings.Contains(s, "mount -t") || strings.Contains(s, "umount") {
		t.Errorf("volume group script:\n%s", s)
	}
}

func TestZFSKeyUnit(t *testing.T) {
	u := zfsKeyUnit("data")
	for _, want := range []string{"Before=zfs-mount.service\n", "After=zfs-import.target\n", "zfs load-key data'", "WantedBy=zfs-mount.service\n", "DefaultDependencies=no\n"} {
		if !strings.Contains(u, want) {
			t.Errorf("missing %q in:\n%s", want, u)
		}
	}
	if ZFSKeyUnit("data") != "haznedar-zfs-key-data.service" {
		t.Error(ZFSKeyUnit("data"))
	}
}
