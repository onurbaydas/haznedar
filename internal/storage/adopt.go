package storage

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/onurbaydas/haznedar/internal/engine"
	"github.com/onurbaydas/haznedar/internal/platform"
	"github.com/onurbaydas/haznedar/internal/sysrun"
)

// Found is a pool or file system on this server that Haznedar does not manage yet.
type Found struct {
	Kind       string   `json:"kind"`                 // zfs, mdraid, btrfs, filesystem
	ID         string   `json:"id"`                   // pool name, array UUID, file system UUID
	Label      string   `json:"label,omitempty"`      // name shown to people
	Devices    []string `json:"devices,omitempty"`    // disks / partitions it is on
	FS         string   `json:"fs,omitempty"`         // ext4, xfs, btrfs …
	Mountpoint string   `json:"mountpoint,omitempty"` // where it is mounted now ("" = not mounted)
	Imported   bool     `json:"imported"`             // ZFS imported / array assembled already
	State      string   `json:"state,omitempty"`      // ONLINE, DEGRADED … (ZFS import list)
	Encrypted  bool     `json:"encrypted,omitempty"`
	Size       int64    `json:"size,omitempty"`
	Note       string   `json:"note,omitempty"` // why it cannot be adopted, or what to know first
	Usable     bool     `json:"usable"`
}

// AdoptRequest takes a found pool under management.
type AdoptRequest struct {
	Kind string `json:"kind"`
	ID   string `json:"id"`
	Name string `json:"name"` // the Haznedar pool name; defaults to the label
	// Force imports a ZFS pool that was last used by another system. Only safe when that
	// system no longer uses the disks (a moved disk, a reinstalled server).
	Force      bool   `json:"force,omitempty"`
	Passphrase string `json:"passphrase,omitempty"` // an encrypted ZFS pool's passphrase
}

// systemish are mount points that are the running system's: never adopted.
func systemish(m string) bool {
	if systemMounts[m] {
		return true
	}
	for _, p := range []string{"/boot", "/usr", "/var", "/etc", "/opt", "/root", "/home", "/snap", "/nix"} {
		if m == p || strings.HasPrefix(m, p+"/") {
			return true
		}
	}
	return false
}

// FindAdoptable lists ZFS pools, Linux RAID arrays, Btrfs file systems and plain file systems
// that could be taken under management. managed lists what Haznedar already has: pool names,
// md UUIDs and file system UUIDs.
func FindAdoptable(ctx context.Context, r sysrun.Runner, managed map[string]bool) []Found {
	var out []Found
	if r.LookPath("zpool") {
		out = append(out, findZFS(ctx, r, managed)...)
	}
	blk := lsblkAll(ctx, r)
	if r.LookPath("mdadm") {
		out = append(out, findMD(ctx, r, blk, managed)...)
	}
	out = append(out, findFS(blk, managed)...)
	return out
}

func findZFS(ctx context.Context, r sysrun.Runner, managed map[string]bool) []Found {
	var out []Found
	if l, err := sysrun.Run(ctx, r, "zpool", "list", "-H", "-o", "name,health,size"); err == nil {
		for _, line := range strings.Split(strings.TrimSpace(l), "\n") {
			f := strings.Fields(line)
			if len(f) < 3 || managed["zfs:"+f[0]] {
				continue
			}
			fd := Found{Kind: TypeZFS, ID: f[0], Label: f[0], Imported: true, State: f[1], Usable: true}
			if m, err := sysrun.Run(ctx, r, "zfs", "get", "-H", "-o", "value", "mountpoint", f[0]); err == nil {
				fd.Mountpoint = strings.TrimSpace(m)
				if fd.Mountpoint == "none" || fd.Mountpoint == "legacy" || fd.Mountpoint == "-" {
					fd.Mountpoint = ""
				}
			}
			if systemish(fd.Mountpoint) || fd.Mountpoint == "/" {
				fd.Usable, fd.Note = false, "holds the running system"
			}
			if root, _ := sysrun.Run(ctx, r, "findmnt", "-no", "SOURCE", "/"); strings.HasPrefix(strings.TrimSpace(root), f[0]+"/") {
				fd.Usable, fd.Note = false, "holds the running system"
			}
			out = append(out, fd)
		}
	}
	// Pools on the disks that are not imported (moved from another server, or exported).
	if l, err := sysrun.Run(ctx, r, "zpool", "import"); err == nil {
		out = append(out, parseZpoolImport(l, managed)...)
	}
	return out
}

