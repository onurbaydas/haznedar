# Supported systems

Haznedar is only called *supported* on a system after the full install test
(`dev/lab/e2e-install.sh`) passed there on a real virtual machine, built from the distribution's
own cloud image. The test installs the release binary with the one-command installer, signs in
through PAM with a real account, creates a pool, a user and an SMB share through the API, writes
to the share from another machine, reboots, uninstalls, and then compares the system with a
snapshot taken before the install: every package, every file in `/etc` (by hash), unit files,
running services, mounts, firewall rules, users and groups, `/usr/local` and Haznedar's own
directories must be identical. The dates and results are in [PROGRESS.md](../PROGRESS.md).

## Supported (tested)

| System | Version | Architecture | Pool recommended to new users | Notes |
|---|---|---|---|---|
| Debian | 12, 13 | amd64 | Btrfs | ZFS selectable: compiled with DKMS (contrib) — see below |
| Ubuntu | 22.04 LTS, 24.04 LTS, 26.04 LTS | amd64 | ZFS | ZFS module ships with Ubuntu's kernels |
| Fedora | 44 | amd64 | Btrfs | SELinux enforcing |
| Rocky Linux | 10 | amd64 | ZFS | OpenZFS kABI kmod repository; SELinux enforcing |
| AlmaLinux | 9 | amd64 | ZFS | OpenZFS kABI kmod repository; SELinux enforcing |
| AlmaLinux | 8 | amd64 | ZFS | SELinux enforcing; restic, rclone and minidlna are not in EPEL 8, so backup, cloud sync and DLNA are refused with that reason; SFTP needs `Include /etc/ssh/sshd_config.d/*.conf` in `sshd_config` (OpenSSH 8.0), which Haznedar asks the admin to add |
| CentOS Stream | 9 | amd64 | Linux RAID | ZFS selectable: built with DKMS, as the kABI kmod packages need kernel symbols Stream's newer kernels do not keep |
| Arch Linux | rolling (2026-12) | amd64 | Btrfs | ZFS not available (AUR only) |
| openSUSE Tumbleweed | rolling (2026-12) | amd64 | Btrfs | Minimal-VM image needs `kernel-default` for RAID (explained before anything changes) |
| openSUSE Leap | 16.0 | amd64 | Btrfs | As Tumbleweed: the Minimal-VM image needs `kernel-default` (and `open-iscsi` to connect to iSCSI) |
| Alpine Linux | 3.25 | amd64 | ZFS | OpenRC, musl: the `-musl` build, sign-in against `/etc/shadow`. Install, pools, encryption, quotas and the feature test passed; no directory sign-in — see below |

## What decides support

- **Linux with glibc or musl.** The main release binary is built against glibc 2.28 and only uses
  symbols up to GLIBC_2.3.2, plus `libpam.so.0`, which every glibc distribution above installs by
  default. `haznedar-linux-<arch>-musl` is for musl systems (Alpine): it checks passwords against
  `/etc/shadow` with musl's `crypt()`, as Alpine's own login does, because Alpine does not use PAM.
  `install.sh` picks the right one.
- **systemd or OpenRC.** OpenRC is tested on Alpine.
- **A package manager Haznedar knows**: apt, dnf, zypper, pacman, apk.
  Haznedar installs what a feature needs through it and removes it again on uninstall.
- **amd64.** arm64 builds are prepared (`ARCHES=arm64 scripts/release.sh`) but no arm64 machine
  has passed the test yet.

## Not yet tested (may work, not claimed)

RHEL and Rocky 8 (AlmaLinux 8 passed; same packages), Fedora 43, CentOS Stream 10, openSUSE Leap
15.6, Linux Mint, Proxmox VE (Debian-based; it manages storage itself, so Haznedar should only be
used on disks Proxmox does not use). Until a system passes, the installer does not refuse it, but
it is not listed above.

## Not supported, and why

