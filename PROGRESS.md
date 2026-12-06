# Haznedar — progress and decisions

This file is the project's working memory: what is done, what is being worked on, and every
decision with the alternatives that were weighed. It is updated with every change. Nothing in
the "Supported" column of any table here or in `docs/` is written before it was tested on a
real (virtual) machine; the test that proves it is named next to it.

## Status

| Area | State | Proof |
|---|---|---|
| Transaction engine (ledger, rollback, crash recovery, reference-counted shared resources, uninstall) | done | `go test ./internal/engine` |
| Platform layer (os-release, apt/dnf/zypper/pacman/apk, systemd/OpenRC, firewalld/ufw) | written, unit tested | `go test ./internal/platform`; VM matrix below |
| Disks (lsblk inventory, safety classification), SMART | done | unit tests on real lsblk output; VM |
| Pools: mdadm RAID, ZFS, Btrfs, LVM thin, single disk, LUKS2 encryption | written; mdadm tested on Debian 13 | `dev/lab/e2e-basic.sh` |
| Users and groups (system account + Samba password) | done | e2e |
| Shares: SMB (ACLs, recycle bin, Time Machine, previous versions), NFS (squash/mapping) | done | e2e: SMB from host, NFS from a client VM |
| Lab: throwaway VMs from cloud images, clean-uninstall snapshot diff | done | `dev/lab/lab.sh`, `dev/lab/snapshot.sh` |

## Test log

| Date | System | Scenario | Result |
|---|---|---|---|
| 2026-12-06 | Debian 13 (cloud image, kernel 6.12) | e2e-basic: mdadm RAID 5 + ext4 | 10/10 |
| 2026-12-07 | Fedora 44 (SELinux enforcing) | e2e-basic: Btrfs raid1 (3 disks) | 10/10 |
| 2026-12-07 | Rocky Linux 10 (SELinux enforcing) | e2e-basic: mdadm RAID 5 + XFS | 10/10 |
| 2026-12-07 | Ubuntu 24.04 | e2e-basic: ZFS raidz1 | 10/10 |
| 2026-12-07 | Arch Linux (cloud image) | e2e-basic: Btrfs raid1 | 10/10 |
| 2026-12-07 | openSUSE Tumbleweed (Minimal-VM, SELinux enforcing) | e2e-basic: Btrfs raid1c3 | 10/10 |

e2e-basic checks: pool online; share created; a failing change leaves the system exactly as
before it (snapshot diff); SMB write from another machine; wrong SMB password refused; NFS
read/write from a client VM; pool online and SMB served after a reboot; after uninstall the
system is identical to before the install (packages, every file in /etc by hash, unit files,
running services, mounts, firewall, /srv and /mnt, users and groups); the share's files are
intact on the pool.

### Bugs the VM tests found (and their fixes)
- mdadm named the array `hz-deb13:data` after reboot (initramfs host name differs): arrays are
  created with `--homehost=any` and addressed by `/dev/disk/by-id/md-uuid-…`.
- A new RAID 5 was reported "degraded" while mdadm built it: reported as "rebuilding" now.
- Uninstall left the pool mounted: units Haznedar defines get an owned enable record written
  after the unit file, so undo stops the unit before deleting its file.
- Debian package scripts create system accounts (`_rpc`, `statd`, `sambashare`) and keep them
  on purge: Haznedar records accounts that appear during an install and removes them with the
  packages.
- Debian's mdadm purge leaves `mdmonitor.service` running: after removing packages, running
  units whose unit file is gone are stopped.
- NFS with `all_squash` mapped clients to `nobody`, who has no access: a "map everyone to user"
  option (anonuid/anongid) was added.
- SELinux (Fedora, Rocky, openSUSE): a new file system's root is `unlabeled_t` and smbd cannot
  enter it: pools are `restorecon`-ed after mounting.
- Arch ships no smb.conf: Haznedar writes a minimal one (shared, removed with the last user of it).
- Arch: `pacman -Syu` replaced the kernel under the running system and nfsd could no longer
  load. Haznedar no longer upgrades Arch systems; it installs from the current package
  database and asks the admin to upgrade first when that fails (D10).
- openSUSE Minimal-VM runs `kernel-default-base` without md/RAID drivers: a kernel-module
  check now explains this before anything is changed.
- nfs-server pulls in rpcbind, rpc-statd, nfsdcld and the rpc_pipefs mount: units that become
  active when Haznedar starts a service are recorded and stopped with it.
- dnf imports repository signing keys (`gpg-pubkey`) into the rpm database: they are tracked by
  version and removed.
- openSUSE's smb.service sets SELinux booleans and writes /etc/samba/selinux-shares at every
  start; package scripts edit /etc on several systems: Haznedar fingerprints /etc around every
  package install and first service start and restores what is still as those scripts left it.
