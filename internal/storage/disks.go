// Package storage manages disks, pools (ZFS, Linux RAID, LVM, Btrfs, single disks), file
// systems, mounts, encryption and snapshots.
//
// Data safety rules, enforced here and not only in the UI:
//   - A disk that holds the running system, is mounted, is swap or belongs to a pool or array
//     can never be selected for a new pool.
//   - A disk with any other signature (a file system, a partition table) is only used when
//     the request names it in EraseConfirm; the UI makes the user type the disk's name.
//   - The check runs again inside the plan, right before the disk is written, so a disk that
//     changed between page load and button press is refused.
package storage

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/onurbaydas/haznedar/internal/sysrun"
)

// DiskState says whether a disk can be used for something new.
type DiskState string

const (
	DiskFree   DiskState = "free"   // no partitions, no signatures
	DiskData   DiskState = "data"   // has a file system or partitions: usable only after an explicit erase
	DiskInUse  DiskState = "in-use" // mounted, swap, or the system disk: never offered
	DiskMember DiskState = "member" // part of a pool/array/volume group: never offered
)

// Disk is one whole block device.
type Disk struct {
	Name       string      `json:"name"`           // sda, nvme0n1
	Path       string      `json:"path"`           // /dev/sda
	ByID       string      `json:"byId,omitempty"` // stable /dev/disk/by-id path, preferred for pools
	Size       int64       `json:"size"`
	Model      string      `json:"model,omitempty"`
	Serial     string      `json:"serial,omitempty"`
	Vendor     string      `json:"vendor,omitempty"`
	Transport  string      `json:"transport,omitempty"` // sata, nvme, usb, virtio …
	Rotational bool        `json:"rotational"`
	Removable  bool        `json:"removable"`
	ReadOnly   bool        `json:"readOnly"`
	State      DiskState   `json:"state"`
	Reason     string      `json:"reason,omitempty"` // why it is in use / what is on it
	Usage      []string    `json:"usage,omitempty"`  // file systems, mount points, pool names found on it
	Parts      []Partition `json:"partitions,omitempty"`
	Kind       string      `json:"kind"` // hdd, ssd, nvme, usb, virtual
}

// Partition is a partition or a device stacked on a disk.
type Partition struct {
	Name        string   `json:"name"`
	Path        string   `json:"path"`
	Size        int64    `json:"size"`
	FSType      string   `json:"fstype,omitempty"`
	Label       string   `json:"label,omitempty"`
	UUID        string   `json:"uuid,omitempty"`
	Mountpoints []string `json:"mountpoints,omitempty"`
}

type lsblkDev struct {
	Name        string      `json:"name"`
	Path        string      `json:"path"`
	Type        string      `json:"type"`
	Size        json.Number `json:"size"`
	Model       *string     `json:"model"`
	Serial      *string     `json:"serial"`
	Vendor      *string     `json:"vendor"`
	Tran        *string     `json:"tran"`
	Rota        flexBool    `json:"rota"`
	RM          flexBool    `json:"rm"`
	RO          flexBool    `json:"ro"`
	FSType      *string     `json:"fstype"`
	Label       *string     `json:"label"`
	UUID        *string     `json:"uuid"`
	PTType      *string     `json:"pttype"`
	Mountpoint  *string     `json:"mountpoint"`
	Mountpoints []*string   `json:"mountpoints"`
	Children    []lsblkDev  `json:"children"`
}

// flexBool reads lsblk booleans, which are "0"/"1" strings in util-linux < 2.33 and JSON
// booleans after.
type flexBool bool

func (b *flexBool) UnmarshalJSON(d []byte) error {
	s := strings.Trim(string(d), `"`)
	*b = flexBool(s == "1" || s == "true")
	return nil
}

func str(p *string) string {
	if p == nil {
		return ""
	}
	return strings.TrimSpace(*p)
}

func (d lsblkDev) mounts() []string {
	var out []string
	for _, m := range d.Mountpoints {
		if s := str(m); s != "" {
			out = append(out, s)
		}
	}
	if len(out) == 0 && str(d.Mountpoint) != "" {
		out = append(out, str(d.Mountpoint))
	}
	return out
}

// lsblk columns; MOUNTPOINTS needs util-linux 2.37, older systems get MOUNTPOINT.
const lsblkCols = "NAME,PATH,TYPE,SIZE,MODEL,SERIAL,VENDOR,TRAN,ROTA,RM,RO,FSTYPE,LABEL,UUID,PTTYPE,MOUNTPOINT"

