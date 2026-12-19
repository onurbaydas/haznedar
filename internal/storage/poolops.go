package storage

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/onurbaydas/haznedar/internal/engine"
	"github.com/onurbaydas/haznedar/internal/sysrun"
)

// Disk changes on an existing pool.
const (
	ChangeAdd     = "add"     // more capacity: a new vdev (ZFS), a new device (Btrfs, LVM), a reshape (mdraid)
	ChangeAttach  = "attach"  // ZFS: one more disk in a mirror (or a stripe becoming one), or in a RAID-Z vdev (expansion)
	ChangeSpare   = "spare"   // a hot spare that takes over when a disk fails
	ChangeCache   = "cache"   // ZFS L2ARC read cache
	ChangeLog     = "log"     // ZFS separate intent log (SLOG)
	ChangeSpecial = "special" // ZFS special vdev: metadata and small blocks on fast disks
	ChangeReplace = "replace" // a new disk takes a member's place
	ChangeRemove  = "remove"  // take a spare, cache or log (or a Btrfs device) out
)

// DiskChange is a request to change the disks of a pool.
type DiskChange struct {
	Action       string   `json:"action"`
	Disks        []string `json:"disks,omitempty"`        // new disks (kernel names: sdb, vdc)
	Member       string   `json:"member,omitempty"`       // replace/remove/attach: the member (path) or ZFS vdev (raidz1-0)
	EraseConfirm []string `json:"eraseConfirm,omitempty"` // new disks with data that may be erased
	Passphrase   string   `json:"passphrase,omitempty"`   // encrypted Btrfs/LVM/mdraid pools: the pool's passphrase
	Convert      string   `json:"convert,omitempty"`      // Btrfs: change the profile after adding (single → raid1 …)
}

// ChangeOwner is the ledger owner of what a disk change adds that must go when the pool is
// forgotten (an encrypted disk's crypttab line).
func ChangeOwner(p Pool, mapper string) string { return p.Owner() + "/disk:" + mapper }

