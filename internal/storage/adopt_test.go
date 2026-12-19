package storage

import (
	"context"
	"strings"
	"testing"

	"github.com/onurbaydas/haznedar/internal/platform"
	"github.com/onurbaydas/haznedar/internal/sysrun"
)

// lsblk on Ubuntu 24.04 after a Btrfs was made on a disk plugged into the running VM: udev
// recorded no file system for it (dev/lab/e2e-adopt.sh, 2026-12-19).
const lsblkStale = `{"blockdevices": [
  {"name":"/dev/vda", "type":"disk", "fstype":null, "label":null, "uuid":null, "size":25769803776, "mountpoints":[null],
   "children": [
     {"name":"/dev/vda1", "type":"part", "fstype":"ext4", "label":"cloudimg-rootfs", "uuid":"59134bd0-a76f-4ea0-8e4a-770b2e1eafc2", "size":24694996480, "mountpoints":["/"]}
   ]},
  {"name":"/dev/vde", "type":"disk", "fstype":null, "label":null, "uuid":null, "size":4294967296, "mountpoints":["/mnt/b"]},
  {"name":"/dev/vdf", "type":"disk", "fstype":null, "label":null, "uuid":null, "size":4294967296, "mountpoints":[null]}
]}`

func TestFindAdoptableProbesWhatUdevMissed(t *testing.T) {
	r := sysrun.NewFake()
	r.Responses["lsblk -J -b -p -o NAME,TYPE,FSTYPE,LABEL,UUID,SIZE,MOUNTPOINTS"] = sysrun.Result{Stdout: lsblkStale}
	r.Responses["blkid -p -o export /dev/vde"] = sysrun.Result{Stdout: "DEVNAME=/dev/vde\nLABEL=bfs\nUUID=d7f08742-f42e-4c61-9ac5-8ba21e1790e2\nTYPE=btrfs\nUSAGE=filesystem\n"}
	r.Fail["blkid -p -o export /dev/vdf"] = &sysrun.ExitError{Argv: []string{"blkid"}, Code: 2}
	found := FindAdoptable(context.Background(), r, map[string]bool{})
	var b *Found
	for i := range found {
		if found[i].Kind == TypeBtrfs {
			b = &found[i]
		}
	}
	if b == nil || b.Label != "bfs" || b.ID != "d7f08742-f42e-4c61-9ac5-8ba21e1790e2" || b.Mountpoint != "/mnt/b" || !b.Usable {
		t.Fatalf("btrfs not found: %+v", found)
	}
	if r.Called("blkid -p -o export /dev/vda") || r.Called("blkid -p -o export /dev/vda1") {
		t.Fatal("probed a device lsblk knew, or a disk with partitions")
	}
	if len(found) != 2 {
		t.Fatalf("%+v", found)
	}
}

// Without quota support in the kernel, an ext4 pool is left alone: an ext4 with the quota
// feature would not mount (Ubuntu's virtual kernel, dev/lab/e2e-adopt.sh).
func TestKernelQuotaSupport(t *testing.T) {
	r := sysrun.NewFake()
	h := &platform.Host{OS: platform.OSRelease{ID: "ubuntu", Family: platform.Debian}, Runner: r}
	if err := kernelQuotaSupport(context.Background(), h); err != nil {
		t.Fatal(err)
	}
	r.Fail["modprobe -n -q quota_v2"] = &sysrun.ExitError{Argv: []string{"modprobe"}, Code: 1}
	err := kernelQuotaSupport(context.Background(), h)
	if err == nil || !strings.Contains(err.Error(), "linux-generic") || !strings.Contains(err.Error(), "Nothing was changed") {
		t.Fatalf("%v", err)
	}
	pl := EnableQuotaPlan(h, Pool{Name: "old", FS: "ext4", Mountpoint: "/srv/haznedar/old"}, &Pool{})
	if len(pl.Steps) == 0 || !strings.Contains(pl.Steps[0].Title, "kernel") {
		t.Fatal("the kernel check is not the first step")
	}
	if pl := EnableQuotaPlan(h, Pool{Name: "x", FS: "xfs", Mountpoint: "/srv/haznedar/x"}, &Pool{}); strings.Contains(pl.Steps[0].Title, "kernel") {
		t.Fatal("XFS keeps its quotas in the xfs module: no check")
	}
}