// ListDisks returns every whole disk with its state.
func ListDisks(ctx context.Context, r sysrun.Runner) ([]Disk, error) {
	out, err := sysrun.Run(ctx, r, "lsblk", "-J", "-b", "-o", lsblkCols+",MOUNTPOINTS")
	if err == nil {
		return parseLsblk([]byte(out), byIDLinks(), swapDevices())
	}
	if out, err = sysrun.Run(ctx, r, "lsblk", "-J", "-b", "-o", lsblkCols); err == nil {
		return parseLsblk([]byte(out), byIDLinks(), swapDevices())
	}
	// util-linux before 2.33 (RHEL 8 family) has no PATH and PTTYPE columns: the path is
	// /dev/NAME, and a partition table with no partitions is asked of blkid, so such a disk is
	// still not offered as free.
	out, err = sysrun.Run(ctx, r, "lsblk", "-J", "-b", "-o", lsblkColsOld)
	if err != nil {
		return nil, err
	}
	disks, err := parseLsblk([]byte(out), byIDLinks(), swapDevices())
	if err != nil {
		return nil, err
	}
	for i, d := range disks {
		if d.State != DiskFree {
			continue
		}
		pt, _ := sysrun.Run(ctx, r, "blkid", "-p", "-o", "value", "-s", "PTTYPE", d.Path)
		if pt = strings.TrimSpace(pt); pt != "" {
			disks[i].State, disks[i].Reason = DiskData, "has a partition table"
			disks[i].Usage = append(disks[i].Usage, pt+" partition table")
		}
	}
	return disks, nil
}

// lsblkColsOld are the columns util-linux 2.32 knows (AlmaLinux and Rocky 8).
const lsblkColsOld = "NAME,TYPE,SIZE,MODEL,SERIAL,VENDOR,TRAN,ROTA,RM,RO,FSTYPE,LABEL,UUID,MOUNTPOINT"

func parseLsblk(b []byte, byID map[string]string, swaps map[string]bool) ([]Disk, error) {
	var doc struct {
		Blockdevices []lsblkDev `json:"blockdevices"`
	}
	if err := json.Unmarshal(b, &doc); err != nil {
		return nil, fmt.Errorf("lsblk output: %w", err)
	}
	var disks []Disk
	for _, d := range doc.Blockdevices {
		if d.Type != "disk" {
			continue // loop devices, ROM drives, zram
		}
		if strings.HasPrefix(d.Name, "zram") || strings.HasPrefix(d.Name, "loop") {
			continue
		}
		size, _ := d.Size.Int64()
		disk := Disk{Name: d.Name, Path: d.Path, ByID: byID[d.Name], Size: size, Model: str(d.Model), Serial: str(d.Serial),
			Vendor: str(d.Vendor), Transport: str(d.Tran), Rotational: bool(d.Rota), Removable: bool(d.RM), ReadOnly: bool(d.RO)}
		if disk.Path == "" {
			disk.Path = "/dev/" + d.Name
		}
		disk.Kind = kindOf(disk)
		classify(&disk, d, swaps)
		disks = append(disks, disk)
	}
	sort.Slice(disks, func(i, j int) bool { return disks[i].Name < disks[j].Name })
	return disks, nil
}

func kindOf(d Disk) string {
	switch {
	case d.Transport == "nvme" || strings.HasPrefix(d.Name, "nvme"):
		return "nvme"
	case d.Transport == "usb":
		return "usb"
	case strings.HasPrefix(d.Name, "vd") || strings.HasPrefix(d.Name, "xvd") || d.Transport == "virtio":
		return "virtual"
	case d.Rotational:
		return "hdd"
	}
	return "ssd"
}

// memberTypes are signatures that mean "this belongs to a pool or array".
var memberTypes = map[string]string{
	"zfs_member":        "ZFS pool member",
	"linux_raid_member": "Linux RAID member",
	"LVM2_member":       "LVM physical volume",
	"crypto_LUKS":       "encrypted (LUKS) volume",
	"bcache":            "bcache device",
	"ceph_bluestore":    "Ceph OSD",
}

var systemMounts = map[string]bool{"/": true, "/boot": true, "/boot/efi": true, "/efi": true, "/usr": true, "/var": true, "/home": true, "[SWAP]": true}