// parseZpoolImport reads the list `zpool import` prints: "pool: x", "state: …", "status: …".
func parseZpoolImport(l string, managed map[string]bool) []Found {
	var out []Found
	var cur *Found
	inConfig := false
	for _, line := range strings.Split(l, "\n") {
		t := strings.TrimSpace(line)
		switch {
		case strings.HasPrefix(t, "pool:"):
			if cur != nil {
				out = append(out, *cur)
			}
			n := strings.TrimSpace(strings.TrimPrefix(t, "pool:"))
			cur = &Found{Kind: TypeZFS, ID: n, Label: n, Usable: !managed["zfs:"+n]}
			inConfig = false
		case cur == nil:
		case strings.HasPrefix(t, "id:"):
		case strings.HasPrefix(t, "state:"):
			cur.State = strings.TrimSpace(strings.TrimPrefix(t, "state:"))
			if cur.State != "ONLINE" && cur.State != "DEGRADED" {
				cur.Usable, cur.Note = false, "the pool is "+cur.State+": some of its disks are missing"
			}
		case strings.HasPrefix(t, "status:"):
			s := strings.TrimSpace(strings.TrimPrefix(t, "status:"))
			if strings.Contains(s, "last accessed by another system") {
				cur.Note = "last used by another system: import it only when that system no longer uses these disks"
			}
		case strings.HasPrefix(t, "config:"):
			inConfig = true
		case inConfig && strings.HasPrefix(t, "/") || inConfig && (strings.HasPrefix(t, "sd") || strings.HasPrefix(t, "vd") || strings.HasPrefix(t, "nvme") || strings.HasPrefix(t, "wwn-") || strings.HasPrefix(t, "ata-") || strings.HasPrefix(t, "virtio-")):
			cur.Devices = append(cur.Devices, strings.Fields(t)[0])
		}
	}
	if cur != nil {
		out = append(out, *cur)
	}
	return out
}

type blkNode struct {
	Name       string    `json:"name"`
	Type       string    `json:"type"`
	FSType     *string   `json:"fstype"`
	Label      *string   `json:"label"`
	UUID       *string   `json:"uuid"`
	Size       flexInt   `json:"size"`
	Mounts     []*string `json:"mountpoints"`
	Mountpoint *string   `json:"mountpoint"`
	Children   []blkNode `json:"children"`
}

type flexInt int64

func (f *flexInt) UnmarshalJSON(b []byte) error {
	var n json.Number
	if err := json.Unmarshal(b, &n); err != nil {
		var s string
		if err2 := json.Unmarshal(b, &s); err2 != nil {
			return nil
		}
		n = json.Number(s)
	}
	v, _ := n.Int64()
	*f = flexInt(v)
	return nil
}

func (n blkNode) mounted() string {
	for _, m := range n.Mounts {
		if m != nil && *m != "" {
			return *m
		}
	}
	return str(n.Mountpoint)
}

func lsblkAll(ctx context.Context, r sysrun.Runner) []blkNode {
	out, err := sysrun.Run(ctx, r, "lsblk", "-J", "-b", "-p", "-o", "NAME,TYPE,FSTYPE,LABEL,UUID,SIZE,MOUNTPOINTS")
	if err != nil {
		out, err = sysrun.Run(ctx, r, "lsblk", "-J", "-b", "-p", "-o", "NAME,TYPE,FSTYPE,LABEL,UUID,SIZE,MOUNTPOINT")
		if err != nil {
			return nil
		}
	}
	var doc struct {
		Blockdevices []blkNode `json:"blockdevices"`
	}
	_ = json.Unmarshal([]byte(out), &doc)
	probeMissing(ctx, r, doc.Blockdevices)
	return doc.Blockdevices
}

// probeMissing fills in the file system of devices lsblk shows without one. lsblk reads what
// udev recorded, and udev does not always see a file system made on a disk that was plugged
// in while the system ran (found in the lab: a Btrfs on a new disk was not offered for
// adoption). blkid -p reads the device itself; it changes nothing.
func probeMissing(ctx context.Context, r sysrun.Runner, nodes []blkNode) {
	for i := range nodes {
		n := &nodes[i]
		probeMissing(ctx, r, n.Children)
		if str(n.FSType) != "" || len(n.Children) > 0 || (n.Type != "disk" && n.Type != "part") {
			continue
		}
		out, err := sysrun.Run(ctx, r, "blkid", "-p", "-o", "export", n.Name)
		if err != nil {
			continue
		}
		v := map[string]string{}
		for _, l := range strings.Split(out, "\n") {
			if k, val, ok := strings.Cut(strings.TrimSpace(l), "="); ok {
				v[k] = val
			}
		}
		if v["TYPE"] == "" || v["USAGE"] != "filesystem" {
			continue
		}
		t, u, lb := v["TYPE"], v["UUID"], v["LABEL"]
		n.FSType, n.UUID = &t, &u
		if lb != "" {
			n.Label = &lb
		}
	}
}