// CheckChange validates a disk change against the pool as it is now. It returns what the
// change will do in one sentence, for the confirmation dialog.
func CheckChange(p Pool, st PoolStatus, c DiskChange, raidzExpansion bool) (string, error) {
	n := len(c.Disks)
	member := func() (Member, bool) {
		for _, m := range st.Members {
			if m.Path == c.Member || filepath.Base(m.Path) == c.Member {
				return m, true
			}
		}
		return Member{}, false
	}
	if c.Member != "" {
		for old := range p.Replacing {
			if old == c.Member || filepath.Base(old) == filepath.Base(c.Member) {
				return "", fmt.Errorf("disk %s is being replaced already; wait until the copy is done", filepath.Base(c.Member))
			}
		}
	}
	if (p.Type == TypeMD || p.Type == TypeBtrfs) && st.Activity != "" && c.Action != ChangeSpare {
		return "", fmt.Errorf("pool %s is busy (%s); change its disks when that is done", p.Name, st.Activity)
	}
	needDisks := func(min, max int) error {
		if n < min || (max > 0 && n > max) {
			if min == max {
				return fmt.Errorf("choose exactly %d new disk(s)", min)
			}
			return fmt.Errorf("choose %d or more new disks", min)
		}
		return nil
	}
	if p.Encrypted && (p.Type == TypeBtrfs || p.Type == TypeLVM) && len(c.Disks) > 0 && c.Passphrase == "" {
		return "", fmt.Errorf("pool %s is encrypted: enter its passphrase so the new disk can be encrypted the same way", p.Name)
	}
	switch p.Type {
	case TypeZFS:
		switch c.Action {
		case ChangeAdd:
			w := zfsVdevWidth(st)
			if p.Layout == "stripe" {
				w = 1
			}
			if err := needDisks(w, 0); err != nil {
				return "", err
			}
			if n%w != 0 {
				return "", fmt.Errorf("a %s pool grows by groups of %d disks (like its first group); choose %d, %d …", p.Layout, w, w, 2*w)
			}
			return fmt.Sprintf("Adds %d group(s) of %d disk(s) as %s: the pool gets larger. Groups cannot be taken out again later.", n/w, w, p.Layout), nil
		case ChangeAttach:
			if err := needDisks(1, 1); err != nil {
				return "", err
			}
			if strings.HasPrefix(c.Member, "raidz") {
				if !raidzExpansion {
					return "", fmt.Errorf("this ZFS version cannot add disks to a RAID-Z group (that needs OpenZFS 2.3 or later)")
				}
				return "The disk joins " + c.Member + ": the pool gets one disk larger once ZFS has spread the data (this takes hours).", nil
			}
			m, ok := member()
			if g := groupDisk(st, c.Member); g != "" {
				m, ok = Member{Path: g, Class: "data", Group: c.Member}, true
			}
			if !ok || (m.Class != "data" && m.Class != "") || (m.Group != "" && !strings.HasPrefix(m.Group, "mirror")) {
				return "", fmt.Errorf("choose a disk of a mirror (or of a single-disk group) to attach the new disk to")
			}
			return "The new disk becomes a mirror copy of " + filepath.Base(m.Path) + ": more redundancy, not more space.", nil
		case ChangeSpare:
			if err := needDisks(1, 0); err != nil {
				return "", err
			}
			return "The disks wait as spares: when a disk fails, ZFS rebuilds onto a spare by itself.", nil
		case ChangeCache:
			if err := needDisks(1, 0); err != nil {
				return "", err
			}
			return "The disks (fast SSDs) cache data that is read often. Losing a cache disk loses no data.", nil
		case ChangeLog:
			if err := needDisks(1, 2); err != nil {
				return "", err
			}
			return "The disks hold the intent log: synchronous writes (NFS, databases, VMs) finish faster. Use SSDs with power-loss protection; two are mirrored.", nil
		case ChangeSpecial:
			if p.Layout != "stripe" {
				if err := needDisks(2, 0); err != nil {
					return "", fmt.Errorf("a special vdev holds all metadata: on a redundant pool it must be a mirror of 2 or more disks")
				}
			} else if err := needDisks(1, 0); err != nil {
				return "", err
			}
			return "Metadata and small files go to the fast disks from now on. If the special vdev is lost the whole pool is lost, so it is mirrored; on RAID-Z pools it cannot be removed again.", nil
		case ChangeReplace:
			if err := needDisks(1, 1); err != nil {
				return "", err
			}
			if _, ok := member(); !ok {
				return "", fmt.Errorf("pool %s has no disk %s", p.Name, c.Member)
			}
			return "ZFS copies everything the old disk held onto the new one (resilver); the old disk leaves the pool when it is done.", nil
		case ChangeRemove:
			m, ok := member()
			if !ok {
				return "", fmt.Errorf("pool %s has no disk %s", p.Name, c.Member)
			}
			if (m.Class == "" || m.Class == "data") && strings.HasPrefix(m.Group, "mirror") {
				left := 0
				for _, o := range st.Members {
					if o.Group == m.Group && o.Path != m.Path && o.State == "online" {
						left++
					}
				}
				if left < 2 {
					return "", fmt.Errorf("the mirror would keep %d working disk(s); a mirror keeps at least two here. Replace the disk instead", left)
				}
				return fmt.Sprintf("The disk leaves %s; %d copies remain. No data is lost.", m.Group, left), nil
			}
			if m.Class != "spare" && m.Class != "cache" && m.Class != "log" {
				return "", fmt.Errorf("only spares, cache and log disks, and extra disks of a mirror, can be taken out of a ZFS pool here")
			}
			return "The " + m.Class + " disk leaves the pool. No data is lost.", nil
		}
	case TypeMD:
		switch c.Action {
		case ChangeAdd:
			if err := needDisks(1, 0); err != nil {
				return "", err
			}
			switch p.Layout {
			case "raid0":
				return "", fmt.Errorf("a RAID 0 array cannot grow here; create a new pool")
			case "raid1":
				return fmt.Sprintf("The array keeps %d more full copies: more redundancy, not more space (RAID 1 is as large as one disk).", n), nil
			case "raid10":
				if n%2 != 0 {
					return "", fmt.Errorf("RAID 10 grows by pairs of disks")
				}
			}
			return "The array is reshaped onto the new disks (this takes hours; it stays usable). The file system grows by itself when the reshape is done.", nil
		case ChangeSpare:
			if err := needDisks(1, 0); err != nil {
				return "", err
			}
			if p.Layout == "raid0" {
				return "", fmt.Errorf("RAID 0 has no redundancy to rebuild, so a spare would never be used")
			}
			return "The disks wait as spares: when a disk fails, the array rebuilds onto a spare by itself.", nil
		case ChangeReplace:
			if err := needDisks(1, 1); err != nil {
				return "", err
			}
			if p.Layout == "raid0" {
				return "", fmt.Errorf("a RAID 0 array cannot rebuild a disk; copy the data off and create a new pool")
			}
			if _, ok := member(); !ok && c.Member != "" {
				return "", fmt.Errorf("the array has no disk %s", c.Member)
			}
			return "The new disk is rebuilt from the others. A working old disk stays in the array until the copy is complete, so redundancy is never lower than now.", nil
		case ChangeRemove:
			m, ok := member()
			if !ok || (m.Class != "spare" && m.State != "faulted") {
				return "", fmt.Errorf("only a spare or a failed disk can be taken out of an array")
			}
			return "The disk leaves the array.", nil
		}
	case TypeBtrfs:
		if c.Convert != "" {
			if _, ok := minDisks[TypeBtrfs][c.Convert]; !ok {
				return "", fmt.Errorf("Btrfs has no profile %q", c.Convert)
			}
		}
		switch c.Action {
		case ChangeAdd:
			if err := needDisks(1, 0); err != nil {
				return "", err
			}
			if c.Convert != "" {
				if len(st.Members)+n < minDisks[TypeBtrfs][c.Convert] {
					return "", fmt.Errorf("%s needs at least %d disks", c.Convert, minDisks[TypeBtrfs][c.Convert])
				}
				return "The disks join the pool and the data is rewritten as " + c.Convert + " (a balance, in the background; it takes hours).", nil
			}
			return "The disks join the pool and the data is spread over all disks (a balance, in the background).", nil
		case ChangeReplace:
			if err := needDisks(1, 1); err != nil {
				return "", err
			}
			return "Btrfs copies the old disk's data onto the new one in the background; the old disk leaves when it is done.", nil
		case ChangeRemove:
			if _, ok := member(); !ok {
				return "", fmt.Errorf("the pool has no disk %s", c.Member)
			}
			if min := minDisks[TypeBtrfs][p.Layout]; len(st.Members)-1 < min {
				return "", fmt.Errorf("%s needs at least %d disks; convert it to another profile first", p.Layout, min)
			}
			return "Btrfs moves the disk's data onto the other disks, then lets the disk go. There must be enough free space.", nil
		}
	case TypeLVM:
		switch c.Action {
		case ChangeAdd:
			if err := needDisks(1, 0); err != nil {
				return "", err
			}
			return "The disks join the volume group and the thin pool grows.", nil
		case ChangeReplace:
			if err := needDisks(1, 1); err != nil {
				return "", err
			}
			if m, ok := member(); !ok || m.State != "online" {
				return "", fmt.Errorf("LVM can only move data off a disk that still works (pvmove); a missing disk's data is gone")
			}
			return "The data is moved from the old disk to the new one (pvmove), then the old disk leaves.", nil
		}
	case TypeSingle:
		return "", fmt.Errorf("a single-disk pool cannot take more disks; create a new pool and copy the data, or replicate it")
	}
	return "", fmt.Errorf("%s pools do not support %q", p.Type, c.Action)
}

