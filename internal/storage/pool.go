package storage

import (
	"fmt"
	"regexp"
	"strings"
	"time"
)

// Pool types.
const (
	TypeZFS    = "zfs"
	TypeMD     = "mdraid" // Linux software RAID (mdadm) with a file system on top
	TypeBtrfs  = "btrfs"
	TypeLVM    = "lvm" // volume group with a thin pool: volumes for iSCSI and file systems
	TypeSingle = "single"
)

// Pool is a storage pool Haznedar manages (created or adopted).
type Pool struct {
	Name       string    `json:"name"`
	Type       string    `json:"type"`
	Layout     string    `json:"layout"`
	Disks      []string  `json:"disks"`        // stable device paths
	FS         string    `json:"fs,omitempty"` // ext4, xfs, btrfs (mdraid, single); "" for zfs/lvm
	Mountpoint string    `json:"mountpoint,omitempty"`
	Device     string    `json:"device,omitempty"` // what is mounted: /dev/md/x, /dev/mapper/hz-x, UUID=…
	Array      string    `json:"array,omitempty"`  // mdraid: /dev/disk/by-id/md-uuid-… (stable across renames)
	Encrypted  bool      `json:"encrypted"`
	AutoUnlock bool      `json:"autoUnlock"`        // key stored on the server: unlocks at boot
	Mappers    []string  `json:"mappers,omitempty"` // LUKS mapper names, in disk order
	Created    time.Time `json:"created"`
	Adopted    bool      `json:"adopted,omitempty"` // existed before Haznedar: never destroyed by it
	// Roles of disks that are not plain data disks: spare, cache, log, special.
	Roles map[string]string `json:"roles,omitempty"`
	// Replacing maps an old member to the disk taking its place while the copy runs.
	Replacing map[string]string `json:"replacing,omitempty"`
	// Quotas: user and group quotas are on (ext4/XFS pools; ZFS always has them per share).
	Quotas bool `json:"quotas,omitempty"`
}

func (p Pool) Key() string { return p.Name }

// Owner is the ledger owner of a pool's records.
func (p Pool) Owner() string { return "pool:" + p.Name }

// PoolRequest is what the "new pool" flow asks for. The simple UI only fills Disks (and maybe
// Name); Recommend completes the rest.
type PoolRequest struct {
	Name         string   `json:"name"`
	Type         string   `json:"type"`
	Layout       string   `json:"layout"`
	Disks        []string `json:"disks"`
	EraseConfirm []string `json:"eraseConfirm,omitempty"`
	FS           string   `json:"fs,omitempty"`
	Encrypt      bool     `json:"encrypt"`
	Passphrase   string   `json:"passphrase,omitempty"`
	AutoUnlock   bool     `json:"autoUnlock"`
	Mountpoint   string   `json:"mountpoint,omitempty"`
	// ZFS tuning for experts; sensible defaults otherwise.
	Ashift      int    `json:"ashift,omitempty"`
	Compression string `json:"compression,omitempty"` // lz4 (default), zstd, off
}

// MountRoot is where Haznedar mounts pools unless told otherwise. A directory of its own,
// so it never collides with anything the admin keeps in /srv or /mnt.
const MountRoot = "/srv/haznedar"

var poolNameRE = regexp.MustCompile(`^[a-z][a-z0-9_]{0,23}$`)

// minDisks per type and layout.
var minDisks = map[string]map[string]int{
	TypeZFS:    {"stripe": 1, "mirror": 2, "raidz1": 3, "raidz2": 4, "raidz3": 5},
	TypeMD:     {"raid0": 2, "raid1": 2, "raid5": 3, "raid6": 4, "raid10": 4},
	TypeBtrfs:  {"single": 1, "raid0": 2, "raid1": 2, "raid1c3": 3, "raid10": 4, "raid5": 3, "raid6": 4},
	TypeLVM:    {"linear": 1},
	TypeSingle: {"single": 1},
}

// Layouts returns the layouts of type t with their minimum disk counts.
func Layouts(t string) map[string]int { return minDisks[t] }

