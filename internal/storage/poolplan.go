package storage

import (
	"context"
	"crypto/rand"
	"encoding/hex"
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

// KeyDir holds keys of pools that unlock at boot. Keys are never removed by an uninstall:
// without them the data could not be read.
const KeyDir = "/etc/haznedar/keys"

// CreatePoolPlan returns the plan that creates the pool described by req (already validated)
// and fills *out as it goes, so the caller stores exactly what was made.
func CreatePoolPlan(h *platform.Host, req PoolRequest, out *Pool) engine.Plan {
	*out = Pool{Name: req.Name, Type: req.Type, Layout: req.Layout, FS: req.FS, Mountpoint: req.Mountpoint,
		Encrypted: req.Encrypt, AutoUnlock: req.Encrypt && req.AutoUnlock, Created: time.Now().UTC()}
	var disks []Disk
	p := engine.Plan{Title: "Create pool " + req.Name, Owner: out.Owner()}
	add := func(title, detail string, do func(context.Context, *engine.Tx) error) {
		p.Steps = append(p.Steps, engine.Step{Title: title, Detail: detail, Do: do})
	}

	add("Install the storage tools", "packages for "+req.Type, func(ctx context.Context, tx *engine.Tx) error {
		if req.Type == TypeZFS {
			// The ZFS packages and zpool create write these on first use.
			for _, f := range []string{"/etc/hostid", "/etc/zfs/zpool.cache"} {
				if err := tx.WillCreate(f); err != nil {
					return err
				}
			}
		}
		if req.Type == TypeZFS {
			if err := zfsModuleBuild(ctx, tx, h); err != nil {
				return err
			}
		}
		pk := []platform.Pkg{PkgFor(req.Type)}
		if req.FS != "" {
			pk = append(pk, fsPkg(req.FS))
		}
		if req.Encrypt && req.Type != TypeZFS {
			pk = append(pk, platform.PkgCryptsetup)
		}
		if err := tx.NeedPackages(ctx, pk...); err != nil {
			return err
		}
		if req.Type == TypeZFS && h.Init == "openrc" {
			// systemd systems get zfs-import and zfs-mount enabled by the package; OpenRC
			// (Alpine) does not, and pools are then not imported after a restart. They go with
			// the ZFS packages when no pool needs them any more.
			zt := tx.As("shared:pkg:" + string(platform.PkgZFS))
			svcs := []string{"zfs-import", "zfs-mount"}
			if req.Encrypt {
				svcs = append(svcs, "zfs-load-key")
			}
			for _, svc := range svcs {
				if st, err := h.Services.State(ctx, svc); err == nil && st.Exists && !st.Enabled {
					if err := zt.EnableService(ctx, svc, true); err != nil {
						return err
					}
				}
			}
		}
		return nil
	})
	add("Check that the kernel supports it", "modprobe "+strings.Join(kernelModules(req), " "), func(ctx context.Context, tx *engine.Tx) error {
		for _, m := range kernelModules(req) {
			if _, err := tx.Run(ctx, "modprobe", m); err != nil {
				return fmt.Errorf("the running kernel cannot load %s: %s", m, kernelHint(h, m))
			}
		}
		return nil
	})
	add("Check the disks once more", "refuse system disks, mounted disks and pool members; data only with confirmation",
		func(ctx context.Context, tx *engine.Tx) error {
			var err error
			disks, err = CheckDisksUsable(ctx, tx.Host().Runner, req.Disks, req.EraseConfirm)
			if err != nil {
				return err
			}
			for _, d := range disks {
				out.Disks = append(out.Disks, d.DevPath())
			}
			return nil
		})
	add("Erase old signatures on the chosen disks", "wipefs --all on each disk (only free or confirmed disks reach this step)",
		func(ctx context.Context, tx *engine.Tx) error {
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

	switch req.Type {
	case TypeZFS:
		add("Create the ZFS pool", zfsCreateDetail(req), func(ctx context.Context, tx *engine.Tx) error { return zfsCreate(ctx, tx, req, out) })
		add("Start the ZFS services", "zfs-import-cache, zfs-mount, zfs-zed, zfs.target", func(ctx context.Context, tx *engine.Tx) error {
			for _, s := range []string{"zfs-import-cache.service", "zfs-mount.service", "zfs-zed.service", "zfs.target"} {
				if st, _ := tx.Host().Services.State(ctx, s); st.Exists {
					if err := tx.NeedService(ctx, s); err != nil {
						return err
					}
				}
			}
			return nil
		})
	case TypeMD:
		add("Create the RAID array", fmt.Sprintf("mdadm --create /dev/md/%s --level=%s", req.Name, strings.TrimPrefix(req.Layout, "raid")),
			func(ctx context.Context, tx *engine.Tx) error { return mdCreate(ctx, tx, req, disks, out) })
		addEncryptAndFS(add, req, out, func() []string { return []string{out.Array} })
	case TypeSingle:
		add("Partition the disk", "one GPT partition over the whole disk (sfdisk)", func(ctx context.Context, tx *engine.Tx) error {
			return singlePartition(ctx, tx, disks[0], out)
		})
		// The partition singlePartition made (out.Array is for RAID arrays, empty here).
		addEncryptAndFS(add, req, out, func() []string { return []string{out.Device} })
	case TypeBtrfs:
		if req.Encrypt {
			add("Encrypt the disks", "LUKS2 on each disk", func(ctx context.Context, tx *engine.Tx) error {
				devs := make([]string, len(disks))
				for i, d := range disks {
					devs[i] = d.DevPath()
				}
				return luksLayer(ctx, tx, req, out, devs)
			})
		}
		add("Create the Btrfs file system", fmt.Sprintf("mkfs.btrfs -d %s -m %s", req.Layout, btrfsMeta(req.Layout)), func(ctx context.Context, tx *engine.Tx) error {
			return btrfsCreate(ctx, tx, req, disks, out)
		})
		addMount(add, req, out)
	case TypeLVM:
		if req.Encrypt {
			add("Encrypt the disks", "LUKS2 on each disk", func(ctx context.Context, tx *engine.Tx) error {
				devs := make([]string, len(disks))
				for i, d := range disks {
					devs[i] = d.DevPath()
				}
				return luksLayer(ctx, tx, req, out, devs)
			})
		}
		add("Create the volume group and thin pool", "pvcreate, vgcreate, lvcreate --type thin-pool", func(ctx context.Context, tx *engine.Tx) error {
			return lvmCreate(ctx, tx, req, disks, out)
		})
		if h.Init == "openrc" {
			// udev activates volume groups at boot on systemd systems; mdev does not.
			add("Activate it at boot", "an OpenRC script ("+OpenRCMountName(req.Name)+")", func(ctx context.Context, tx *engine.Tx) error {
				if err := writeOpenRCMount(ctx, tx, out); err != nil {
					return err
				}
				return tx.EnableService(ctx, OpenRCMountName(out.Name), true)
			})
		}
	}
	if h.SELinux {
		add("Label the pool for SELinux", "restorecon -R "+req.Mountpoint, func(ctx context.Context, tx *engine.Tx) error {
			// A new file system's root is unlabeled_t, which confined services (smbd, nfsd)
			// may not even enter.
			if out.Mountpoint == "" {
				return nil
			}
			_, err := tx.Run(ctx, "restorecon", "-R", out.Mountpoint)
			return err
		})
	}
	add("Check the pool", "the pool is online and its mount point is writable", func(ctx context.Context, tx *engine.Tx) error {
		return verifyPool(ctx, tx, out)
	})
	if req.Type == TypeZFS {
		add("Arrange a clean hand-over", "when Haznedar stops managing the pool it exports it (data stays on the disks)", func(ctx context.Context, tx *engine.Tx) error {
			// Recorded last, so a failure in an earlier step never exports before destroying.
			// Export at uninstall; a pool destroyed meanwhile has nothing left to export.
			return tx.Undoable("export pool "+req.Name, []string{"sh", "-c", `zpool list -H -o name "$1" >/dev/null 2>&1 || exit 0; exec zpool export "$1"`, "sh", req.Name}, false)
		})
	}
	return p
}

func kernelModules(req PoolRequest) []string {
	var m []string
	switch req.Type {
	case TypeZFS:
		m = append(m, "zfs")
	case TypeMD:
		m = append(m, "md_mod")
	case TypeBtrfs:
		m = append(m, "btrfs")
	case TypeLVM:
		m = append(m, "dm_thin_pool")
	}
	if req.FS == "btrfs" {
		m = append(m, "btrfs")
	}
	if req.Encrypt && req.Type != TypeZFS {
		m = append(m, "dm_crypt")
	}
	return m
}

// ZFSNeedsBuild reports whether the ZFS kernel module has to be compiled on this host (DKMS):
// Debian and Fedora ship only its source. Ubuntu has it in its kernel packages and the OpenZFS
// repository for RHEL ships kABI-tracking kmods, so nothing is compiled there, except on CentOS
// Stream, whose kernel those kmods do not match.
func ZFSNeedsBuild(ctx context.Context, h *platform.Host) bool {
	if _, err := sysrun.Run(ctx, h.Runner, "modinfo", "zfs"); err == nil {
		return false
	}
	switch h.OS.Family {
	case platform.Debian:
		return !isUbuntu(h)
	case platform.Fedora:
		return true
	case platform.RHEL:
		return h.OS.ID == "centos"
	}
	return false
}

func isUbuntu(h *platform.Host) bool {
	return h.OS.ID == "ubuntu" || slices.Contains(h.OS.IDLike, "ubuntu")
}

// zfsModuleBuild installs what DKMS needs to compile ZFS for the running kernel: its headers
// first (the dkms package builds when it is installed), then the module source.
func zfsModuleBuild(ctx context.Context, tx *engine.Tx, h *platform.Host) error {
	if !ZFSNeedsBuild(ctx, h) {
		return nil
	}
	switch h.OS.Family {
	case platform.Debian:
		hdr := "linux-headers-" + h.Kernel
		if err := tx.NeedPackageNames(ctx, hdr, "", hdr); err != nil {
			return fmt.Errorf("%w (the headers of the running kernel %s are needed to build ZFS; if the package is gone from the archive, update the kernel, restart and try again)", err, h.Kernel)
		}
		return tx.NeedPackageNames(ctx, "zfs-dkms", "contrib", "zfs-dkms")
	case platform.Fedora:
		return tx.NeedPackageNames(ctx, "kernel-devel-"+h.Kernel, "", "kernel-devel-"+h.Kernel)
	case platform.RHEL:
		// CentOS Stream: DKMS itself comes from EPEL, as in the OpenZFS guide for EL.
		if err := tx.NeedPackageNames(ctx, "kernel-devel-"+h.Kernel, "", "kernel-devel-"+h.Kernel); err != nil {
			return err
		}
		return tx.NeedPackageNames(ctx, "dkms", "epel", "dkms")
	}
	return nil
}

func kernelHint(h *platform.Host, mod string) string {
	switch {
	case h.OS.Family == platform.SUSE && strings.HasSuffix(h.Kernel, "-default"):
		return "this system runs openSUSE's minimal kernel (kernel-default-base), which leaves storage drivers out; install kernel-default, restart, and try again"
	case mod == "zfs":
		return "the ZFS module is not built for this kernel yet (DKMS builds it for installed kernel headers; a kernel newer than OpenZFS supports cannot have it)"
	}
	return "install the kernel's extra modules package for this kernel and try again"
}

// PkgFor is the tool package of a pool type.
func PkgFor(t string) platform.Pkg {
	switch t {
	case TypeZFS:
		return platform.PkgZFS
	case TypeMD:
		return platform.PkgMdadm
	case TypeBtrfs:
		return platform.PkgBtrfs
	case TypeLVM:
		return platform.PkgLVM
	}
	return platform.PkgE2fs
}

func fsPkg(fs string) platform.Pkg {
	switch fs {
	case "xfs":
		return platform.PkgXFS
	case "btrfs":
		return platform.PkgBtrfs
	}
	return platform.PkgE2fs
}

func addEncryptAndFS(add func(string, string, func(context.Context, *engine.Tx) error), req PoolRequest, out *Pool, base func() []string) {
	if req.Encrypt {
		add("Encrypt the volume", "LUKS2 (cryptsetup luksFormat), key in "+KeyDir+" when it unlocks at boot", func(ctx context.Context, tx *engine.Tx) error {
			return luksLayer(ctx, tx, req, out, base())
		})
	}
	add("Create the "+req.FS+" file system", "mkfs."+req.FS+" -L "+req.Name, func(ctx context.Context, tx *engine.Tx) error {
		dev := base()[0]
		if len(out.Mappers) > 0 {
			dev = "/dev/mapper/" + out.Mappers[0]
		}
		if err := mkfs(ctx, tx, req.FS, req.Name, dev); err != nil {
			return err
		}
		out.Device = dev
		return nil
	})
	addMount(add, req, out)
}

func addMount(add func(string, string, func(context.Context, *engine.Tx) error), req PoolRequest, out *Pool) {
	add("Mount it at "+req.Mountpoint, "a systemd mount unit (an OpenRC script on Alpine), enabled at boot", func(ctx context.Context, tx *engine.Tx) error {
		return mountPool(ctx, tx, out)
	})
}

func mkfs(ctx context.Context, tx *engine.Tx, fs, label, dev string) error {
	var argv []string
	switch fs {
	case "ext4":
		argv = []string{"mkfs.ext4", "-q", "-F", "-L", trunc(label, 16), "-m", "1", dev}
	case "xfs":
		argv = []string{"mkfs.xfs", "-q", "-f", "-L", trunc(label, 12), dev}
	case "btrfs":
		argv = []string{"mkfs.btrfs", "-q", "-f", "-L", label, dev}
	default:
		return fmt.Errorf("unknown file system %s", fs)
	}
	// A new file system on a device created in this same transaction: undoing the device
	// undoes the file system, so nothing is recorded here.
	_, err := tx.Run(ctx, argv...)
	return err
}

func trunc(s string, n int) string {
	if len(s) > n {
		return s[:n]
	}
	return s
}

func zfsCreateArgs(req PoolRequest, devs []string) []string {
	ashift := req.Ashift
	if ashift == 0 {
		ashift = 12 // 4 KiB sectors: right for every modern disk, harmless on 512-byte ones
	}
	comp := req.Compression
	if comp == "" {
		comp = "lz4"
	}
	args := []string{"zpool", "create", "-f", "-o", fmt.Sprintf("ashift=%d", ashift), "-o", "autotrim=on",
		"-O", "compression=" + comp, "-O", "atime=off", "-O", "xattr=sa", "-O", "acltype=posixacl",
		"-O", "dnodesize=auto", "-O", "normalization=formD", "-m", req.Mountpoint}
	if req.Encrypt {
		loc := "prompt"
		if req.AutoUnlock {
			loc = "file://" + KeyDir + "/" + req.Name + ".key"
		}
		args = append(args, "-O", "encryption=aes-256-gcm", "-O", "keyformat=passphrase", "-O", "keylocation="+loc)
	}
	args = append(args, req.Name)
	if req.Layout != "stripe" {
		args = append(args, req.Layout)
	}
	return append(args, devs...)
}

func zfsCreateDetail(req PoolRequest) string {
	return strings.Join(zfsCreateArgs(req, []string{"<disks>"}), " ")
}

func zfsCreate(ctx context.Context, tx *engine.Tx, req PoolRequest, out *Pool) error {
	// The mount point is Haznedar's (removed when empty again); ZFS mounts onto it.
	if err := tx.Mkdir(req.Mountpoint, 0o755); err != nil {
		return err
	}
	if req.Encrypt && req.AutoUnlock {
		if err := writeKey(tx, req.Name, []byte(req.Passphrase)); err != nil {
			return err
		}
	}
	argv := zfsCreateArgs(req, out.Disks)
	if req.Encrypt && !req.AutoUnlock {
		// keylocation=prompt reads the passphrase from stdin when it is not a terminal.
		if err := tx.Undoable("create ZFS pool "+req.Name, []string{"zpool", "destroy", "-f", req.Name}, true); err != nil {
			return err
		}
		if _, err := tx.RunCmd(ctx, sysrun.Cmd{Argv: argv, Stdin: []byte(req.Passphrase + "\n"), Secret: true}); err != nil {
			return err
		}
		out.Device = req.Name
		return nil
	}
	if err := tx.Exec(ctx, "create ZFS pool "+req.Name, argv, []string{"zpool", "destroy", "-f", req.Name}, true); err != nil {
		return err
	}
	out.Device = req.Name
	if req.Encrypt && tx.Host().Init == "systemd" {
		// Nothing loads a key file at boot by default: Ubuntu masks zfs-load-key.service, and
		// the mount generator does so only with a zfs-list.cache. Haznedar loads this pool's
		// key itself (OpenRC: Alpine's zfs-load-key, enabled with the ZFS packages).
		unit := ZFSKeyUnit(req.Name)
		if err := tx.WriteFile("/etc/systemd/system/"+unit, []byte(zfsKeyUnit(req.Name)), engine.FileOpts{Unit: true}); err != nil {
			return err
		}
		return tx.EnableService(ctx, unit, false)
	}
	return nil
}

// ZFSKeyUnit loads the key of an encrypted ZFS pool that unlocks at boot.
func ZFSKeyUnit(pool string) string { return "haznedar-zfs-key-" + pool + ".service" }

func zfsKeyUnit(pool string) string {
	return fmt.Sprintf(`# Written by Haznedar; removed with the pool.
[Unit]
Description=Load the key of Haznedar pool %[1]s
DefaultDependencies=no
After=zfs-import.target
Before=zfs-mount.service

[Service]
Type=oneshot
RemainAfterExit=yes
ExecStart=/bin/sh -c 'zfs get -H -o value keystatus %[1]s | grep -qx available || zfs load-key %[1]s'

[Install]
WantedBy=zfs-mount.service
`, pool)
}

func writeKey(tx *engine.Tx, name string, key []byte) error {
	if err := tx.Mkdir(KeyDir, 0o700); err != nil {
		return err
	}
	return tx.WriteFile(KeyDir+"/"+name+".key", key, engine.FileOpts{Mode: 0o400, Keep: true})
}

func mdCreate(ctx context.Context, tx *engine.Tx, req PoolRequest, disks []Disk, out *Pool) error {
	level := strings.TrimPrefix(req.Layout, "raid")
	// --homehost=any: the array keeps its plain name (/dev/md/<name>) when the initramfs runs
	// under another host name, or when the disks move to another server.
	argv := []string{"mdadm", "--create", "/dev/md/" + req.Name, "--run", "--metadata=1.2", "--name=" + req.Name, "--homehost=any",
		"--level=" + level, fmt.Sprintf("--raid-devices=%d", len(disks))}
	if level != "0" {
		argv = append(argv, "--bitmap=internal")
	}
	undo := [][]string{{"mdadm", "--stop", "/dev/md/" + req.Name}}
	for _, d := range disks {
		argv = append(argv, d.DevPath())
		undo = append(undo, []string{"mdadm", "--zero-superblock", d.DevPath()})
	}
	if err := tx.ExecUndoMany(ctx, "create RAID array "+req.Name, argv, undo, true); err != nil {
		return err
	}
	_, _ = tx.Run(ctx, "udevadm", "settle")
	// Refer to the array by its RAID UUID from now on: names can change, the UUID cannot.
	exp, err := tx.Run(ctx, "mdadm", "--detail", "--export", "/dev/md/"+req.Name)
	if err != nil {
		return err
	}
	out.Array = "/dev/md/" + req.Name
	if u := exportValue(exp, "MD_UUID"); u != "" {
		// udev makes this link; without udev (Alpine's mdev) only mdadm's /dev/md/<name> is there.
		if _, err := os.Stat(tx.Path("/dev/disk/by-id/md-uuid-" + u)); err == nil {
			out.Array = "/dev/disk/by-id/md-uuid-" + u
		}
	}
	out.Device = out.Array
	return nil
}

func exportValue(s, key string) string {
	for _, l := range strings.Split(s, "\n") {
		if k, v, ok := strings.Cut(strings.TrimSpace(l), "="); ok && k == key {
			return v
		}
	}
	return ""
}

func singlePartition(ctx context.Context, tx *engine.Tx, d Disk, out *Pool) error {
	// "label: gpt" and one Linux partition using all space; sfdisk is part of util-linux,
	// which every distribution has.
	if err := tx.Undoable("partition "+d.Path, []string{"wipefs", "--all", "--force", d.Path}, true); err != nil {
		return err
	}
	if _, err := tx.RunCmd(ctx, sysrun.Cmd{Argv: []string{"sfdisk", "--quiet", "--wipe", "always", d.Path}, Stdin: []byte("label: gpt\n,,L\n")}); err != nil {
		return err
	}
	_, _ = tx.Run(ctx, "udevadm", "settle")
	part, err := firstPartition(ctx, tx.Host().Runner, d.Path)
	if err != nil {
		return err
	}
	out.Device = part
	return nil
}

func firstPartition(ctx context.Context, r sysrun.Runner, disk string) (string, error) {
	out, err := sysrun.Run(ctx, r, "lsblk", "-nlpo", "NAME,TYPE", disk)
	if err != nil {
		return "", err
	}
	for _, l := range strings.Split(out, "\n") {
		if f := strings.Fields(l); len(f) == 2 && f[1] == "part" {
			return f[0], nil
		}
	}
	return "", fmt.Errorf("no partition appeared on %s", disk)
}

// luksLayer encrypts each device with LUKS2 and opens it as hz-<pool>[-<i>]. The passphrase
// always unlocks it; with AutoUnlock a random key file is added as a second key slot and
// /etc/crypttab opens the devices at boot.
func luksLayer(ctx context.Context, tx *engine.Tx, req PoolRequest, out *Pool, devs []string) error {
	pass := []byte(req.Passphrase)
	var keyfile string
	if req.AutoUnlock {
		k := make([]byte, 64)
		if _, err := rand.Read(k); err != nil {
			return err
		}
		if err := writeKey(tx, req.Name, []byte(hex.EncodeToString(k))); err != nil {
			return err
		}
		keyfile = KeyDir + "/" + req.Name + ".key"
	}
	for i, dev := range devs {
		mapper := "hz-" + req.Name
		if len(devs) > 1 {
			mapper = fmt.Sprintf("hz-%s-%d", req.Name, i)
		}
		if err := tx.Undoable("encrypt "+dev, []string{"cryptsetup", "erase", "--batch-mode", dev}, true); err != nil {
			return err
		}
		if _, err := tx.RunCmd(ctx, sysrun.Cmd{Argv: []string{"cryptsetup", "luksFormat", "--batch-mode", "--type", "luks2", "--key-file=-", dev}, Stdin: pass, Secret: true}); err != nil {
			return err
		}
		if keyfile != "" {
			if _, err := tx.RunCmd(ctx, sysrun.Cmd{Argv: []string{"cryptsetup", "luksAddKey", "--batch-mode", "--key-file=-", dev, tx.Path(keyfile)}, Stdin: pass, Secret: true}); err != nil {
				return err
			}
		}
		if err := tx.Undoable("open "+mapper, []string{"cryptsetup", "close", mapper}, true); err != nil {
			return err
		}
		if _, err := tx.RunCmd(ctx, sysrun.Cmd{Argv: []string{"cryptsetup", "open", "--key-file=-", dev, mapper}, Stdin: pass, Secret: true}); err != nil {
			return err
		}
		uuid, err := tx.Run(ctx, "cryptsetup", "luksUUID", dev)
		if err != nil {
			return err
		}
		line := fmt.Sprintf("%s UUID=%s none luks,noauto", mapper, strings.TrimSpace(uuid))
		if keyfile != "" {
			line = fmt.Sprintf("%s UUID=%s %s luks,nofail", mapper, strings.TrimSpace(uuid), keyfile)
		}
		if err := tx.EnsureLine("/etc/crypttab", line, ""); err != nil {
			return err
		}
		out.Mappers = append(out.Mappers, mapper)
	}
	return nil
}

func btrfsMeta(layout string) string {
	switch layout {
	case "single":
		return "dup"
	case "raid5", "raid6":
		// Btrfs documentation: keep metadata on raid1/raid1c3 when data uses raid5/6.
		if layout == "raid6" {
			return "raid1c3"
		}
		return "raid1"
	case "raid0":
		return "raid1"
	}
	return layout
}

func btrfsCreate(ctx context.Context, tx *engine.Tx, req PoolRequest, disks []Disk, out *Pool) error {
	var devs []string
	if len(out.Mappers) > 0 {
		for _, m := range out.Mappers {
			devs = append(devs, "/dev/mapper/"+m)
		}
	} else {
		for _, d := range disks {
			devs = append(devs, d.DevPath())
		}
	}
	meta := btrfsMeta(req.Layout)
	if len(devs) == 1 && meta != "dup" {
		meta = "dup"
	}
	argv := append([]string{"mkfs.btrfs", "-q", "-f", "-L", req.Name, "-d", req.Layout, "-m", meta}, devs...)
	undo := [][]string{}
	for _, d := range devs {
		undo = append(undo, []string{"wipefs", "--all", "--force", d})
	}
	if err := tx.ExecUndoMany(ctx, "create Btrfs file system "+req.Name, argv, undo, true); err != nil {
		return err
	}
	_, _ = tx.Run(ctx, "btrfs", "device", "scan")
	_, _ = tx.Run(ctx, "udevadm", "settle")
	uuid, err := tx.Run(ctx, "blkid", "-s", "UUID", "-o", "value", devs[0])
	if err != nil {
		return err
	}
	out.FS = "btrfs"
	out.Device = "UUID=" + strings.TrimSpace(uuid)
	return nil
}

func lvmCreate(ctx context.Context, tx *engine.Tx, req PoolRequest, disks []Disk, out *Pool) error {
	var devs []string
	if len(out.Mappers) > 0 {
		for _, m := range out.Mappers {
			devs = append(devs, "/dev/mapper/"+m)
		}
	} else {
		for _, d := range disks {
			devs = append(devs, d.DevPath())
		}
	}
	undo := [][]string{{"vgremove", "-f", req.Name}}
	for _, d := range devs {
		undo = append(undo, []string{"pvremove", "-ff", "-y", d})
	}
	if err := tx.ExecUndoMany(ctx, "create volume group "+req.Name, append([]string{"vgcreate", "-y", req.Name}, devs...), undo, true); err != nil {
		return err
	}
	// The thin pool keeps 5% free for its metadata to grow and for snapshots of it.
	if _, err := tx.Run(ctx, "lvcreate", "-y", "--type", "thin-pool", "-l", "95%FREE", "-n", "thinpool", req.Name); err != nil {
		return err
	}
	out.Device = req.Name
	out.Mountpoint = ""
	return nil
}

func mountPool(ctx context.Context, tx *engine.Tx, out *Pool) error {
	if tx.Host().Init == "openrc" {
		return mountPoolOpenRC(ctx, tx, out)
	}
	what := out.Device
	if strings.HasPrefix(what, "UUID=") {
		what = "/dev/disk/by-uuid/" + strings.TrimPrefix(what, "UUID=")
	} else if !strings.HasPrefix(what, "/dev/mapper/") {
		// Mount by file system UUID: /dev/md/x and partition names can change, UUIDs do not.
		uuid, err := tx.Run(ctx, "blkid", "-s", "UUID", "-o", "value", what)
		if err == nil && strings.TrimSpace(uuid) != "" {
			what = "/dev/disk/by-uuid/" + strings.TrimSpace(uuid)
		}
	}
	opts := "defaults,noatime"
	if out.FS == "btrfs" {
		opts = "defaults,noatime,compress=zstd:1"
	}
	var requires []string
	for _, m := range out.Mappers {
		if out.AutoUnlock {
			requires = append(requires, "systemd-cryptsetup@"+escapeInstance(m)+".service")
		}
	}
	if err := tx.Mkdir(out.Mountpoint, 0o755); err != nil {
		return err
	}
	unit := UnitName(out.Mountpoint, "mount")
	if err := tx.WriteFile("/etc/systemd/system/"+unit, []byte(MountUnit("Haznedar pool "+out.Name, what, out.Mountpoint, out.FS, opts, requires)), engine.FileOpts{Unit: true}); err != nil {
		return err
	}
	return tx.EnableUnit(ctx, unit)
}

// mountPoolOpenRC mounts a pool where OpenRC runs the system (Alpine), with an init script
// of its own that also brings the pool's device up at boot (see OpenRCMountScript).
func mountPoolOpenRC(ctx context.Context, tx *engine.Tx, out *Pool) error {
	if err := tx.Mkdir(out.Mountpoint, 0o755); err != nil {
		return err
	}
	svc := OpenRCMountName(out.Name)
	if err := writeOpenRCMount(ctx, tx, out); err != nil {
		return err
	}
	return tx.EnableService(ctx, svc, true)
}

// writeOpenRCMount writes (or rewrites, after a change to the pool) the pool's OpenRC mount
// script from what the pool is now: its devices, its LUKS layers and its quota options.
func writeOpenRCMount(ctx context.Context, tx *engine.Tx, p *Pool) error {
	what := p.Device
	if !strings.HasPrefix(what, "UUID=") && !strings.HasPrefix(what, "/dev/mapper/") {
		if uuid, err := tx.Run(ctx, "blkid", "-s", "UUID", "-o", "value", what); err == nil && strings.TrimSpace(uuid) != "" {
			what = "UUID=" + strings.TrimSpace(uuid)
		}
	}
	luks, err := luksOpenCommands(tx, p)
	if err != nil {
		return err
	}
	var prepare []string
	switch {
	case p.Type == TypeMD:
		exp, err := tx.Run(ctx, "mdadm", "--detail", "--export", p.Array)
		if err != nil {
			return err
		}
		u := exportValue(exp, "MD_UUID")
		if u == "" {
			return fmt.Errorf("mdadm reports no UUID for %s", p.Array)
		}
		// Already assembled (the array was just made): mdadm says so and changes nothing.
		// LUKS sits on the array, so it is opened after it.
		prepare = append(prepare, "mdadm --assemble --scan --uuid="+u)
		prepare = append(prepare, luks...)
	case p.Type == TypeLVM:
		prepare = append(luks, "vgchange -ay "+shQuote(p.Name))
	case p.FS == "btrfs":
		// The scan needs /dev/btrfs-control, which comes with the module. LUKS is under each
		// disk, so it is opened first.
		prepare = append(luks, "modprobe btrfs", "btrfs device scan")
	default:
		prepare = luks
	}
	opts := "defaults,noatime"
	if p.FS == "btrfs" {
		opts = "defaults,noatime,compress=zstd:1"
	}
	if p.Quotas {
		opts = "usrquota,grpquota," + opts
	}
	script := OpenRCMountScript("Haznedar pool "+p.Name, what, p.Mountpoint, p.FS, opts, prepare)
	return tx.WriteFile("/etc/init.d/"+OpenRCMountName(p.Name), []byte(script), engine.FileOpts{Mode: 0o755})
}

// luksOpenCommands opens the pool's LUKS layers at boot when the pool unlocks at boot: the key
// file and each layer's UUID are those of its /etc/crypttab line (OpenRC reads no crypttab).
// A pool unlocked by hand gets none: its mount then waits until the admin has opened it.
func luksOpenCommands(tx *engine.Tx, p *Pool) ([]string, error) {
	if len(p.Mappers) == 0 || !p.AutoUnlock {
		return nil, nil
	}
	b, err := os.ReadFile(tx.Path("/etc/crypttab"))
	if err != nil {
		return nil, err
	}
	var cmds []string
	for _, m := range p.Mappers {
		found := false
		for _, l := range strings.Split(string(b), "\n") {
			f := strings.Fields(l)
			if len(f) < 3 || f[0] != m || f[2] == "none" {
				continue
			}
			uuid, ok := strings.CutPrefix(f[1], "UUID=")
			if !ok {
				continue
			}
			cmds = append(cmds, fmt.Sprintf(`[ -e /dev/mapper/%s ] || cryptsetup open --key-file %s "$(blkid -U %s)" %s`, m, shQuote(f[2]), shQuote(uuid), m))
			found = true
			break
		}
		if !found {
			return nil, fmt.Errorf("/etc/crypttab has no key file line for %s", m)
		}
	}
	return cmds, nil
}

// escapeInstance escapes a string for use as a systemd unit instance name.
func escapeInstance(s string) string {
	u := UnitName("/"+s, "x")
	return strings.TrimSuffix(u, ".x")
}

func verifyPool(ctx context.Context, tx *engine.Tx, out *Pool) error {
	r := tx.Host().Runner
	switch out.Type {
	case TypeZFS:
		h, err := sysrun.Run(ctx, r, "zpool", "list", "-H", "-o", "health", out.Name)
		if err != nil {
			return err
		}
		if strings.TrimSpace(h) != "ONLINE" {
			return fmt.Errorf("pool %s is %s", out.Name, strings.TrimSpace(h))
		}
	case TypeLVM:
		_, err := sysrun.Run(ctx, r, "vgs", out.Name)
		return err
	}
	if out.Mountpoint == "" {
		return nil
	}
	if _, err := sysrun.Run(ctx, r, "findmnt", "-n", out.Mountpoint); err != nil {
		return fmt.Errorf("%s is not mounted", out.Mountpoint)
	}
	probe := filepath.Join(tx.Path(out.Mountpoint), ".haznedar-probe")
	if err := os.WriteFile(probe, []byte("ok"), 0o600); err != nil {
		return fmt.Errorf("%s is not writable: %w", out.Mountpoint, err)
	}
	return os.Remove(probe)
}