// zfsVdevWidth is the number of disks in the pool's first data group.
func zfsVdevWidth(st PoolStatus) int {
	first, n := "", 0
	for _, m := range st.Members {
		if m.Class != "data" {
			continue
		}
		if first == "" {
			first = m.Group
			if first == "" {
				return 1
			}
		}
		if m.Group == first {
			n++
		}
	}
	if n == 0 {
		return 1
	}
	return n
}

// ChangePlan changes the disks of pool p. *out receives the pool as it is afterwards (its
// disk list and roles). CheckChange must have accepted c.
func ChangePlan(p Pool, st PoolStatus, c DiskChange, out *Pool) engine.Plan {
	*out = p
	if out.Roles == nil {
		out.Roles = map[string]string{}
	}
	pl := engine.Plan{Title: changeTitle(p, c), Owner: p.Owner()}
	add := func(title, detail string, do func(context.Context, *engine.Tx) error) {
		pl.Steps = append(pl.Steps, engine.Step{Title: title, Detail: detail, Do: do})
	}
	var disks []Disk
	var devs []string // what the pool tool is given: stable disk paths, or opened LUKS mappers
	if len(c.Disks) > 0 {
		add("Check the new disks", "refuse system disks, mounted disks and pool members; data only with confirmation", func(ctx context.Context, tx *engine.Tx) error {
			var err error
			disks, err = CheckDisksUsable(ctx, tx.Host().Runner, c.Disks, c.EraseConfirm)
			return err
		})
		add("Erase old signatures on the new disks", "wipefs --all", func(ctx context.Context, tx *engine.Tx) error {
			for _, d := range disks {
				if d.State == DiskFree {
					continue
				}
				if _, err := tx.Run(ctx, "wipefs", "--all", "--force", d.Path); err != nil {
					return err
				}
			}
			_, _ = tx.Run(ctx, "udevadm", "settle")
			return nil
		})
		if p.Encrypted && (p.Type == TypeBtrfs || p.Type == TypeLVM) {
			add("Encrypt the new disks", "LUKS2 with the pool's passphrase (and its key file when it unlocks at boot)", func(ctx context.Context, tx *engine.Tx) error {
				for _, d := range disks {
					m, err := luksAddDisk(ctx, tx, out, d.DevPath(), c.Passphrase)
					if err != nil {
						return err
					}
					devs = append(devs, "/dev/mapper/"+m)
				}
				return nil
			})
		} else {
			add("Use the disks by their stable names", "/dev/disk/by-id", func(ctx context.Context, tx *engine.Tx) error {
				for _, d := range disks {
					devs = append(devs, d.DevPath())
				}
				return nil
			})
		}
	}
	member := c.Member
	for _, m := range st.Members {
		if filepath.Base(m.Path) == c.Member {
			member = m.Path
		}
	}
	if g := groupDisk(st, c.Member); g != "" && c.Action == ChangeAttach {
		member = g // zpool attach names a disk of the mirror, not the mirror
	}
	run := func(ctx context.Context, tx *engine.Tx, argv ...string) error {
		_, err := tx.Run(ctx, argv...)
		return err
	}
	record := func() {
		for _, d := range disks {
			out.Disks = appendUnique(out.Disks, d.DevPath())
			if r := roleOf(c.Action); r != "" {
				out.Roles[d.DevPath()] = r
			}
		}
	}
	switch p.Type {
	case TypeZFS:
		add(changeTitle(p, c), zfsChangeDetail(p, c), func(ctx context.Context, tx *engine.Tx) error {
			ashift := zfsAshift(ctx, tx, p.Name)
			var argv []string
			switch c.Action {
			case ChangeAdd:
				argv = append([]string{"zpool", "add"}, ashift...)
				argv = append(argv, p.Name)
				w := zfsVdevWidth(st)
				if p.Layout == "stripe" {
					w = 1
				}
				for i := 0; i < len(devs); i += w {
					if p.Layout != "stripe" {
						argv = append(argv, p.Layout)
					}
					argv = append(argv, devs[i:i+w]...)
				}
			case ChangeAttach:
				argv = append(append([]string{"zpool", "attach"}, ashift...), p.Name, member, devs[0])
			case ChangeSpare, ChangeCache:
				argv = append([]string{"zpool", "add", p.Name, c.Action}, devs...)
			case ChangeLog, ChangeSpecial:
				argv = append(append([]string{"zpool", "add"}, ashift...), p.Name, c.Action)
				if len(devs) > 1 {
					argv = append(argv, "mirror")
				}
				argv = append(argv, devs...)
			case ChangeReplace:
				argv = append(append([]string{"zpool", "replace"}, ashift...), p.Name, member, devs[0])
			case ChangeRemove:
				argv = []string{"zpool", "remove", p.Name, member}
				// A disk of a mirror leaves it with detach; remove takes whole groups,
				// spares, cache and log devices.
				for _, m := range st.Members {
					if m.Path == member && (m.Class == "" || m.Class == "data") && strings.HasPrefix(m.Group, "mirror") {
						argv[1] = "detach"
					}
				}
			}
			if err := run(ctx, tx, argv...); err != nil {
				return err
			}
			record()
			if c.Action == ChangeReplace {
				// Followed until the resilver is done; then a larger disk can be used in full.
				out.Replacing = withReplacing(p.Replacing, member, devs[0])
			}
			if c.Action == ChangeRemove {
				out.Disks = removeDisk(out.Disks, member)
				removeRole(out.Roles, member)
				// The disk is out of the pool: its old label would make it look like a member
				// of a missing pool. Clearing it is best effort; the disk holds nothing used.
				_, _ = tx.Run(ctx, "zpool", "labelclear", "-f", member)
				// ZFS partitioned the whole disk it was given; the disk leaves as it came.
				if whole := wholeDisk(member); whole != member {
					for _, d := range p.Disks {
						if d == whole {
							_, _ = tx.Run(ctx, "wipefs", "--all", "--force", whole)
							_, _ = tx.Run(ctx, "blockdev", "--rereadpt", whole) // the kernel forgets the old partitions
						}
					}
				}
			}
			return nil
		})
	case TypeMD:
		md := MDNode(p)
		add(changeTitle(p, c), mdChangeDetail(p, c), func(ctx context.Context, tx *engine.Tx) error {
			switch c.Action {
			case ChangeAdd:
				for _, d := range devs {
					if err := run(ctx, tx, "mdadm", md, "--add", d); err != nil {
						return err
					}
					if err := tx.OnFailure("take "+d+" out of the array again", []string{"mdadm", md, "--remove", d}); err != nil {
						return err
					}
				}
				total := mdRaidDevices(ctx, tx, md) + len(devs)
				if err := run(ctx, tx, "mdadm", "--grow", md, "--raid-devices="+strconv.Itoa(total)); err != nil {
					return err
				}
				if p.Layout != "raid1" {
					tx.Note("The array is being reshaped; the file system of pool %s grows by itself when that is done.", p.Name)
				}
			case ChangeSpare:
				for _, d := range devs {
					if err := run(ctx, tx, "mdadm", md, "--add-spare", d); err != nil {
						return err
					}
				}
			case ChangeReplace:
				if err := run(ctx, tx, "mdadm", md, "--add-spare", devs[0]); err != nil {
					return err
				}
				// Should the replacement not start, the new disk does not stay behind as a spare.
				if err := tx.OnFailure("take "+devs[0]+" out of the array again", []string{"mdadm", md, "--remove", devs[0]}); err != nil {
					return err
				}
				state := memberState(st, member)
				if member != "" && state == "online" {
					// Hot replace: the old disk stays in the array until the new one holds a copy.
					if err := run(ctx, tx, "mdadm", md, "--replace", member, "--with", devs[0]); err != nil {
						return err
					}
					out.Replacing = withReplacing(p.Replacing, member, devs[0])
					tx.Note("The old disk leaves the array by itself when the copy is complete.")
				} else if member != "" {
					_ = run(ctx, tx, "mdadm", md, "--fail", member)
					if err := run(ctx, tx, "mdadm", md, "--remove", member); err != nil {
						return err
					}
					out.Disks = removeDisk(out.Disks, member)
				}
			case ChangeRemove:
				if memberState(st, member) != "spare" {
					_ = run(ctx, tx, "mdadm", md, "--fail", member)
				}
				if err := run(ctx, tx, "mdadm", md, "--remove", member); err != nil {
					return err
				}
				// The disk is out of the array: its md label would otherwise make the system try to
				// assemble it again at boot, and keep it from being used for a new pool.
				_ = run(ctx, tx, "mdadm", "--zero-superblock", member)
				out.Disks = removeDisk(out.Disks, member)
				removeRole(out.Roles, member)
				return nil
			}
			record()
			return nil
		})
	case TypeBtrfs:
		mnt := p.Mountpoint
		add(changeTitle(p, c), btrfsChangeDetail(p, c), func(ctx context.Context, tx *engine.Tx) error {
			switch c.Action {
			case ChangeAdd:
				if err := run(ctx, tx, append([]string{"btrfs", "device", "add", "-f"}, append(devs, mnt)...)...); err != nil {
					return err
				}
				record()
				out.Layout = layoutOr(c.Convert, p.Layout)
				bal := []string{"btrfs", "balance", "start", "--bg", "--full-balance"}
				if c.Convert != "" {
					bal = []string{"btrfs", "balance", "start", "--bg", "-dconvert=" + c.Convert, "-mconvert=" + btrfsMeta(c.Convert)}
				}
				return run(ctx, tx, append(bal, mnt)...)
			case ChangeReplace:
				src := member
				if id := btrfsDevID(st, member); id != "" && (member == "" || memberState(st, member) != "online") {
					src = id
				}
				if err := run(ctx, tx, "btrfs", "replace", "start", "-f", src, devs[0], mnt); err != nil {
					return err
				}
				record()
				out.Replacing = withReplacing(p.Replacing, member, devs[0])
				tx.Note("The copy runs in the background; its progress shows on the Storage page.")
			case ChangeRemove:
				if err := run(ctx, tx, "btrfs", "device", "remove", member, mnt); err != nil {
					return err
				}
				out.Disks = removeDisk(out.Disks, member)
			}
			return nil
		})
	case TypeLVM:
		add(changeTitle(p, c), "pvcreate, vgextend; lvextend the thin pool, or pvmove and vgreduce", func(ctx context.Context, tx *engine.Tx) error {
			for _, d := range devs {
				if err := run(ctx, tx, "pvcreate", "-y", d); err != nil {
					return err
				}
				if err := run(ctx, tx, "vgextend", p.Name, d); err != nil {
					return err
				}
			}
			switch c.Action {
			case ChangeAdd:
				if err := run(ctx, tx, "lvextend", "-l", "+95%FREE", p.Name+"/thinpool"); err != nil {
					return err
				}
			case ChangeReplace:
				if err := run(ctx, tx, "pvmove", member, devs[0]); err != nil {
					return err
				}
				if err := run(ctx, tx, "vgreduce", p.Name, member); err != nil {
					return err
				}
				_ = run(ctx, tx, "pvremove", "-y", member)
				out.Disks = removeDisk(out.Disks, member)
			}
			record()
			return nil
		})
	}
	return pl
}