// Validate checks a completed request.
func (r *PoolRequest) Validate(existing []string) error {
	if !poolNameRE.MatchString(r.Name) {
		return fmt.Errorf("pool name %q: use 1-24 lower-case letters, digits and _, starting with a letter", r.Name)
	}
	for _, reserved := range []string{"mirror", "raidz", "raidz1", "raidz2", "raidz3", "spare", "log", "cache", "special", "dedup", "draid"} {
		if r.Name == reserved {
			return fmt.Errorf("%q is a reserved word; choose another name", r.Name)
		}
	}
	for _, e := range existing {
		if e == r.Name {
			return fmt.Errorf("a pool named %s already exists", r.Name)
		}
	}
	layouts, ok := minDisks[r.Type]
	if !ok {
		return fmt.Errorf("unknown pool type %q", r.Type)
	}
	min, ok := layouts[r.Layout]
	if !ok {
		return fmt.Errorf("%s has no layout %q", r.Type, r.Layout)
	}
	if len(r.Disks) < min {
		return fmt.Errorf("%s %s needs at least %d disks, %d chosen", r.Type, r.Layout, min, len(r.Disks))
	}
	if r.Type == TypeSingle && len(r.Disks) != 1 {
		return fmt.Errorf("a single-disk pool takes exactly one disk")
	}
	if r.Type == TypeMD && r.Layout == "raid10" && len(r.Disks)%2 != 0 {
		return fmt.Errorf("RAID 10 needs an even number of disks")
	}
	switch r.Type {
	case TypeMD, TypeSingle:
		if r.FS == "" {
			r.FS = "ext4"
		}
		if r.FS != "ext4" && r.FS != "xfs" && r.FS != "btrfs" {
			return fmt.Errorf("file system %q: choose ext4, xfs or btrfs", r.FS)
		}
	default:
		r.FS = ""
	}
	if r.Encrypt {
		if len(r.Passphrase) < 12 {
			return fmt.Errorf("the encryption passphrase must have at least 12 characters")
		}
		if strings.ContainsAny(r.Passphrase, "\n\r\x00") {
			return fmt.Errorf("the passphrase cannot contain line breaks")
		}
	}
	if r.Mountpoint == "" {
		r.Mountpoint = MountRoot + "/" + r.Name
	}
	if !strings.HasPrefix(r.Mountpoint, "/") || strings.Contains(r.Mountpoint, "..") || strings.ContainsAny(r.Mountpoint, " \t\n\\") {
		return fmt.Errorf("mount point %q must be an absolute path without spaces", r.Mountpoint)
	}
	for _, sys := range []string{"/", "/boot", "/etc", "/usr", "/var", "/home", "/root", "/bin", "/sbin", "/lib", "/lib64", "/proc", "/sys", "/dev", "/run", "/tmp"} {
		if strings.TrimRight(r.Mountpoint, "/") == sys || r.Mountpoint == sys+"/" {
			return fmt.Errorf("%s is a system directory and cannot be a mount point", sys)
		}
	}
	switch r.Compression {
	case "", "lz4", "zstd", "off":
	default:
		return fmt.Errorf("compression %q: choose lz4, zstd or off", r.Compression)
	}
	if r.Ashift != 0 && (r.Ashift < 9 || r.Ashift > 16) {
		return fmt.Errorf("ashift must be between 9 and 16")
	}
	return nil
}

// Capabilities says which pool types this host can create (decided by the platform layer).
type Capabilities struct {
	ZFS   bool `json:"zfs"`
	Btrfs bool `json:"btrfs"`
	MD    bool `json:"mdraid"`
	LVM   bool `json:"lvm"`
	// ZFSBuild: the ZFS module is compiled on this host during setup (DKMS). ZFS still works,
	// but it is not recommended to people who did not choose it: the build takes minutes and a
	// kernel update can leave the pool unusable until the module is rebuilt.
	ZFSBuild bool `json:"zfsBuild,omitempty"`
}