// flatten lists every node with the disk it lies on.
func flatten(nodes []blkNode) []struct {
	n    blkNode
	disk string
} {
	var out []struct {
		n    blkNode
		disk string
	}
	var walk func(n blkNode, disk string)
	walk = func(n blkNode, disk string) {
		if n.Type == "disk" {
			disk = n.Name
		}
		out = append(out, struct {
			n    blkNode
			disk string
		}{n, disk})
		for _, c := range n.Children {
			walk(c, disk)
		}
	}
	for _, n := range nodes {
		walk(n, "")
	}
	return out
}

func findMD(ctx context.Context, r sysrun.Runner, blk []blkNode, managed map[string]bool) []Found {
	var out []Found
	seen := map[string]bool{}
	for _, x := range flatten(blk) {
		n := x.n
		if !strings.HasPrefix(n.Type, "raid") || seen[n.Name] {
			continue
		}
		seen[n.Name] = true
		exp, err := sysrun.Run(ctx, r, "mdadm", "--detail", "--export", n.Name)
		if err != nil {
			continue
		}
		uuid := exportValue(exp, "MD_UUID")
		if uuid == "" || managed["md:"+uuid] {
			continue
		}
		name := exportValue(exp, "MD_DEVNAME")
		if name == "" {
			name = filepath.Base(n.Name)
		}
		fd := Found{Kind: TypeMD, ID: uuid, Label: name, Imported: true, FS: str(n.FSType), Mountpoint: n.mounted(), Size: int64(n.Size), Usable: true}
		for _, y := range flatten(blk) {
			if y.n.Type == "part" || y.n.Type == "disk" {
				for _, c := range y.n.Children {
					if c.Name == n.Name {
						fd.Devices = append(fd.Devices, y.n.Name)
					}
				}
			}
		}
		switch {
		case fd.FS == "crypto_LUKS":
			fd.Encrypted, fd.Usable, fd.Note = true, false, "encrypted with LUKS: unlock and mount it yourself, then adopt the mounted file system"
		case fd.FS == "" || memberTypes[fd.FS] != "":
			fd.Usable, fd.Note = false, "has no file system Haznedar can mount ("+orNone(fd.FS)+")"
		case fd.FS == "swap":
			fd.Usable, fd.Note = false, "swap"
		case systemish(fd.Mountpoint):
			fd.Usable, fd.Note = false, "holds the running system ("+fd.Mountpoint+")"
		}
		for _, c := range n.Children {
			if c.mounted() != "" && systemish(c.mounted()) {
				fd.Usable, fd.Note = false, "holds the running system"
			}
		}
		out = append(out, fd)
	}
	return out
}

func orNone(s string) string {
	if s == "" {
		return "none"
	}
	return s
}

// findFS finds Btrfs file systems (one entry per file system, however many disks) and plain
// ext4/XFS file systems on partitions or whole disks.
func findFS(blk []blkNode, managed map[string]bool) []Found {
	var out []Found
	byUUID := map[string]int{}
	for _, x := range flatten(blk) {
		n := x.n
		fs, uuid := str(n.FSType), str(n.UUID)
		if uuid == "" || (n.Type != "part" && n.Type != "disk" && n.Type != "crypt") {
			continue
		}
		if fs != "btrfs" && fs != "ext4" && fs != "xfs" {
			continue
		}
		if managed["fs:"+uuid] {
			continue
		}
		dev := n.Name
		if i, ok := byUUID[uuid]; ok && fs == "btrfs" {
			out[i].Devices = append(out[i].Devices, dev)
			if m := n.mounted(); m != "" && out[i].Mountpoint == "" {
				out[i].Mountpoint = m
			}
			continue
		}
		kind := "filesystem"
		if fs == "btrfs" {
			kind = TypeBtrfs
		}
		fd := Found{Kind: kind, ID: uuid, Label: str(n.Label), Devices: []string{dev}, FS: fs, Mountpoint: n.mounted(), Size: int64(n.Size), Usable: true}
		if fd.Label == "" {
			fd.Label = filepath.Base(dev)
		}
		if systemish(fd.Mountpoint) {
			fd.Usable, fd.Note = false, "holds the running system ("+fd.Mountpoint+")"
		}
		if n.Type == "crypt" {
			fd.Encrypted = true
			fd.Note = "on an unlocked encrypted device: it must be unlocked at boot by the system for the pool to come back"
		}
		byUUID[uuid] = len(out)
		out = append(out, fd)
	}
	// Btrfs subvolumes of the system file system share its UUID; one system mount marks all.
	for i := range out {
		if out[i].Kind == TypeBtrfs {
			for _, x := range flatten(blk) {
				if str(x.n.UUID) == out[i].ID && systemish(x.n.mounted()) {
					out[i].Usable, out[i].Note = false, "holds the running system"
				}
			}
		}
	}
	return out
}