// withReplacing adds one replacement to those still running: two disks can be replaced one
// after the other before the first old disk has left (larger disks, one at a time).
func withReplacing(cur map[string]string, old, repl string) map[string]string {
	out := make(map[string]string, len(cur)+1)
	for k, v := range cur {
		out[k] = v
	}
	out[old] = repl
	return out
}

func changeTitle(p Pool, c DiskChange) string {
	switch c.Action {
	case ChangeAdd:
		return "Add disks to pool " + p.Name
	case ChangeAttach:
		return "Attach a disk in pool " + p.Name
	case ChangeSpare:
		return "Add spare disks to pool " + p.Name
	case ChangeCache:
		return "Add cache disks to pool " + p.Name
	case ChangeLog:
		return "Add log disks to pool " + p.Name
	case ChangeSpecial:
		return "Add a special vdev to pool " + p.Name
	case ChangeReplace:
		if c.Member == "" {
			// The failed disk is already gone from the system: the array rebuilds onto the new one.
			return "Rebuild pool " + p.Name + " onto a new disk"
		}
		return "Replace disk " + filepath.Base(c.Member) + " in pool " + p.Name
	case ChangeRemove:
		return "Take disk " + filepath.Base(c.Member) + " out of pool " + p.Name
	}
	return "Change pool " + p.Name
}