- semanage rebuilds the binary SELinux policy (not byte-identical to the distribution's): the
  policy files are kept as one shared resource and restored, then `load_policy`, when the last
  label is removed. A failing change restores them through rollback-only snapshots.

## Decisions

Each decision: what, alternatives, why. Sources are linked where a fact was looked up.

### D1 — Language and shape: one Go binary with the web UI embedded
- **Alternatives:** Python (Cockpit plugins, OMV's backend), Node.js (CasaOS UI side), Rust,
  PHP (OMV's UI layer, Webmin's Perl).
- **Why Go:** a single static binary needs no runtime on the host, which is requirement 1
  (do not change the OS): no Python version conflicts, no node_modules, no system libraries
  beyond libc (PAM is the only cgo dependency, behind a build tag). Cross-compiles to amd64 and
  arm64. The quality bar (VirtoMir) uses the same shape, so tooling, CI and conventions carry
  over. Rust would also work but slows iteration with no gain for a control plane that
  mostly runs commands and writes files.

### D2 — No database; JSON state files written atomically
- **Alternatives:** SQLite, etcd/bolt, TrueNAS-style config database.
- **Why:** the state is small (shares, users, schedules), must survive power loss, and must be
  readable by an admin with `cat` when things go wrong. Atomic rename + fsync gives crash
  safety. Removing `/var/lib/haznedar` removes all of it.

### D3 — The ledger: every host change is a recorded, undoable record
- **Problem:** requirements 1 (remove cleanly, never break the admin's configuration) and 4 (a
  failed flow never leaves things half done) are the same problem.
- **Alternatives:** (a) per-feature uninstall scripts (OMV, Webmin modules: drift and leftovers);
  (b) snapshot `/etc` (etckeeper-style: restores unrelated admin changes too); (c) take over
  the OS like TrueNAS/Unraid (violates requirement 1).
- **Decision:** a ledger of typed records (file, line, dir, package, service, port, exec,
  need). Records are written *before* the change (pending) and completed after it, so a crash
  can be rolled back at the next start. Shared resources are reference counted through `need`
  records. Packages are recorded with the exact set of dependencies they brought (installed set
  diff), and removed only if the package manager says nothing else needs them now. Files the
  admin edited after Haznedar wrote them are saved as `*.haznedar-save` instead of being lost.
  Records that hold user data (`Keep`) are never undone by uninstall.

### D4 — Never edit the admin's main configuration files beyond one include line
- Samba: `include = /etc/samba/haznedar.conf` in `[global]` of smb.conf, everything else in
  Haznedar's own files. NFS: `/etc/exports.d/haznedar.exports` (read by `exportfs -ra`). APT
  repositories: own `.sources` files. Mounts: systemd `.mount` units, never `/etc/fstab`.

### D5 — License: AGPL-3.0-or-later
- Same as the quality bar (VirtoMir). Protects a network service from closed forks. Compatible
  with the GPL tools it drives (it calls them as programs, links none of them).

### D6 — Samba: one include line at the end of smb.conf
- The include must be the *last* line: placed after `[global]` it would pull the admin's
  following global parameters into Haznedar's last share section. Samba allows `[global]`
  to be reopened, so Haznedar can still add global parameters from its own file.

### D7 — Arrays and file systems are mounted by UUID with systemd mount units (`nofail`)
- `/etc/fstab` is the admin's; device names change; a missing disk must not stop the boot.

### D8 — Share folders are ZFS datasets or Btrfs subvolumes when possible
- Per-share snapshots, quotas and "Previous Versions" need a dataset/subvolume boundary.
  On ext4/xfs pools a share is a folder.

### D9 — Share permissions are POSIX ACLs on the folder, mirrored in Samba
- Alternatives: per-share Unix groups (TrueNAS-style group juggling), Samba-only permissions
  (do not apply to NFS, SFTP or local processes). ACLs work for every protocol; Samba's
  `valid users`/`write list` add a second, protocol-level check.

### D10 — On Arch, Haznedar does not upgrade the system
- Arch supports only full upgrades. A full upgrade replaces the running kernel (modules stop
  loading until a reboot) and cannot be undone, which conflicts with requirement 1. Haznedar
  installs with `pacman -S --needed` from the current database; if packages are no longer
  available there it tells the admin to run `pacman -Syu` (and reboot) first.

### D11 — Side effects of package scripts and service start-up are tracked, not assumed away
- A clean uninstall cannot rely on packages cleaning up after themselves (Debian keeps system
  accounts by policy, openSUSE's Samba sets SELinux booleans at start). Haznedar fingerprints
  /etc (and the account lists) around each install and first start, and on removal restores
  every file that is still exactly as the script left it. A file changed again since is left
  alone (it is someone else's change now).