// AdoptPlan takes found pool f under management as pool *out. Nothing on the disks is
// changed: a ZFS pool is imported (and exported again when Haznedar lets it go), an array or
// file system that is not mounted is mounted under MountRoot with a mount unit of its own.
func AdoptPlan(h *platform.Host, f Found, req AdoptRequest, out *Pool) engine.Plan {
	name := req.Name
	*out = Pool{Name: name, Type: f.Kind, Adopted: true, Created: time.Now().UTC(), FS: f.FS, Mountpoint: f.Mountpoint}
	if f.Kind == "filesystem" {
		out.Type, out.Layout = TypeSingle, "single"
	}
	pl := engine.Plan{Title: "Adopt " + f.Label + " as pool " + name, Owner: out.Owner()}
	add := func(title, detail string, do func(context.Context, *engine.Tx) error) {
		pl.Steps = append(pl.Steps, engine.Step{Title: title, Detail: detail, Do: do})
	}
	add("Install the storage tools", "packages for "+out.Type, func(ctx context.Context, tx *engine.Tx) error {
		pk := []platform.Pkg{}
		switch out.Type {
		case TypeZFS, TypeMD, TypeBtrfs:
			pk = append(pk, PkgFor(out.Type))
		}
		if f.FS != "" && f.FS != "btrfs" {
			pk = append(pk, fsPkg(f.FS))
		} else if f.FS == "btrfs" {
			pk = append(pk, platform.PkgBtrfs)
		}
		if len(pk) == 0 {
			return nil
		}
		return tx.NeedPackages(ctx, pk...)
	})
	switch f.Kind {
	case TypeZFS:
		add("Import the ZFS pool", "zpool import "+f.ID+" (export again when Haznedar lets it go)", func(ctx context.Context, tx *engine.Tx) error {
			for _, file := range []string{"/etc/hostid", "/etc/zfs/zpool.cache"} {
				if err := tx.WillCreate(file); err != nil {
					return err
				}
			}
			if !f.Imported {
				argv := []string{"zpool", "import"}
				if req.Force {
					argv = append(argv, "-f")
				}
				argv = append(argv, f.ID)
				if err := tx.Exec(ctx, "import ZFS pool "+f.ID, argv, []string{"zpool", "export", f.ID}, false); err != nil {
					return fmt.Errorf("%w (a pool last used by another system needs \"import anyway\")", err)
				}
			}
			if ks, _ := tx.Run(ctx, "zfs", "get", "-H", "-o", "value", "keystatus", f.ID); strings.TrimSpace(ks) == "unavailable" {
				if req.Passphrase == "" {
					return fmt.Errorf("pool %s is encrypted: enter its passphrase", f.ID)
				}
				if _, err := tx.RunCmd(ctx, sysrun.Cmd{Argv: []string{"zfs", "load-key", f.ID}, Stdin: []byte(req.Passphrase + "\n"), Secret: true}); err != nil {
					return fmt.Errorf("the passphrase does not unlock pool %s", f.ID)
				}
				_, _ = tx.Run(ctx, "zfs", "mount", "-a")
				out.Encrypted = true
			}
			m, _ := tx.Run(ctx, "zfs", "get", "-H", "-o", "value", "mountpoint", f.ID)
			if mp := strings.TrimSpace(m); strings.HasPrefix(mp, "/") {
				out.Mountpoint = mp
			}
			out.Device = f.ID
			return nil
		})
	case TypeMD:
		add("Mount the array's file system", "a mount unit under "+MountRoot+" (unless it is mounted already)", func(ctx context.Context, tx *engine.Tx) error {
			out.Array = mdPathByUUID(ctx, tx, f.ID)
			out.Device = out.Array
			if out.Mountpoint == "" {
				out.Mountpoint = MountRoot + "/" + name
				return mountPool(ctx, tx, out)
			}
			return nil
		})
	case TypeBtrfs, "filesystem":
		add("Mount the file system", "a mount unit under "+MountRoot+" (unless it is mounted already)", func(ctx context.Context, tx *engine.Tx) error {
			out.Device = "UUID=" + f.ID
			if f.Kind == TypeBtrfs {
				_, _ = tx.Run(ctx, "btrfs", "device", "scan")
			}
			if out.Mountpoint == "" {
				out.Mountpoint = MountRoot + "/" + name
				return mountPool(ctx, tx, out)
			}
			return nil
		})
	}
	add("Read the pool's layout", "which disks it is on and how", func(ctx context.Context, tx *engine.Tx) error {
		r := tx.Host().Runner
		byID := byIDLinks()
		stable := func(dev string) string {
			base := filepath.Base(dev)
			if real, err := filepath.EvalSymlinks(dev); err == nil {
				base = filepath.Base(real)
			}
			// A partition belongs to its disk for the inventory.
			if ds, err := ListDisks(ctx, r); err == nil {
				for _, d := range ds {
					for _, p := range d.Parts {
						if p.Name == base || p.Path == dev {
							return d.DevPath()
						}
					}
					if d.Name == base {
						return d.DevPath()
					}
				}
			}
			if l, ok := byID[base]; ok {
				return l
			}
			return dev
		}
		st := Status(ctx, r, *out)
		for _, m := range st.Members {
			out.Disks = appendUnique(out.Disks, stable(m.Path))
		}
		if len(out.Disks) == 0 {
			for _, d := range f.Devices {
				out.Disks = appendUnique(out.Disks, stable(d))
			}
		}
		out.Layout = adoptedLayout(ctx, r, *out, st)
		return nil
	})
	add("Check the pool", "it is online and its mount point is writable", func(ctx context.Context, tx *engine.Tx) error {
		if out.Mountpoint == "" {
			return nil
		}
		if _, err := os.Stat(tx.Path(out.Mountpoint)); err != nil {
			return fmt.Errorf("%s is not there", out.Mountpoint)
		}
		if _, err := tx.Run(ctx, "findmnt", "-n", out.Mountpoint); err != nil {
			return fmt.Errorf("%s is not mounted", out.Mountpoint)
		}
		return nil
	})
	return pl
}