func zfsChangeDetail(p Pool, c DiskChange) string {
	switch c.Action {
	case ChangeAdd:
		return "zpool add " + p.Name + " " + p.Layout + " <disks>"
	case ChangeAttach:
		return "zpool attach " + p.Name + " " + c.Member + " <disk>"
	case ChangeReplace:
		return "zpool replace " + p.Name + " " + c.Member + " <disk>"
	case ChangeRemove:
		return "zpool remove " + p.Name + " " + c.Member
	}
	return "zpool add " + p.Name + " " + c.Action + " <disks>"
}

func mdChangeDetail(p Pool, c DiskChange) string {
	switch c.Action {
	case ChangeAdd:
		return "mdadm --add, mdadm --grow --raid-devices=N"
	case ChangeSpare:
		return "mdadm --add-spare"
	case ChangeReplace:
		return "mdadm --add-spare <new>; mdadm --replace " + c.Member + " --with <new>"
	}
	return "mdadm --remove " + c.Member
}

func btrfsChangeDetail(p Pool, c DiskChange) string {
	switch c.Action {
	case ChangeAdd:
		if c.Convert != "" {
			return "btrfs device add; btrfs balance start -dconvert=" + c.Convert
		}
		return "btrfs device add; btrfs balance start --full-balance"
	case ChangeReplace:
		return "btrfs replace start " + c.Member + " <new disk>"
	}
	return "btrfs device remove " + c.Member
}

func roleOf(action string) string {
	switch action {
	case ChangeSpare, ChangeCache, ChangeLog, ChangeSpecial:
		return action
	}
	return ""
}