func classify(disk *Disk, d lsblkDev, swaps map[string]bool) {
	disk.State = DiskFree
	var walk func(n lsblkDev, depth int)
	worst := func(s DiskState, why string) {
		rank := map[DiskState]int{DiskFree: 0, DiskData: 1, DiskMember: 2, DiskInUse: 3}
		if rank[s] > rank[disk.State] {
			disk.State, disk.Reason = s, why
		}
	}
	walk = func(n lsblkDev, depth int) {
		fs := str(n.FSType)
		mounts := n.mounts()
		if depth == 1 && n.Type == "part" {
			sz, _ := n.Size.Int64()
			disk.Parts = append(disk.Parts, Partition{Name: n.Name, Path: n.Path, Size: sz, FSType: fs, Label: str(n.Label), UUID: str(n.UUID), Mountpoints: mounts})
		}
		for _, m := range mounts {
			disk.Usage = append(disk.Usage, "mounted at "+m)
			if systemMounts[m] {
				worst(DiskInUse, "holds the running system ("+m+")")
			} else {
				worst(DiskInUse, "mounted at "+m)
			}
		}
		if swaps[n.Path] || fs == "swap" {
			if swaps[n.Path] {
				worst(DiskInUse, "used as swap")
			}
		}
		if why, ok := memberTypes[fs]; ok {
			label := why
			if l := str(n.Label); l != "" {
				label += " (" + l + ")"
			}
			disk.Usage = append(disk.Usage, label)
			worst(DiskMember, label)
		} else if fs != "" {
			disk.Usage = append(disk.Usage, fs+" file system")
			worst(DiskData, "has a "+fs+" file system")
		}
		if n.Type == "raid1" || strings.HasPrefix(n.Type, "raid") || n.Type == "lvm" || n.Type == "crypt" || n.Type == "md" {
			worst(DiskMember, "part of "+n.Type+" device "+n.Name)
		}
		for _, c := range n.Children {
			walk(c, depth+1)
		}
	}
	walk(d, 0)
	if disk.State == DiskFree && (str(d.PTType) != "" || len(d.Children) > 0) {
		disk.State, disk.Reason = DiskData, "has a partition table"
		if pt := str(d.PTType); pt != "" {
			disk.Usage = append(disk.Usage, pt+" partition table")
		}
	}
	if disk.ReadOnly {
		worst(DiskInUse, "read-only device")
	}
}

// byIDLinks maps kernel names to the most stable /dev/disk/by-id link: wwn- first (unique per
// device), then the bus-model-serial names; never the partition links.
func byIDLinks() map[string]string {
	out := map[string]string{}
	entries, err := os.ReadDir("/dev/disk/by-id")
	if err != nil {
		return out
	}
	rank := func(n string) int {
		switch {
		case strings.HasPrefix(n, "wwn-"):
			return 0
		case strings.HasPrefix(n, "nvme-eui.") || strings.HasPrefix(n, "nvme-nvme."):
			return 3
		case strings.HasPrefix(n, "nvme-"), strings.HasPrefix(n, "ata-"), strings.HasPrefix(n, "scsi-"), strings.HasPrefix(n, "virtio-"):
			return 1
		}
		return 2
	}
	best := map[string]int{}
	for _, e := range entries {
		n := e.Name()
		if strings.Contains(n, "-part") {
			continue
		}
		target, err := filepath.EvalSymlinks(filepath.Join("/dev/disk/by-id", n))
		if err != nil {
			continue
		}
		k := filepath.Base(target)
		if r, ok := best[k]; !ok || rank(n) < r {
			best[k] = rank(n)
			out[k] = filepath.Join("/dev/disk/by-id", n)
		}
	}
	return out
}

func swapDevices() map[string]bool {
	out := map[string]bool{}
	b, err := os.ReadFile("/proc/swaps")
	if err != nil {
		return out
	}
	for i, l := range strings.Split(string(b), "\n") {
		if f := strings.Fields(l); i > 0 && len(f) > 0 {
			out[f[0]] = true
		}
	}
	return out
}

// CheckDisksUsable re-reads the disks and refuses any that is in use, a member, or has data
// not confirmed for erasing. It returns the disks in the order requested.
func CheckDisksUsable(ctx context.Context, r sysrun.Runner, names []string, eraseConfirm []string) ([]Disk, error) {
	if len(names) == 0 {
		return nil, fmt.Errorf("no disks chosen")
	}
	all, err := ListDisks(ctx, r)
	if err != nil {
		return nil, err
	}
	byName := map[string]Disk{}
	for _, d := range all {
		byName[d.Name] = d
	}
	confirmed := map[string]bool{}
	for _, c := range eraseConfirm {
		confirmed[c] = true
	}
	seen := map[string]bool{}
	var out []Disk
	for _, n := range names {
		n = strings.TrimPrefix(n, "/dev/")
		if seen[n] {
			return nil, fmt.Errorf("disk %s was chosen twice", n)
		}
		seen[n] = true
		d, ok := byName[n]
		if !ok {
			return nil, fmt.Errorf("there is no disk %s", n)
		}
		switch d.State {
		case DiskInUse, DiskMember:
			return nil, fmt.Errorf("disk %s cannot be used: %s", n, d.Reason)
		case DiskData:
			if !confirmed[n] {
				return nil, fmt.Errorf("disk %s %s; confirm that everything on it may be erased", n, d.Reason)
			}
		}
		out = append(out, d)
	}
	return out, nil
}

// DevPath is the path a pool should use for a disk: the stable by-id link when there is one.
func (d Disk) DevPath() string {
	if d.ByID != "" {
		return d.ByID
	}
	return d.Path
}