func adoptedLayout(ctx context.Context, r sysrun.Runner, p Pool, st PoolStatus) string {
	switch p.Type {
	case TypeZFS:
		for _, m := range st.Members {
			if m.Class == "data" {
				if m.Group != "" {
					g := m.Group
					if i := strings.LastIndex(g, "-"); i > 0 {
						g = g[:i]
					}
					return g
				}
			}
		}
		return "stripe"
	case TypeMD:
		exp, _ := sysrun.Run(ctx, r, "mdadm", "--detail", "--export", MDDevice(p))
		return exportValue(exp, "MD_LEVEL")
	case TypeBtrfs:
		out, _ := sysrun.Run(ctx, r, "btrfs", "filesystem", "df", p.Mountpoint)
		for _, l := range strings.Split(out, "\n") {
			if strings.HasPrefix(l, "Data, ") {
				prof := strings.ToLower(strings.TrimSuffix(strings.Fields(strings.TrimPrefix(l, "Data, "))[0], ":"))
				return prof
			}
		}
		return "single"
	}
	return "single"
}

// mdPathByUUID is the array's stable name: udev's /dev/disk/by-id/md-uuid-… link, or where
// there is no udev (mdev on Alpine) the /dev/md/<name> that mdadm reports for that UUID.
func mdPathByUUID(ctx context.Context, tx *engine.Tx, uuid string) string {
	byID := "/dev/disk/by-id/md-uuid-" + uuid
	if _, err := os.Stat(tx.Path(byID)); err == nil {
		return byID
	}
	out, err := tx.Run(ctx, "mdadm", "--detail", "--scan")
	if err != nil {
		return byID
	}
	for _, l := range strings.Split(out, "\n") {
		f := strings.Fields(l)
		if len(f) >= 2 && f[0] == "ARRAY" && slices.Contains(f[2:], "UUID="+uuid) {
			return f[1]
		}
	}
	return byID
}