func layoutOr(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

func appendUnique(l []string, s string) []string {
	for _, x := range l {
		if x == s {
			return l
		}
	}
	return append(l, s)
}

func removeDisk(l []string, path string) []string {
	var out []string
	for _, x := range l {
		if x != path && filepath.Base(x) != filepath.Base(path) && wholeDisk(x) != wholeDisk(path) {
			out = append(out, x)
		}
	}
	return out
}

var (
	byIDPart = regexp.MustCompile(`-part[0-9]+$`)
	pPart    = regexp.MustCompile(`^(/dev/(?:nvme[0-9]+n[0-9]+|mmcblk[0-9]+|loop[0-9]+))p[0-9]+$`)
	sdPart   = regexp.MustCompile(`^(/dev/(?:[sv]d[a-z]+|xvd[a-z]+|hd[a-z]+))[0-9]+$`)
)

// wholeDisk names the disk a pool member is on: ZFS shows the partition it made
// (…-part1, /dev/sdb1), the pool record the whole disk.
func wholeDisk(path string) string {
	if byIDPart.MatchString(path) {
		return byIDPart.ReplaceAllString(path, "")
	}
	if m := pPart.FindStringSubmatch(path); m != nil {
		return m[1]
	}
	if m := sdPart.FindStringSubmatch(path); m != nil {
		return m[1]
	}
	return path
}

// removeRole forgets the role of the disk a member is on.
func removeRole(roles map[string]string, member string) {
	for k := range roles {
		if k == member || wholeDisk(k) == wholeDisk(member) {
			delete(roles, k)
		}
	}
}

// groupDisk returns the first working disk of ZFS group name ("mirror-0"), or "".
func groupDisk(st PoolStatus, name string) string {
	if !strings.HasPrefix(name, "mirror-") {
		return ""
	}
	for _, m := range st.Members {
		if m.Group == name && m.State == "online" {
			return m.Path
		}
	}
	return ""
}

func memberState(st PoolStatus, path string) string {
	for _, m := range st.Members {
		if m.Path == path {
			return m.State
		}
	}
	return ""
}

// btrfsDevID finds the devid of a member in `btrfs filesystem show` (a missing disk has no
// path any more, only its devid).
func btrfsDevID(st PoolStatus, path string) string {
	for _, l := range strings.Split(st.Detail, "\n") {
		f := strings.Fields(strings.TrimSpace(l))
		if len(f) < 2 || f[0] != "devid" {
			continue
		}
		gone := strings.Contains(strings.ToLower(l), "missing") // "MISSING" in btrfs-progs 6
		for i := range f {
			if f[i] == "path" && i+1 < len(f) && f[i+1] == path && path != "" {
				return f[1]
			}
		}
		if gone && (path == "" || strings.Contains(l, path)) {
			return f[1]
		}
	}
	return ""
}

// zfsAshift returns -o ashift=N for the pool's own sector size, so new disks match it.
func zfsAshift(ctx context.Context, tx *engine.Tx, pool string) []string {
	out, err := tx.Run(ctx, "zpool", "get", "-Hp", "-o", "value", "ashift", pool)
	if v := strings.TrimSpace(out); err == nil && v != "" && v != "0" && v != "-" {
		return []string{"-o", "ashift=" + v}
	}
	return nil
}

func mdRaidDevices(ctx context.Context, tx *engine.Tx, md string) int {
	out, _ := tx.Run(ctx, "mdadm", "--detail", "--export", md)
	n, _ := strconv.Atoi(exportValue(out, "MD_DEVICES"))
	return n
}

// RaidzExpansion reports whether the pool can grow a RAID-Z group by one disk (OpenZFS 2.3+).
func RaidzExpansion(ctx context.Context, r sysrun.Runner, pool string) bool {
	out, err := sysrun.Run(ctx, r, "zpool", "get", "-H", "-o", "value", "feature@raidz_expansion", pool)
	v := strings.TrimSpace(out)
	return err == nil && (v == "enabled" || v == "active")
}

// luksAddDisk encrypts one more disk of an encrypted pool with its passphrase (and key file),
// opens it and adds it to /etc/crypttab, recorded under the disk's own owner. It returns the
// mapper name.
func luksAddDisk(ctx context.Context, tx *engine.Tx, p *Pool, dev, pass string) (string, error) {
	if len(p.Mappers) > 0 {
		// The passphrase must be the pool's: test it on a disk that has it.
		first := firstLUKSDevice(ctx, tx, p.Mappers[0])
		if first != "" {
			if _, err := tx.RunCmd(ctx, sysrun.Cmd{Argv: []string{"cryptsetup", "open", "--test-passphrase", "--key-file=-", first}, Stdin: []byte(pass), Secret: true}); err != nil {
				return "", fmt.Errorf("the passphrase is not the one of pool %s", p.Name)
			}
		}
	}
	var mapper string
	for i := len(p.Mappers); ; i++ {
		mapper = fmt.Sprintf("hz-%s-%d", p.Name, i)
		if _, err := os.Stat("/dev/mapper/" + mapper); err != nil && !contains(p.Mappers, mapper) {
			break
		}
	}
	t := tx.As(ChangeOwner(*p, mapper))
	if _, err := t.RunCmd(ctx, sysrun.Cmd{Argv: []string{"cryptsetup", "luksFormat", "--batch-mode", "--type", "luks2", "--key-file=-", dev}, Stdin: []byte(pass), Secret: true}); err != nil {
		return "", err
	}
	keyfile := ""
	if p.AutoUnlock {
		keyfile = KeyDir + "/" + p.Name + ".key"
		if _, err := t.RunCmd(ctx, sysrun.Cmd{Argv: []string{"cryptsetup", "luksAddKey", "--batch-mode", "--key-file=-", dev, t.Path(keyfile)}, Stdin: []byte(pass), Secret: true}); err != nil {
			return "", err
		}
	}
	if _, err := t.RunCmd(ctx, sysrun.Cmd{Argv: []string{"cryptsetup", "open", "--key-file=-", dev, mapper}, Stdin: []byte(pass), Secret: true}); err != nil {
		return "", err
	}
	uuid, err := t.Run(ctx, "cryptsetup", "luksUUID", dev)
	if err != nil {
		return "", err
	}
	line := fmt.Sprintf("%s UUID=%s none luks,noauto", mapper, strings.TrimSpace(uuid))
	if keyfile != "" {
		line = fmt.Sprintf("%s UUID=%s %s luks,nofail", mapper, strings.TrimSpace(uuid), keyfile)
	}
	if err := t.EnsureLine("/etc/crypttab", line, ""); err != nil {
		return "", err
	}
	p.Mappers = append(p.Mappers, mapper)
	if p.AutoUnlock && tx.Host().Init == "openrc" {
		// The OpenRC script opens every disk at boot; rewrite it with the new one.
		if err := writeOpenRCMount(ctx, tx, p); err != nil {
			return "", err
		}
	} else if p.AutoUnlock && p.Mountpoint != "" && p.Type == TypeBtrfs {
		// The mount unit waits for every opened disk; rewrite it with the new one.
		if err := mountPool(ctx, tx, p); err != nil {
			return "", err
		}
	}
	return mapper, nil
}

func firstLUKSDevice(ctx context.Context, tx *engine.Tx, mapper string) string {
	out, err := tx.Run(ctx, "cryptsetup", "status", mapper)
	if err != nil {
		return ""
	}
	for _, l := range strings.Split(out, "\n") {
		if v, ok := strings.CutPrefix(strings.TrimSpace(l), "device:"); ok {
			return strings.TrimSpace(v)
		}
	}
	return ""
}

func contains(l []string, s string) bool {
	for _, x := range l {
		if x == s {
			return true
		}
	}
	return false
}

// GrowFS makes a pool's file system fill its device after the device grew (an mdraid reshape,
// a larger replacement disk). It does nothing when there is nothing to gain. An encrypted
// array needs its key file or passphrase to let the encryption layer grow too.
func GrowFS(ctx context.Context, r sysrun.Runner, p Pool, keyfile, pass string) (bool, error) {
	if p.Type == TypeZFS {
		return growZFS(ctx, r, p.Name)
	}
	if p.Mountpoint == "" || p.Type == TypeLVM {
		return false, nil
	}
	run := func(argv ...string) error { _, err := sysrun.Run(ctx, r, argv...); return err }
	// Whether it grew is measured, not assumed: resize2fs and btrfs resize succeed without
	// changing anything when the file system already fills its device.
	size := func() int64 {
		out, err := sysrun.Run(ctx, r, "findmnt", "-bno", "SIZE", p.Mountpoint)
		if err != nil {
			return 0
		}
		return atoi64(out)
	}
	before := size()
	if p.Type == TypeBtrfs {
		// Every device to its full size (a larger replacement disk).
		out, err := sysrun.Run(ctx, r, "btrfs", "filesystem", "show", "--raw", p.Mountpoint)
		if err != nil {
			return false, err
		}
		for _, l := range strings.Split(out, "\n") {
			f := strings.Fields(strings.TrimSpace(l))
			if len(f) >= 4 && f[0] == "devid" {
				_ = run("btrfs", "filesystem", "resize", f[1]+":max", p.Mountpoint)
			}
		}
		return size() > before, nil
	}
	if p.Type == TypeMD {
		// Members replaced by larger disks: the array itself takes the new size first.
		if err := growMDArray(ctx, r, MDNode(p)); err != nil {
			return false, err
		}
	}
	dev := p.Device
	if len(p.Mappers) == 1 {
		under, err := sysrun.Run(ctx, r, "blockdev", "--getsize64", MDDevice(p))
		mapped, err2 := sysrun.Run(ctx, r, "blockdev", "--getsize64", "/dev/mapper/"+p.Mappers[0])
		if err == nil && err2 == nil && atoi64(under) > atoi64(mapped)+64<<20 {
			c := sysrun.Cmd{Argv: []string{"cryptsetup", "resize", p.Mappers[0]}}
			switch {
			case pass != "":
				c = sysrun.Cmd{Argv: []string{"cryptsetup", "resize", "--key-file=-", p.Mappers[0]}, Stdin: []byte(pass), Secret: true}
			case keyfile != "":
				c.Argv = []string{"cryptsetup", "resize", "--key-file", keyfile, p.Mappers[0]}
			}
			if _, err := r.Run(ctx, c); err != nil {
				return false, fmt.Errorf("the encrypted layer of pool %s could not grow (it needs the passphrase): %w", p.Name, err)
			}
		}
		dev = "/dev/mapper/" + p.Mappers[0]
	}
	devSize, err := sysrun.Run(ctx, r, "blockdev", "--getsize64", dev)
	if err != nil {
		return false, err
	}
	fsSize, err := sysrun.Run(ctx, r, "findmnt", "-bno", "SIZE", p.Mountpoint)
	if err != nil {
		return false, err
	}
	ds, fs := atoi64(devSize), atoi64(fsSize)
	// Grow only when the device is at least 2% larger than the file system (metadata makes a
	// file system always a little smaller than its device).
	if ds == 0 || fs == 0 || float64(ds) < float64(fs)*1.02 {
		return false, nil
	}
	switch p.FS {
	case "ext4":
		err = run("resize2fs", dev)
	case "xfs":
		err = run("xfs_growfs", p.Mountpoint)
	case "btrfs":
		err = run("btrfs", "filesystem", "resize", "max", p.Mountpoint)
	default:
		return false, nil
	}
	return err == nil && size() > before, err
}

// growZFS lets a pool use larger disks that replaced smaller ones ("zpool online -e" on each
// disk; ZFS does not report this space as expandsize on Linux). A disk ZFS partitioned itself
// must be named whole, or ZFS cannot relabel it; a partition given by the admin is named as is.
// It reports whether the pool got bigger.
func growZFS(ctx context.Context, r sysrun.Runner, pool string) (bool, error) {
	size := func() int64 {
		v, _ := sysrun.Run(ctx, r, "zpool", "get", "-Hpo", "value", "size", pool)
		return atoi64(v)
	}
	before := size()
	out, err := sysrun.Run(ctx, r, "zpool", "list", "-HPv", "-o", "name", pool)
	if err != nil {
		return false, err
	}
	for _, l := range strings.Split(out, "\n") {
		f := strings.Fields(l)
		if len(f) == 0 || !strings.HasPrefix(f[0], "/dev/") {
			continue
		}
		if w := wholeDisk(f[0]); w != f[0] {
			if _, err := sysrun.Run(ctx, r, "zpool", "online", "-e", pool, w); err == nil {
				continue
			}
		}
		if _, err := sysrun.Run(ctx, r, "zpool", "online", "-e", pool, f[0]); err != nil {
			return false, err
		}
	}
	return size() > before, nil
}

// growMDArray lets an array use all of its members once every member has at least 64 MB more
// than the array uses (each was replaced by a larger disk). Only a healthy array is grown: a
// failed member that is still listed keeps the old size, and a rebuild must finish first.
func growMDArray(ctx context.Context, r sysrun.Runner, md string) error {
	det, err := sysrun.Run(ctx, r, "mdadm", "--detail", md)
	if err != nil {
		return nil // not assembled: nothing to grow now
	}
	var used int64 // KiB
	var members []string
	for _, l := range strings.Split(det, "\n") {
		k, v, ok := strings.Cut(strings.TrimSpace(l), " : ")
		if ok {
			switch strings.TrimSpace(k) {
			case "Used Dev Size":
				used = atoi64(strings.Fields(v)[0])
			case "Failed Devices":
				if strings.TrimSpace(v) != "0" {
					return nil
				}
			case "State":
				if strings.Contains(v, "degraded") || strings.Contains(v, "resyncing") || strings.Contains(v, "recovering") || strings.Contains(v, "reshaping") {
					return nil
				}
			}
			continue
		}
		if f := strings.Fields(l); len(f) >= 2 && strings.Contains(l, "active sync") && strings.HasPrefix(f[len(f)-1], "/dev/") {
			members = append(members, f[len(f)-1])
		}
	}
	if used == 0 || len(members) == 0 {
		return nil
	}
	for _, m := range members {
		ex, err := sysrun.Run(ctx, r, "mdadm", "--examine", m)
		if err != nil {
			return nil
		}
		var avail int64 // KiB
		for _, l := range strings.Split(ex, "\n") {
			if k, v, ok := strings.Cut(strings.TrimSpace(l), " : "); ok && strings.TrimSpace(k) == "Avail Dev Size" {
				avail = atoi64(strings.Fields(v)[0]) / 2 // sectors
			}
		}
		if avail < used+64<<10 {
			return nil
		}
	}
	_, err = sysrun.Run(ctx, r, "mdadm", "--grow", md, "--size=max")
	return err
}

func atoi64(s string) int64 {
	n, _ := strconv.ParseInt(strings.TrimSpace(s), 10, 64)
	return n
}

// MountDegraded mounts a Btrfs pool that lost a disk and so was not mounted at boot. It is
// done once, by the admin: the mount unit stays as it is, so the next boot after the disk is
// replaced mounts the pool normally, and a pool never runs degraded without anyone knowing.
func MountDegraded(ctx context.Context, r sysrun.Runner, p Pool) error {
	if p.Type != TypeBtrfs || p.Mountpoint == "" {
		return fmt.Errorf("only a Btrfs pool is mounted degraded: other pools mount with a disk missing")
	}
	if _, err := sysrun.Run(ctx, r, "findmnt", "-n", p.Mountpoint); err == nil {
		return fmt.Errorf("pool %s is mounted already", p.Name)
	}
	uuid, ok := strings.CutPrefix(p.Device, "UUID=")
	if !ok {
		return fmt.Errorf("pool %s has no file system UUID", p.Name)
	}
	_, _ = sysrun.Run(ctx, r, "btrfs", "device", "scan")
	_, err := sysrun.Run(ctx, r, "mount", "-t", "btrfs", "-o", "defaults,noatime,compress=zstd:1,degraded", "/dev/disk/by-uuid/"+uuid, p.Mountpoint)
	return err
}