| System | Reason |
|---|---|
| Debian 11 | Its LTS support ended on 2026-08-31 ([announcement](https://www.debian.org/News/2026/20260831)); on our test VM, `bullseye-security` no longer served the files its index listed, so packages could not be installed reliably. |
| Immutable systems (Fedora Silverblue/CoreOS, openSUSE MicroOS, SteamOS, NixOS) | Packages cannot be installed and removed in place (rpm-ostree needs a reboot, Nix configures declaratively), so Haznedar cannot make and undo its changes the way it guarantees. |
| Containers (Docker, LXC, Podman) | No access to block devices; Haznedar detects this and offers no pool types. |
| FreeBSD, TrueNAS CORE | A different storage stack (GEOM, base-system ZFS), init system and package manager. It would need its own platform layer; not planned before Linux support is complete. |
| macOS | Not a server operating system for this purpose: no ZFS/Btrfs/mdadm, and Apple controls file sharing settings. |
| Windows | No POSIX permissions, Samba or Linux RAID; storage is managed with Storage Spaces. WSL has no access to physical disks. |
| 32-bit x86 | No current distribution ships 32-bit server images for the systems above; OpenZFS does not support it. |

## Alpine Linux

Tested on Alpine 3.25 (the `tiny` cloud image, `virt` kernel) with `dev/lab/e2e-install.sh` (ZFS
mirror), `dev/lab/e2e-basic.sh` (Btrfs RAID 1, Linux RAID 5 with ext4), `dev/lab/e2e-encrypt.sh`
(LUKS2 on Linux RAID 1 with ext4 and quotas, LUKS2 under Btrfs RAID 1, ZFS native encryption,
each unlocked at boot) and `dev/lab/e2e-features.sh` (ZFS: spare, 3-way mirror, quotas,
replication, backup, WebDAV, FTPS, SFTP, S3 with a cloud sync, mDNS, WS-Discovery, DLNA, an
iSCSI volume): each ends with an uninstall after which the system is identical. What is
different there:

- Busybox's `lsblk`, `findmnt`, `wipefs` and `blkid` lack options Haznedar uses, and there is no
  `useradd`: Haznedar installs util-linux's tools at install and `shadow` when it first manages
  accounts, and removes them again on uninstall.
- Alpine uses mdev, not udev, so nothing assembles RAID arrays, opens LUKS or finds Btrfs devices
  at boot by itself: each pool's own OpenRC script (`/etc/init.d/haznedar-pool-<name>`) does that
  before it mounts the pool, with the pool's quota options. ZFS pools use Alpine's `zfs-import`,
  `zfs-mount` and (encrypted) `zfs-load-key`, which Haznedar adds to the default runlevel. The
  ZFS module matches the kernel flavor (`zfs-virt`, `zfs-lts`). mdev makes no `/dev/zvol` links
  either: each iSCSI volume on ZFS gets a script that links it by name before `targetcli`
  restores the exports.
- Haznedar's own services (WebDAV, the S3 gateway) run under `supervise-daemon` and log to the
  system log.
- Not available: directory sign-in (AD/LDAP), because SSSD and realmd need glibc. Adopting
  existing RAID arrays has not been run on Alpine yet.

## Pool types per system

| | ZFS | Btrfs | Linux RAID (mdadm) | LVM thin | Single disk | Encryption (LUKS2) |
|---|---|---|---|---|---|---|
| Debian | DKMS (`zfs-dkms`, contrib): selectable, not recommended | ✓ | ✓ | ✓ | ✓ | ✓ |
| Ubuntu | ✓ (in the kernel) | ✓ | ✓ | ✓ | ✓ | ✓ |
| Fedora | DKMS (OpenZFS repository): selectable, not recommended; new Fedora kernels can be ahead of OpenZFS | ✓ | ✓ | ✓ | ✓ | ✓ |
| RHEL family | ✓ (OpenZFS kmod; CentOS Stream: DKMS, selectable, not recommended) | — (RHEL has no Btrfs) | ✓ | ✓ | ✓ | ✓ |
| Arch | — (AUR only, Haznedar does not build from the AUR) | ✓ | ✓ | ✓ | ✓ | ✓ |
| openSUSE | — (only in an unofficial repository without signed modules) | ✓ | ✓ | ✓ | ✓ | ✓ |
| Alpine | ✓ (`zfs` with the module for the kernel flavor, e.g. `zfs-virt`) | ✓ | ✓ | not yet run | not yet run | ✓ |

Tested pool types so far: mdadm RAID 5 with ext4 (Debian 13) and XFS (Rocky 10), ZFS raidz1
(Ubuntu 24.04) and mirror (Ubuntu 24.04/26.04, Rocky 10, AlmaLinux 9), Btrfs raid1 and raid1c3.
Encrypted pools that unlock at boot are tested with `dev/lab/e2e-encrypt.sh`: LUKS2 on mdadm
RAID 1 with ext4 and quotas (Debian 12, Alpine), LUKS2 under Btrfs RAID 1 (Alpine), ZFS native
encryption (Ubuntu 24.04, Alpine). LVM thin is tested with `dev/lab/e2e-disks.sh` and
`dev/lab/e2e-iscsi.sh`, single-disk pools in `dev/lab/e2e-directory.sh`; ZFS through DKMS has no
test of its own yet.

Why ZFS is not recommended where it is compiled: the build takes minutes, and after a kernel
update the pool cannot be used until the module has been rebuilt for the new kernel (a Fedora
kernel can even be newer than the newest OpenZFS supports). Sources:
[OpenZFS: Debian](https://openzfs.github.io/openzfs-docs/Getting%20Started/Debian/),
[OpenZFS: RHEL-based](https://openzfs.github.io/openzfs-docs/Getting%20Started/RHEL-based%20distro/),
[OpenZFS: Fedora](https://openzfs.github.io/openzfs-docs/Getting%20Started/Fedora/).

## Services per system

Tested with `dev/lab/e2e-features.sh` (see [PROGRESS.md](../PROGRESS.md)). Where a service needs
something the distribution does not ship, Haznedar says so before changing anything.

| | WebDAV, SFTP, FTP/FTPS, S3, backup (restic), cloud sync (rclone), iSCSI, mDNS | Windows discovery (wsdd) | DLNA (minidlna) |
|---|---|---|---|
| Ubuntu 24.04, 26.04 | ✓ tested | ✓ (`wsdd-server`) | ✓ tested |
| Debian 12 | ✓ tested | ✓ (`wsdd`) | ✓ tested |
| Debian 13 | not yet run | — not packaged ([tracker](https://tracker.debian.org/pkg/wsdd)); Windows finds the server by name or address | not yet run |
| AlmaLinux 9, CentOS Stream 9 / RHEL family | ✓ tested (restic, rclone and minidlna come from EPEL, which Haznedar enables and removes again) | — not packaged | ✓ tested |
| AlmaLinux 8 | ✓ tested except backup and cloud sync: restic and rclone are not in EPEL 8, so those tasks are refused when saved, with that reason; SFTP after the admin adds the `Include` line (OpenSSH 8.0) | — not packaged | — not in EPEL 8 (refused with the reason) |
| Ubuntu 22.04 | ✓ tested | ✓ (`wsdd`) | ✓ tested |
| openSUSE Leap 16 | ✓ tested (with `kernel-default` and `open-iscsi`, as above) | ✓ | ✓ tested |
| openSUSE Tumbleweed | ✓ tested; iSCSI volumes need the full `kernel-default` (the minimal `kernel-default-base` lacks `target_core_file` and `target_core_iblock`) | ✓ | ✓ tested |
| Fedora 44 | ✓ tested | ✓ | ✓ tested |
| Rocky Linux 10 | ✓ tested (restic, rclone from EPEL) | — not packaged | not yet run |
| Arch Linux | ✓ tested (SFTP users get an SFTP-only shell listed in `/etc/shells`, as Arch's sshd PAM checks it, see [FS#21981](https://bugs.archlinux.org/task/21981.html)), except: iSCSI is not available (`targetcli-fb` is only in the AUR) | ✓ | needs an up-to-date system (Haznedar does not run `pacman -Syu` itself, see D10) |
