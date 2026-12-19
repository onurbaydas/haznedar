package storage

import (
	"context"
	"strings"
	"testing"

	"github.com/onurbaydas/haznedar/internal/sysrun"
)

// Output of a real RAID 1 on Debian 12 after both members were replaced by 6 GiB disks and the
// array was grown (dev/lab, 2026-12-19).
const mdDetailGrown = `/dev/md127:
           Version : 1.2
     Creation Time : Sat Dec 19 08:56:54 2026
        Raid Level : raid1
        Array Size : 6286336 (6.00 GiB 6.44 GB)
     Used Dev Size : 6286336 (6.00 GiB 6.44 GB)
      Raid Devices : 2
     Total Devices : 2
       Persistence : Superblock is persistent

     Intent Bitmap : Internal

       Update Time : Sat Dec 19 09:07:15 2026
             State : clean 
    Active Devices : 2
   Working Devices : 2
    Failed Devices : 0
     Spare Devices : 0

Consistency Policy : bitmap

              Name : any:data
              UUID : 3b722335:75aee8ef:e8d62fb6:75578f10
            Events : 132

    Number   Major   Minor   RaidDevice State
       3     254       64        0      active sync   /dev/vde
       4     254       80        1      active sync   /dev/vdf
`

const mdExamine6G = `/dev/vde:
          Magic : a92b4efc
        Version : 1.2
    Feature Map : 0x1
     Array UUID : 3b722335:75aee8ef:e8d62fb6:75578f10
           Name : any:data
  Creation Time : Sat Dec 19 08:56:54 2026
     Raid Level : raid1
   Raid Devices : 2

 Avail Dev Size : 12572672 sectors (6.00 GiB 6.44 GB)
     Array Size : 6286336 KiB (6.00 GiB 6.44 GB)
    Data Offset : 10240 sectors
   Super Offset : 8 sectors
   Unused Space : before=10160 sectors, after=0 sectors
          State : clean
    Device UUID : 371539ab:270b2521:31988ef1:3e4896ef

Internal Bitmap : 8 sectors from superblock
    Update Time : Sat Dec 19 09:07:15 2026
  Bad Block Log : 512 entries available at offset 16 sectors
       Checksum : b63bd7e7 - correct
         Events : 132


   Device Role : Active device 0
   Array State : AA ('A' == active, '.' == missing, 'R' == replacing)
`

type scripted struct {
	out map[string]string
	ran []string
}

func (s *scripted) Run(_ context.Context, c sysrun.Cmd) (sysrun.Result, error) {
	k := strings.Join(c.Argv, " ")
	s.ran = append(s.ran, k)
	return sysrun.Result{Stdout: s.out[k]}, nil
}
func (s *scripted) LookPath(string) bool { return true }

func TestGrowMDArray(t *testing.T) {
	// The array still uses 4 GiB of each member: it was made on 4 GiB disks.
	small := strings.NewReplacer("Used Dev Size : 6286336 (6.00 GiB 6.44 GB)", "Used Dev Size : 4189184 (4.00 GiB 4.29 GB)").Replace(mdDetailGrown)
	failed := strings.Replace(small, "Failed Devices : 0", "Failed Devices : 1", 1)
	degraded := strings.Replace(small, "State : clean", "State : clean, degraded", 1)
	smallMember := strings.Replace(mdExamine6G, "Avail Dev Size : 12572672", "Avail Dev Size : 8378368", 1)
	for _, c := range []struct {
		name, detail, vdf string
		grow              bool
	}{
		{"both members larger", small, mdExamine6G, true},
		{"already grown", mdDetailGrown, mdExamine6G, false},
		{"one member still small", small, smallMember, false},
		{"a failed member is still listed", failed, mdExamine6G, false},
		{"degraded", degraded, mdExamine6G, false},
	} {
		r := &scripted{out: map[string]string{
			"mdadm --detail /dev/md127": c.detail,
			"mdadm --examine /dev/vde":  mdExamine6G,
			"mdadm --examine /dev/vdf":  c.vdf,
		}}
		if err := growMDArray(context.Background(), r, "/dev/md127"); err != nil {
			t.Fatal(c.name, err)
		}
		grew := strings.Contains(strings.Join(r.ran, "\n"), "mdadm --grow /dev/md127 --size=max")
		if grew != c.grow {
			t.Errorf("%s: grow=%v, want %v (ran %q)", c.name, grew, c.grow, r.ran)
		}
	}
}

// A ZFS mirror whose disks ZFS partitioned itself is grown by naming the whole disks: with the
// partition, `zpool online -e` cannot relabel the disk (found on Ubuntu 24.04, ZFS 2.2).
func TestGrowZFSNamesWholeDisks(t *testing.T) {
	r := &scripted{out: map[string]string{
		"zpool list -HPv -o name data": "data\n\tmirror-0\n\t\t/dev/disk/by-id/virtio-HZN1-part1\n\t\t/dev/vdg\n",
	}}
	if _, err := growZFS(context.Background(), r, "data"); err != nil {
		t.Fatal(err)
	}
	got := strings.Join(r.ran, "\n")
	for _, want := range []string{"zpool online -e data /dev/disk/by-id/virtio-HZN1\n", "zpool online -e data /dev/vdg\n"} {
		if !strings.Contains(got+"\n", want) {
			t.Errorf("did not run %q; ran:\n%s", strings.TrimSpace(want), got)
		}
	}
	if strings.Contains(got, "-part1") && strings.Contains(got, "online -e data /dev/disk/by-id/virtio-HZN1-part1") {
		t.Errorf("named the partition although the whole disk worked:\n%s", got)
	}
}