// Recommend fills type and layout for someone who only picked disks: redundancy whenever there
// are two or more disks, ZFS when the system can have it (checksums, snapshots, compression,
// self-healing), Btrfs next, Linux RAID with ext4 as the always-available fallback.
func Recommend(r PoolRequest, c Capabilities, diskBytes int64) PoolRequest {
	n := len(r.Disks)
	if r.Name == "" {
		r.Name = "tank"
	}
	if r.Type != "" && r.Layout != "" {
		return r
	}
	if r.Type != "" {
		// A type was chosen without a layout: recommend a layout of that type only.
		want := r.Type
		switch want {
		case TypeZFS:
			c = Capabilities{ZFS: true}
		case TypeBtrfs:
			c = Capabilities{Btrfs: true}
		case TypeLVM:
			r.Layout = "linear"
			return r
		case TypeSingle:
			r.Layout = "single"
			if r.FS == "" {
				r.FS = "ext4"
			}
			return r
		default:
			c = Capabilities{}
		}
		r.Type = ""
		r = Recommend(r, c, diskBytes)
		if want == TypeMD && r.Type == TypeSingle {
			r.Layout = "raid1" // Validate explains that RAID needs two disks
		}
		r.Type = want
		return r
	}
	big := diskBytes >= 8<<40 // 8 TB+: resilvering takes long, so a second parity disk is safer
	switch {
	case c.ZFS && !c.ZFSBuild:
		r.Type = TypeZFS
		switch {
		case n == 1:
			r.Layout = "stripe"
		case n == 2:
			r.Layout = "mirror"
		case n <= 5 && !big:
			r.Layout = "raidz1"
		case n <= 11:
			r.Layout = "raidz2"
		default:
			r.Layout = "raidz3"
		}
	case c.Btrfs && n <= 2:
		r.Type = TypeBtrfs
		r.Layout = map[bool]string{true: "single", false: "raid1"}[n == 1]
	case c.Btrfs && n >= 3:
		r.Type, r.Layout = TypeBtrfs, "raid1c3"
		if n == 3 {
			r.Layout = "raid1"
		}
	case n == 1:
		r.Type, r.Layout, r.FS = TypeSingle, "single", "ext4"
	default:
		r.Type, r.FS = TypeMD, "ext4"
		switch {
		case n == 2 || n == 3:
			r.Layout = "raid1"
		case n >= 4 && (big || n >= 6):
			r.Layout = "raid6"
		default:
			r.Layout = "raid5"
		}
	}
	return r
}

// Usable estimates the usable bytes of a layout with n disks of size s (the smallest disk).
func Usable(t, layout string, n int, s int64) int64 {
	N := int64(n)
	switch layout {
	case "stripe", "raid0", "single", "linear":
		return N * s
	case "mirror":
		return s
	case "raid1":
		if t == TypeBtrfs {
			return N * s / 2
		}
		return s
	case "raid1c3":
		return N * s / 3
	case "raid10":
		return N * s / 2
	case "raidz1", "raid5":
		return (N - 1) * s
	case "raidz2", "raid6":
		return (N - 2) * s
	case "raidz3":
		return (N - 3) * s
	}
	return 0
}

// Explain says in one sentence what a layout of type t protects against.
func Explain(t, layout string, n int) string {
	if t == TypeBtrfs {
		// Btrfs RAID profiles count copies, not disks: raid1 keeps two copies however many
		// disks there are (https://btrfs.readthedocs.io/en/latest/mkfs.btrfs.html, PROFILES).
		switch layout {
		case "raid1":
			return "Two copies of everything, on different disks: any one disk can fail."
		case "raid10":
			return "Two copies, striped over the disks: any one disk can fail."
		case "raid5", "raid6":
			return "Parity RAID on Btrfs has a known write hole and is not recommended by its developers; use raid1 or raid1c3."
		}
	}
	switch layout {
	case "stripe", "raid0":
		return "No protection: if any disk fails, everything in the pool is lost. Fastest and largest."
	case "single", "linear":
		return "No protection against a disk failure; keep backups."
	case "mirror", "raid1":
		return fmt.Sprintf("Every disk holds a full copy: %d of %d disks can fail.", n-1, n)
	case "raid1c3":
		return "Three copies of everything: any two disks can fail."
	case "raid10":
		return "Mirrored pairs, striped: one disk in each pair can fail."
	case "raidz1", "raid5":
		return "One disk's worth of parity: any one disk can fail."
	case "raidz2", "raid6":
		return "Two disks' worth of parity: any two disks can fail."
	case "raidz3":
		return "Three disks' worth of parity: any three disks can fail."
	}
	return ""
}
