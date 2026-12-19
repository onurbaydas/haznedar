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
| Pools: mdadm RAID, ZFS, Btrfs, LVM thin, single disk, LUKS2 encryption | done; disk failures and replacements on all four RAID kinds; single disk fixed 2026-12-19 (it had never worked); encryption tested from 2026-12-19 (two bugs fixed) | `dev/lab/e2e-basic.sh`, `dev/lab/e2e-disks.sh`, `dev/lab/e2e-encrypt.sh` |
| Users and groups (system account + Samba password) | done | e2e |
| Shares: SMB (ACLs, recycle bin, Time Machine, previous versions), NFS (squash/mapping) | done | e2e: SMB from host, NFS from a client VM |
| Lab: throwaway VMs from cloud images, clean-uninstall snapshot diff | done | `dev/lab/lab.sh`, `dev/lab/snapshot.sh` |
| Web API, daemon (TLS, PAM, CSRF, TOTP, tokens, root-only socket for the CLI) | done | `go test ./internal/api`; e2e-install on 9 systems |
| Web interface (Svelte 5; overview, storage + pool wizard, shares, snapshots, users, activity, settings; English and Turkish, five machine-assisted translations; light/dark) | done | svelte-check; reviewed in headless Chrome (`dev/shots/shoot.mjs`), screenshots in `docs/assets/screenshots/` |
| Snapshots (ZFS, Btrfs): manual, hourly/daily/weekly/monthly schedules with retention, restore with a safety snapshot, Windows "Previous Versions" | done | `go test ./internal/snapshots`; `dev/lab/e2e-snapshots.sh` |
| Monitoring: open problems, e-mail/ntfy/Gotify/Telegram/Matrix/Pushover/Slack/Discord/JSON alerts with reminders and resolutions, scheduled SMART self-tests and scrubs (system schedules detected), Prometheus metrics | done | `go test ./internal/monitor`; `dev/lab/e2e-monitor.sh` |
| Brand: logo, colours (smoke + green, WCAG AA contrast checked) | done | `docs/brand/` |
| Documentation (install, usage, support matrix, architecture, features, security policy, contributing) | done | `docs/` |
| Pool disk changes, adopt, quotas, replication, backup, cloud sync, WebDAV, SFTP, FTP/FTPS, S3, iSCSI, discovery, DLNA, settings export/import, audit log; web pages for all of them | done on Ubuntu 24.04 and 26.04, Rocky 10 (ZFS), Debian 12 and 13, Fedora 44, openSUSE Tumbleweed, Arch (Btrfs), AlmaLinux 9 (mdadm + XFS); what is not yet run on a VM is listed in `docs/features.md` | `dev/lab/e2e-features.sh <vm> zfs|btrfs|mdraid` |
| Directory services (AD, LDAP), UPS (NUT) | AD and LDAP done against a Samba AD DC and OpenLDAP made in the lab; UPS done with NUT's dummy-ups driver (not yet with a real UPS) | `dev/lab/e2e-directory.sh ad|ldap`, `dev/lab/e2e-ups.sh` |
| Online demo (web UI with a pretend API, data captured from a lab VM and made anonymous), GitHub Pages, CodeQL, Scorecard, Prometheus alert rules (`contrib/`) | done | `npm run build:demo`, headless Chrome; `promtool check rules` in CI |
| One-command install (`install.sh` → `haznedar install`, recorded in the ledger), release builds (glibc 2.28) | done; v0.1.0 published | e2e-install; real `curl … | sh` from GitHub on Debian 12 |
| .deb and .rpm packages (program owned by the package, the rest by the ledger; removal refuses when it would need the package manager), signed apt/rpm repository on GitHub Pages | done; attached to releases from v0.3.0; repository built by `.github/workflows/repo.yml` | `scripts/packages.sh`; install, upgrade, removal and snapshot diff on Ubuntu 24.04, Debian 12, AlmaLinux 9, openSUSE Tumbleweed |

## Test log

| Date | System | Scenario | Result |
|---|---|---|---|
| 2026-12-06 | Debian 13 (cloud image, kernel 6.12) | e2e-basic: mdadm RAID 5 + ext4 | 10/10 |
| 2026-12-07 | Fedora 44 (SELinux enforcing) | e2e-basic: Btrfs raid1 (3 disks) | 10/10 |
| 2026-12-07 | Rocky Linux 10 (SELinux enforcing) | e2e-basic: mdadm RAID 5 + XFS | 10/10 |
| 2026-12-07 | Ubuntu 24.04 | e2e-basic: ZFS raidz1 | 10/10 |
| 2026-12-07 | Arch Linux (cloud image) | e2e-basic: Btrfs raid1 | 10/10 |
| 2026-12-07 | openSUSE Tumbleweed (Minimal-VM, SELinux enforcing) | e2e-basic: Btrfs raid1c3 | 10/10 |

| 2026-12-07 | Debian 12, Debian 13, Ubuntu 24.04, Ubuntu 26.04, Fedora 44, Rocky 10, AlmaLinux 9, Arch, openSUSE Tumbleweed | e2e-install: release binary via install.sh, PAM sign-in, API pool (recommended layout) + user + share, SMB, reboot, uninstall | 18/18 on each |
| 2026-12-07 | Debian 12 | `curl -fsSL …/releases/latest/download/install.sh \| sh` from GitHub, then uninstall | works, nothing left |
| 2026-12-07 | Debian 13 (Btrfs raid1), Ubuntu 24.04 (ZFS raidz1) | e2e-snapshots: take, list, scheduled run + prune, restore after deleting/changing files, safety snapshot, share removal removes its snapshots | 9/9 on each |
| 2026-12-07 | Debian 12 (Btrfs raid1), Ubuntu 26.04 (ZFS mirror), Ubuntu 24.04 (mdadm RAID 1 + ext4) | e2e-monitor: test e-mail, ntfy and JSON webhook; pool over 90 % → warning e-mailed and pushed, metrics, resolution; disk removed (ZFS offline, mdadm fail) → critical, urgent push, metrics, resolution on rebuild; scrub; system scrub schedule detected (Btrfs: none, ZFS: /etc/cron.d/zfsutils-linux, mdadm: mdcheck_start.timer); /metrics refused without a token; uninstall | all pass, system identical after uninstall |

| 2026-12-08 | Ubuntu 24.04 (ZFS mirror) | e2e-features: hot spare add/remove, 3-way mirror and detach, ZFS user quota, local replication full + incremental, restic backup + restore, WebDAV (owner, wrong password), FTPS (plain refused), SFTP (chroot, no shell, root unaffected), S3 service used by an rclone sync task, mDNS + WS-Discovery, DLNA, iSCSI volume logged in from the VM, settings export without secrets, audit log, uninstall | 25/25, system identical after uninstall |
| 2026-12-08 | AlmaLinux 9 (SELinux enforcing, mdadm RAID 1 + XFS) | WebDAV upload, FTPS, SFTP upload, mDNS; uninstall | all work; uninstall identical after the fixes below |
| 2026-12-08 | Ubuntu 24.04 (Btrfs raid1) | FTPS for a share user without a home folder; FTP off; uninstall | works, identical |
| 2026-12-08 | Debian 12 (Btrfs raid1) | e2e-features btrfs: device added (balance) and removed, quota reason shown, btrfs send replication full + incremental, restic 0.14 restore, WebDAV, FTPS, SFTP, S3 + rclone, mDNS + wsdd, DLNA, iSCSI file volume, export, audit, uninstall | all pass, identical |
| 2026-12-08 | Ubuntu 26.04 (ZFS mirror) | e2e-features zfs (wsdd from `wsdd-server`) | all pass, identical |
| 2026-12-08 | openSUSE Tumbleweed (Btrfs raid1, SELinux enforcing, OpenSSH 10.6, full `kernel-default`) | e2e-features btrfs | all pass, identical (after the fixes below) |
| 2026-12-08 | AlmaLinux 9 (mdadm RAID 1 + XFS, SELinux enforcing; restic, rclone, minidlna from EPEL) | e2e-features mdraid xfs: spare added and removed, XFS user quota, everything else as above except replication (needs ZFS or Btrfs) and wsdd (not packaged for RHEL) | all pass, identical (after the fixes below) |
| 2026-12-08 | Ubuntu 24.04 (ZFS mirror) | e2e-features zfs again with the engine changes below | all pass, identical |
| 2026-12-08 | Fedora 44 (Btrfs raid1, SELinux enforcing) | e2e-features btrfs | all pass, identical |
| 2026-12-08 | Rocky Linux 10 (ZFS mirror from the OpenZFS kmod repository, SELinux enforcing) | e2e-features zfs (no wsdd on RHEL) | all pass, identical (after the zfs.repo fix below) |
| 2026-12-08 | Arch Linux (Btrfs raid1) | e2e-features btrfs; SFTP refused with the reason (pam_shells), iSCSI refused (targetcli only in the AUR), DLNA refused until the system is updated (D10) | all pass, identical |
| 2026-12-08 | Ubuntu 24.04 | v0.2.0 from GitHub with the one-command installer; then a build with the cancel fix: uninstall cancelled (service running again, UI answers), uninstall confirmed | identical to the snapshot taken before the first feature test |
| 2026-12-09 | Debian 13 (fresh cloud-image VM, open-iscsi added before the baseline as on the other VMs) | e2e-features btrfs, NO_WSD | 24/24, identical |
| 2026-12-09 | Debian 13 cloud image under virt-install (docs/try-in-a-vm.md, steps 1–4 as written) | root password change at first login, v0.2.1 from GitHub, Btrfs RAID1 pool, user, share, SMB write from the desktop, uninstall, files still on the disks | works; the doc now says that Debian forces the password change, that the pool is not mounted after an uninstall, and that virt-install leaves a storage pool to remove |
| 2026-12-09 | Ubuntu 24.04, Debian 12, AlmaLinux 9, openSUSE Tumbleweed: .deb / .rpm 0.3.0 and 0.3.1 | apt/dnf/zypper install (service answers, unit runs /usr/bin/haznedar), upgrade 0.3.0 → 0.3.1, removal with a pool + user + SMB share set up (refused, nothing changed, service running again), `haznedar uninstall` then removal; install.sh install then the package over it (copy in /usr/local/bin removed, install.sh refuses afterwards) | identical to the snapshot before the install on all four (Debian family after `purge --autoremove`) |
| 2026-12-09 | Ubuntu 24.04 (apt), AlmaLinux 9 (dnf), openSUSE Tumbleweed (zypper): signed repository from `scripts/repo.sh`, served as files | wrong key refused (apt NO_PUBKEY, dnf "Bad GPG signature"); install 0.3.0, upgrade to 0.3.1 (on Ubuntu only haznedar upgraded: a first try with `apt upgrade` also upgraded cloud-init, whose files then differed); remove the package, the repository and the key | identical on all three |
| 2026-12-09 | Ubuntu 24.04, AlmaLinux 9, openSUSE Tumbleweed: the live repository at onurbaydas.github.io/haznedar (built by repo.yml) | the commands in docs/install.md#package-repository as written: key, repository, install 0.3.0, web interface answers, removal of package, repository and key | identical on all three |
| 2026-12-13 | macOS, headless Chrome, demo build | Select Brazilian Portuguese, reload, check dashboard labels, interpolated values and English fallback | passes. Both web builds and svelte-check pass. |
| 2026-12-13 | Ubuntu 24.04 arm64 VM | `make check`, web and demo builds, and PAM-tagged Go build | passes. Svelte reports no errors or warnings. |
| 2026-12-19 | Ubuntu 24.04, after the code-scanning fixes | install with the health check pinned to the state directory's certificate; sign-in sets `hz_session` with HttpOnly, Secure, SameSite=Strict; uninstall | works; identical |
| 2026-12-19 | Debian 12 (mdraid ext4), Ubuntu 24.04 (ZFS mirror), Debian 12 (Btrfs RAID 1), Debian 12 (LVM) | `dev/lab/e2e-disks.sh`: a disk pulled out of the running VM, a reboot with it missing, a new disk in its place, both disks replaced by larger ones one after the other and the pool grown, a third disk, a reboot; LVM: a disk added, a working disk replaced (pvmove), a reboot | all pass, data checksums intact at every step; identical after uninstall (LVM's own metadata backups of the kept volume group excepted) |
| 2026-12-19 | Arch (Btrfs raid1) | e2e-features btrfs with SFTP: the SFTP-only shell in /etc/shells, an upload as alice, no shell, root not affected (DLNA left out: the package database was out of date, D10) | all pass, identical |
| 2026-12-19 | Ubuntu 24.04 | `dev/lab/e2e-adopt.sh`: a ZFS pool, an mdadm RAID 1 with ext4 and a Btrfs on a hot-plugged disk, all made by the admin, adopted; ext4 quotas refused on the virtual kernel (no quota_v2), then on after the admin installed linux-modules-extra; a 50 MB limit enforced; a reboot | all pass, identical after uninstall (the admin's own package install excepted) |
| 2026-12-19 | Debian 12 (LVM thin) | `dev/lab/e2e-iscsi.sh`: a thin volume behind CHAP only (refused without CHAP and with a wrong secret), one for a named initiator with CHAP, 64 MB through and back, a reboot | all pass, identical |
| 2026-12-19 | Debian 12 | `dev/lab/e2e-ups.sh`: NUT with the dummy-ups driver; on mains, on battery at 60% (no shutdown), at 20% below the 30% chosen (upsmon shut the VM down by itself), restart, UPS off | all pass, identical |
| 2026-12-19 | Ubuntu 24.04 → Ubuntu 26.04 | `dev/lab/e2e-remote.sh`: ZFS replication over SSH (full and incremental), restic to an SFTP repository and a restore, rclone sync to an SFTP account; the target made by its admin | all pass, source identical |
| 2026-12-19 | Debian 12 with a Samba AD DC on Debian 13 | `dev/lab/e2e-directory.sh ad`: join, trust, domain users, a domain user signs in through winbind and writes to an SMB share from another machine, leave | all pass, identical (after the fixes below) |
| 2026-12-19 | Debian 12 with OpenLDAP (TLS) on Ubuntu 26.04 | `dev/lab/e2e-directory.sh ldap`: user and group through SSSD over ldaps, local accounts first, directory off | all pass, identical (after the fixes below) |
| 2026-12-19 | Arch | `packaging/aur` built with makepkg, installed, `haznedar install`, HTTPS answers, `haznedar uninstall`, `pacman -R` | identical |
| 2026-12-19 | Ubuntu 22.04 (ZFS mirror), AlmaLinux 8 (mdraid XFS), CentOS Stream 9 (mdraid XFS), openSUSE Leap 16 (Btrfs) | e2e-install and e2e-features with the release binary; on AlmaLinux 8 backup, cloud sync and DLNA must be refused (not in EPEL 8) and SFTP first refused, then used after the admin added the `Include` line | all pass, identical after uninstall (after the fixes below) |
| 2026-12-19 | Debian 11 | install attempt | not supported: LTS ended 2026-08-31 ([debian.org](https://www.debian.org/News/2026/20260831)); `bullseye-security` returned 404 for files its index listed |
| 2026-12-19 | AlmaLinux 8 (.rpm), Ubuntu 22.04 (.deb), Arch (AUR) | v0.3.1 packages: install, web interface answers, completion files in place, `haznedar uninstall`, package removal; the PKGBUILD with the release's checksums through makepkg | identical on all three (the first v0.3.1 build had failed: the rpm spec listed the completion files under %install; fixed, and CI now builds both packages) |
| 2026-12-19 | Alpine Linux 3.25 (tiny cloud image, OpenRC, musl) | e2e-install with the musl build: ZFS mirror (zfs-virt), sign-in with a system account (/etc/shadow), user, share, SMB, reboot, uninstall | 18/18, identical (after the fixes below) |
| 2026-12-19 | Alpine Linux 3.25 | e2e-basic: Btrfs raid1, then mdadm RAID 5 + ext4 (OpenRC mount scripts) | all pass on both, identical, share files intact |
| 2026-12-19 | Alpine Linux 3.25 | v0.3.2 from GitHub: `curl -fsSL …/releases/latest/download/install.sh \| sh` picks the musl build, service started, web interface answers, `haznedar uninstall` | works, nothing left |
| 2026-12-19 | Alpine 3.25; Debian 12; Ubuntu 24.04 | `dev/lab/e2e-encrypt.sh`: an encrypted pool that unlocks at boot, files, a reboot, destroy, uninstall. Alpine: LUKS2 on mdadm RAID 1 + ext4 with quotas, LUKS2 under Btrfs RAID 1, ZFS native encryption; Debian 12: LUKS2 on mdadm RAID 1 + ext4 with quotas; Ubuntu 24.04: ZFS native encryption | all pass, identical (after the fixes below: the first runs found two encryption bugs on every system) |
| 2026-12-19 | Alpine 3.25 (ZFS mirror) | e2e-features zfs: spare, 3-way mirror, ZFS quota, replication, restic backup and restore, WebDAV and S3 under supervise-daemon, FTPS, SFTP, rclone sync through S3, mDNS, WS-Discovery, DLNA, iSCSI zvol logged in from the VM | 25/25, identical (after the fixes below) |
| 2026-12-19 | Ubuntu 24.04 (ZFS mirror) | e2e-features zfs again with the OpenRC and encryption changes | 25/25, identical |

e2e-install checks: install answers on :8421; web interface and CSP header served; API refuses
without sign-in, with a wrong password and for non-admins; PAM sign-in of a real account in
sudo/wheel; CSRF token enforced; pool, user and share created through the API as jobs; SMB
write; CLI works through the daemon's socket; service and pool back after a reboot; after
`haznedar uninstall` the snapshot is identical to before (now also /usr/local, /var/lib/haznedar,
/run/haznedar, /etc/haznedar).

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
- Debian 13: the recommender chose ZFS, but only `zfsutils-linux` was installed and no module
  was ever built. ZFS on Debian now installs the running kernel's headers and `zfs-dkms`; and
  ZFS is no longer *recommended* where its module has to be compiled (D13).
- Rocky 10: the OpenZFS release package enables the DKMS repository, which needs `dkms` from
  EPEL. The RHEL family now uses the kABI-tracking kmod repository (D14).
- Fedora 44: `smartmontools` pulls in `smartmontools-selinux`; removing its module rebuilds the
  binary policy with different bytes although the module set is the original again. When the
  module set equals the one before the install, the original compiled policy is restored (D15).
- `releases/latest` on GitHub ignores pre-releases: release 0.x as regular releases.
- Removing a pool with "destroy data" ran `zpool destroy` after the step that forgets the pool
  had already exported it: destroy now runs first, forgetting last; the export undo tolerates a
  pool that no longer exists.
- The disk refusal message read "it ZFS pool member": reasons are shown as they are now.
- Lab: filling a test pool with real data filled the lab host's disk and paused every VM; the
  test reserves space instead (fallocate, ZFS refreservation), which writes nothing.
- Btrfs restore copied nothing when a changed file kept its size and modification second:
  restore uses `rsync --checksum`.
- ZFS shows pool members as partitions (`…-part1`), the pool record lists whole disks: removing
  a spare left the disk in the record. Members are mapped to their disk; a removed disk's ZFS
  label and partition table are cleared (and the kernel re-reads it), so it shows as free.
- A disk of a mirror was "removed" with `zpool remove`, which only takes whole groups, spares,
  cache and log devices: mirror disks leave with `zpool detach`, and only while two working
  copies remain. Attaching to a mirror takes the mirror's name ("mirror-0").
- Ubuntu 24.04 splits wsdd's service into `wsdd-server`; Debian 12 ships it in `wsdd`; Debian 13
  has neither (wsdd left testing before the release: tracker.debian.org/pkg/wsdd). The package is
  chosen at run time, with a clear message where there is none.
- rclone with `--stats 0` prints no summary at all: a long interval prints it once, at the end.
- rclone has no per-remote setting to accept a self-signed certificate: Haznedar keeps its own
  option and passes `--no-check-certificate` for that account.
- targetcli's session view does not name the target, only the backstores: sessions are matched
  by the volume's backstore.
- A share needed SMB or NFS: shares can now serve WebDAV, FTP, SFTP or S3 only.
- RHEL: `useradd` creates an empty mailbox (CREATE_MAIL_SPOOL=yes) that `userdel` keeps; undoing
  a user now removes that empty mailbox. Undoing a user that is already gone counts as done.
- `usermod`/`userdel` refuse while the user is connected (FTP, SFTP): see D20; uninstall says
  which change is left and is simply run again.
- Lab: repeated feature runs grew one VM's disks by 10 GB and filled the lab host's disk; the
  test disks were recreated empty and the VMs resumed.
- The layout text claimed Btrfs raid1 on 3 disks survives 2 failures (that is mdadm/ZFS
  mirroring): the explanation now depends on the pool type (Btrfs raid1 = two copies).
- Btrfs replication refused every destination folder (the check only allowed ZFS dataset
  names); absolute folders are accepted now.
- restic before 0.16 has no `restore ID:folder` (it came in 0.16.0, restic issue #3871; Debian
  12 has 0.14): older restic restores into a staging folder and the share's folder is moved into
  place; only the empty folders that led to it are removed.
- `setfacl -R` went into Btrfs's read-only `.snapshots` (and would follow nothing else, but
  `find` would follow symbolic links' targets): share-wide ACL changes skip `.snapshots`, `.zfs`
  and symbolic links, and give files the access entries without the folder-only defaults.
- mdadm refuses `/dev/disk/by-id/md-uuid-…` as the array name in manage mode ("too long"): it
  gets the kernel device (`/dev/md127`). A spare taken out of an array has its md label cleared.
- `repquota` leaves out users who use nothing yet, even with a limit: it runs with `-v`.
- Turning on ext4/XFS quotas recorded "mount the pool again" as a lasting undo, which later ran
  while the pool was being destroyed: it is now a rollback-only step (`Tx.OnFailure`).
- SELinux: `/usr/local/lib` is `lib_t`, so systemd ran the S3 gateway confined as `init_t` and
  it could not write to the share: the program lives in `/usr/local/sbin` (`bin_t`).
- AlmaLinux 9's EPEL minidlna package leaves `/var/cache/minidlna` owned by root and minidlna
  stops at once: the folder is given to minidlna, and back on uninstall.
- openSUSE keeps `sshd_config` in `/usr/etc/ssh`; OpenSSH 10.6 prints `sshd -T` keywords in
  their written case (`ChrootDirectory`): both are read now.
- openSUSE's `kernel-default-base` has no `target_core_file`/`target_core_iblock`: creating an
  iSCSI volume says so (install `kernel-default`) instead of targetcli's "Invalid argument".
- smbd registers with Avahi over D-Bus and started avahi-daemon again while it was being
  stopped ("Job canceled"): stops use `--job-mode=replace-irreversibly`.
- Package removal scripts change files too: nss-mdns creates `/etc/nsswitch.conf` on openSUSE
  and edits it again when removed; xml-common takes its entries out of `/etc/xml/catalog` and
  rpm keeps the file as `catalog.rpmsave`. /etc is also scanned right before a removal: what was
  still as the install left it is put back even after the removal scripts changed it, and an
  `.rpmsave` of a file the install created is removed.
- openSUSE's smb.service turns on `samba_enable_home_dirs` (persistently) when it first starts,
  and `setsebool -P` rewrites the whole `booleans.local`: SELinux booleans are tracked one by one
  around every package install and first service start, and switched back with the line they
  added removed (D21).
- Rocky 10: deleting the last ZFS pool removed `zfs-release` before Haznedar's edit of
  `zfs.repo` (kmod instead of DKMS) was undone, and rpm kept the edited file as `.rpmsave`. A
  shared resource's own later changes are now undone with it, newest first.
- Arch's sshd PAM stack checks `/etc/shells` (pam_shells) and Haznedar's users have `nologin`:
  SFTP with a password cannot work there. Haznedar first refused SFTP there with the reason.
  Since 2026-12-19 SFTP users get a shell of their own, `/usr/local/libexec/haznedar/sftp-only`,
  which refuses every session as nologin does and is the only line added to /etc/shells
  (nologin stays unlisted, as Arch's maintainers want: bugs.archlinux.org FS#21981); sshd never
  runs it, as `ForceCommand internal-sftp` runs inside sshd. The old shell comes back on
  uninstall.
- Disk changes, found by pulling disks out of running lab VMs (2026-12-19):
  - mdraid: replacing both disks by larger ones never grew the array (`mdadm --grow
    --size=max` was missing); a second replace overwrote the first one's record; a failed
    replace left the new disk in the array as a spare; the file system was "grown" every five
    minutes without growing.
  - ZFS: larger disks were not used after the resilver. `zpool online -e` must name the whole
    disk when ZFS partitioned it itself (with the partition it fails: "unable to read disk
    capacity"), and Linux reports no expandsize for it, so the monitor grows a pool once, when a
    replacement it started has finished.
  - Btrfs: a missing disk was not seen (btrfs-progs 6 prints "MISSING" in capitals), and a
    pool with a missing disk is not mounted at boot at all. Haznedar now says so ("mount it
    degraded, then replace the disk") and offers a one-time degraded mount; the mount unit is
    not changed, so a pool never runs degraded at boot without anyone deciding it.
  - The uninstall now calls sync before it returns: in the lab a power cut right after an
    uninstall brought the removed state directory back.
- Lab: Arch mounts its EFI partition on demand (`/efi` automount, 2-minute idle timeout); the
  snapshot lists an automount point once, mounted or not.
- `haznedar uninstall` stopped the service before asking for confirmation, and an answer of
  "no" left it stopped (found trying v0.2.0 on Ubuntu 24.04). A cancelled uninstall now starts
  the service again.
- Lab: the host went to sleep for 17 hours in the middle of two runs. After the wake-up the
  guests' clocks jumped ahead, so a running `apt-get install samba` hit the 30-minute command
  limit (exit -1) and sessions had expired. Not a Haznedar bug; worth knowing: the next user
  creation after that installed samba normally, and the ledger was consistent.
- Lab: a Debian 13 uninstall comparison showed a new kernel and `apt-listchanges.timer`
  disabled; both came from Debian (unattended-upgrades, and apt-listchanges turning off its own
  initialisation timer), not from Haznedar.
- Phones: wide tables made pages wider than the screen; they now scroll inside their panel.
- Found by the 2026-12-19 VM runs:
  - Single-disk pools were never created: the file system step got the RAID array's device,
    which a single disk does not have, and mkfs ran without one.
  - An uninstall that could not undo one change still undid Haznedar's own installation (the
    oldest change), leaving the system without the program that could finish the job. Haznedar
    itself is now undone only when everything else was.
  - Debian's realmd asks PackageKit whether libnss-winbind and libpam-winbind are installed; a
    server without PackageKit could not join a domain at all. Haznedar writes the files to check
    into /etc/realmd.conf when the admin has none.
  - A failed join left "realm leave" in the ledger, which failed because there was nothing to
    leave: it now leaves only a realm the server is in.
  - SSSD on Debian (libldap with GnuTLS, no /etc/ldap/ldap.conf) trusted no certificates, so
    ldaps:// failed although the admin's CA was in the system trust: sssd.conf names the
    system's CA bundle.
  - sss was put before files in nsswitch.conf; it now comes after the existing sources.
  - Ubuntu's virtual kernel has no quota_v2: `tune2fs -O quota` worked and the next mount of
    the pool failed. ext4 quotas are now refused there, changing nothing, with the package to
    install.
  - udev had not probed a file system on a disk plugged in after boot, so it was not offered
    for adoption: such disks are probed with `blkid -p`.
  - A volume open to any initiator with the CHAP secret has no ACLs, and targetcli shows no
    session for it: the kernel's dynamic_sessions in configfs are read too.
- Found on older releases (2026-12-19):
  - util-linux 2.32 (RHEL 8 family) has no PATH or PTTYPE column in lsblk, so no disk was
    listed: a third lsblk attempt with the old columns, and blkid for the partition table.
  - EPEL 8 packages neither restic, rclone nor minidlna: backup and sync tasks and DLNA are
    refused when saved there, with that reason, instead of failing when they run.
  - OpenZFS's kABI kmod packages need kernel symbols that CentOS Stream's newer kernels do not
    keep: ZFS is built with DKMS there.
  - Leap 16's targetcli needs python3-curses, which it does not pull in.
  - fontconfig (pulled in by minidlna) writes /usr/local/share/fonts/.uuid; /usr/local is now
    watched as /etc is, and what package scripts wrote there is undone.
  - openSUSE's nss-mdns copies /etc/nsswitch.conf to /etc/nsswitch.confbak when it is removed;
    when the install created nsswitch.conf, that copy goes too.
  - The S3 gateway read its certificate through LoadCredential=, which systemd 239 (RHEL 8
    family) does not know (it came in 247), so the gateway did not start there. The unit now
    copies the certificate into the service's runtime directory as it starts.
  - OpenSSH 8.0 (RHEL 8 family) does not include /etc/ssh/sshd_config.d: SFTP is refused with the
    line the admin has to add. Haznedar does not add it: sshd keeps the first value it reads, so
    an Include at the top would put Haznedar's settings before the admin's own, which is the
    admin's call to make.
- Lab: NUT's dummy-ups applies `ignorelb` when the status line is read, with the charge it has
  at that moment, so the test writes the charge first. Cloud images allow no SSH passwords,
  so the SFTP target's admin allows one for its account. A Samba DC has to install its packages
  before it takes over DNS from systemd-resolved.
- Alpine 3.25 (OpenRC, musl, busybox):
  - busybox `lsblk` has no `-J`, and `findmnt` and `wipefs` are missing: Haznedar installs
    `lsblk`, `findmnt`, `wipefs` and `blkid` as a recorded step of its own install.
  - No `useradd`: the `shadow` package is installed (recorded) the first time an account is made;
    accounts are removed with `userdel`, or busybox `deluser` where shadow is absent.
  - The ZFS module comes per kernel flavour (`zfs-virt`, `zfs-lts`), and pools were not imported
    after a reboot until `zfs-import` and `zfs-mount` were enabled (owned by the shared zfs package).
  - mdev creates no `/dev/disk/by-id/md-uuid-*` links and no init script assembles arrays without
    `ARRAY` lines in /etc/mdadm.conf. Using `mdadm-raid` was tried and rejected: stopping it at
    uninstall stops every array, the admin's included. Each pool gets its own OpenRC script
    (`haznedar-pool-<name>`) that assembles only its array by UUID (or activates its volume group,
    or loads btrfs and scans) and mounts by file system UUID.
  - The install created /var/log/haznedar.log without recording it; now recorded.
  - Lab: tiny-cloud leaves accounts locked (`!`), and Alpine's sshd (no PAM) refuses keys for
    them; the lab sets `*` instead. Lab SSH runs with BatchMode so it never asks for a password.
- Encryption had no lab test until `dev/lab/e2e-encrypt.sh` (2026-12-19); its first runs found:
  - Destroying an encrypted mdadm pool failed: LUKS sits on the array, but the array was stopped
    before LUKS was closed (device busy), and the comment said the reverse. LUKS is closed first.
  - An encrypted ZFS pool that unlocks at boot stayed locked after a reboot on Ubuntu 24.04:
    Ubuntu masks `zfs-load-key.service`, and the mount generator loads keys only with a
    `zfs-list.cache`. Each such pool now gets `haznedar-zfs-key-<pool>.service` (before
    `zfs-mount`), which loads only its key. On Alpine, `zfs-load-key` is enabled instead.
- OpenRC (Alpine), found by the feature test:
  - vsftpd reads `/etc/vsftpd/vsftpd.conf` there, not `/etc/vsftpd.conf`; and PAM comes only as
    vsftpd's dependency, with no shared stack to include: the FTP PAM file uses `pam_unix`
    directly where none of common-auth, password-auth or system-auth exists.
  - Disks of a destroyed pool kept their old partitions in the kernel (no udev to reread the
    table), so ZFS labels inside them still showed: the partitions are wiped too and the table
    reread.
- The quota tools package is `quota-tools` on Arch (and Alpine), not `quota` (checked on
  archlinux.org); quotas there had never been asked for in a test (Arch is tested with Btrfs).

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

### D16 — Packages own the program; the ledger owns everything else
The .deb and .rpm contain only `/usr/bin/haznedar`, the man page and documentation. Their
post-install script runs `haznedar install`, which sees that it runs from `/usr/bin`, does not copy
itself, and records the PAM file, the unit and the port as before (and removes a copy install.sh
made earlier). The pre-removal script runs `haznedar uninstall --package`. dpkg and rpm hold their
lock while those scripts run, so apt, dnf and zypper cannot be called from them: when the ledger
holds packages Haznedar installed, or settings of features, the removal stops before changing
anything and says to run `haznedar uninstall` first. `smartmontools` is a recommended package
instead of a ledger change for the same reason. Built with dpkg-deb (Debian 12) and rpmbuild
(AlmaLinux 8) in containers, without third-party packaging tools.

### D17 — Signed package repository on GitHub Pages, rebuilt from the releases
The maintainer chose GitHub Pages as the host. `scripts/repo.sh` builds the apt repository with
apt-ftparchive (signed `InRelease` and `Release.gpg`) and the rpm-md repository with rpmsign and
createrepo_c (signed packages and `repomd.xml.asc`, key also as `repomd.xml.key` for zypper).
It rebuilds both from the packages of every release each time, so nothing has to be kept in
step by hand. Already signed rpm files are taken from gh-pages, which keeps their bytes the same
and stops the branch from growing on every run. The key is RSA 4096, not Ed25519, because rpm on
RHEL 8 cannot check EdDSA signatures. It has no expiry date, and its revocation certificate is
kept by the maintainer. The private key exists only as the Actions secret `REPO_SIGNING_KEY` and in
the maintainer's backup. Fingerprint: 5F64B29664D7AF427F4234D59C205C8248753306.

### D18 — Code scanning: fix what is real, and add a second line of defence where the finding is not
What happened to each CodeQL and Scorecard finding (2026-12-19):
- **Path injection.** Every name from the API (share, iSCSI volume, pool) is checked against a
  pattern before it becomes part of a path, so no finding was exploitable. CodeQL cannot see checks
  made in another function. So the engine and atomicfile now refuse relative paths and paths
  containing "..", whatever the caller checked; share names may no longer contain "..". Tests:
  `TestTraversalIsRefused` and the fuzz test `FuzzShareNameStaysInPool`.
- **Command injection.** sysrun runs an argument list with no shell. ssh arguments are quoted for
  the remote shell; `TestQuoteSurvivesTheShell` and `FuzzQuote` pass them through a real `sh`. A
  target that ssh would read as an option is refused in `Command` as well as in `Validate`.
- **Session cookie.** It was Secure only when the daemon itself terminated TLS. It is now always
  Secure, which is also right behind a TLS reverse proxy.
- **Install health check.** It no longer skips certificate checks. It accepts exactly the
  certificate in the state directory (pinned).
- **Workflows.** Actions are pinned by commit, kept current by Dependabot. Top-level token
  permissions are read-only; contents: write is given only to the jobs that publish (release,
  gh-pages).
- **Not changed, with reasons in the dismissal:** the SHA-256 of file contents (change detection,
  not password storage); the screenshot script that talks to a local self-signed daemon
  (dev/shots, not shipped); job-level contents: write where publishing needs it.

### D12 — Haznedar installs itself through its own ledger
`haznedar install` copies the program to /usr/local/bin (no package manager writes there), writes
/etc/pam.d/haznedar and the systemd unit (or OpenRC script), enables it and opens 8421/tcp, all
as recorded changes of the owner `core`. `haznedar uninstall` therefore removes Haznedar itself
with the same machinery and the same guarantees as everything else, then deletes its state
directory. Alternatives: distribution packages (deb/rpm/…) — one per family and version to build,
sign and host, and they would still not undo what Haznedar did at run time; a shell installer
that writes the files — its changes would not be in the ledger. The unit is enabled but started
only after the install transaction has released the state lock the daemon needs; a first install
whose service does not answer is undone completely. Release binaries link only libc
(GLIBC_2.3.2 symbols) and libpam, built in AlmaLinux 8, so one binary per architecture serves
every glibc distribution. A second build per architecture, made in Alpine, serves musl (D22).

### D13 — ZFS is recommended only where its module is prebuilt
Ubuntu ships zfs.ko with its kernels and OpenZFS ships kABI kmods for RHEL, so ZFS is the
recommended pool there. On Debian and Fedora the module is compiled by DKMS: minutes of
building, and a kernel update can leave the pool unusable until it is rebuilt (Fedora kernels
can even be newer than OpenZFS supports). There the recommendation is Btrfs, and ZFS stays one
click away with that explained in the wizard.

### D14 — RHEL family: OpenZFS kmod repository
As in the OpenZFS RHEL guide: zfs-release is installed (recorded), and its repository file is
switched from `[zfs]` (DKMS) to `[zfs-kmod]` as a recorded edit owned by the repository, so it is
put back before zfs-release is removed and rpm leaves no .rpmsave.

### D15 — SELinux policy outputs are compared by module set, not bytes
Building the binary policy is not byte-reproducible. After a package removal, if
`semodule --list-modules=full` equals its state before the install, the compiled files
(/etc/selinux/…, /var/lib/selinux/*/active/*) are restored to their original bytes and the
policy reloaded. If the module set differs (the admin added a module meanwhile), nothing is
forced.

### D16 — Monitoring: Haznedar's own checks, the system's own scrub schedules, no extra daemons
Alternatives weighed: smartd (smartmontools) for SMART alerts, ZED (ZFS event daemon),
mdadm --monitor, and a Prometheus node exporter. Each covers one layer with its own mail
configuration, and smartd/ZED would be more services to install, configure and undo. Haznedar
instead reads what it already reads for the web interface (pool status, `smartctl -j`) every
five minutes (SMART every 30, with `-n standby` so sleeping disks stay asleep), keeps a list of
open problems keyed so that the same problem is not announced twice, and sends through its own
channels (SMTP with Go's net/smtp; ntfy, Gotify, Slack-compatible, Discord and JSON webhooks).
Nothing is installed for it and nothing is written outside the state directory.

Self-tests and scrubs run from the daemon at night. The distributions already schedule some
checks, read from their packages: mdadm ships `mdcheck_start.timer` (Debian 13, Ubuntu,
openSUSE; enabled), `raid-check.timer` (RHEL family, Fedora; enabled by preset) or
`/etc/cron.d/mdadm` (Debian 12); zfsutils-linux on Debian/Ubuntu ships `/etc/cron.d/zfsutils-linux`
(scrub on the second Sunday of the month, opt-out per pool with `org.debian:periodic-scrub`);
nothing scrubs Btrfs by default (Arch's `btrfs-scrub@.timer` and openSUSE's btrfsmaintenance are
off or absent). Haznedar does not scrub a pool the system already scrubs, and says which unit
does. smartctl's JSON field names for self-test logs were read from smartmontools' source
(ataprint.cpp, nvmeprint.cpp).

### D17 — Replication, backup and sync: three tools for three jobs, run by Haznedar's scheduler
Replication uses the file system's own send/receive (ZFS, Btrfs): exact, incremental, keeps
snapshots and permissions, and needs nothing on the other side but the same file system and SSH.
The other server's host key is shown with its fingerprints and must be accepted once
(StrictHostKeyChecking=yes afterwards); Haznedar has its own SSH key in its state directory.
Backups use restic (BSD-2-Clause): encrypted, deduplicated, many back ends, a stable JSON
interface (`--json`) and exit code 3 for "some files could not be read". Cloud sync uses rclone
(MIT) for the widest set of cloud services. borg was weighed against restic: it needs borg on the
remote side and has fewer back ends. Tasks run from the daemon (no cron or systemd timers to
undo), one at a time per task, with the last 50 runs and the end of each log kept.

### D18 — S3 is the Versity Gateway
Weighed: MinIO (its community edition was archived in 2026 and it stores objects in its own
format), Garage (AGPL, its own storage format: the files are not visible in the share), SeaweedFS
(a cluster system), and the Versity Gateway (Apache-2.0, `posix` back end: buckets are plain
folders and objects plain files, so the same data stays reachable over SMB). Haznedar downloads a
pinned release (1.12.0) and checks it against the SHA-256 sums published with it, runs it as its
own system account with an ACL on the chosen share, and hands it Haznedar's TLS certificate with
systemd's LoadCredential. Verified on Ubuntu 24.04: `--cert/--key` serve HTTPS, rclone reads and
writes through it.

### D19 — WebDAV is built in
Apache or nginx WebDAV would write as their own service account, so files would not belong to
the person who wrote them and share permissions would not apply. Haznedar serves WebDAV with
golang.org/x/net/webdav (BSD-3-Clause) as a separate small service (`haznedar webdav`), signs
people in with PAM, and runs every request on a locked OS thread whose file-system user and
groups are switched to the signed-in user (setfsuid/setfsgid/setgroups), so the kernel checks the
share's ACLs. Verified: files are owned by the user, a file the user may not read is refused, a
user without access to the share gets 403.

### D22 — musl: password sign-in from /etc/shadow with crypt(3)
Alpine has no PAM in its base system, and linking Linux-PAM into a musl binary would add a
package to every install. The musl build (`-tags shadow`) reads the account's line in /etc/shadow
and checks the password with musl's crypt (SHA-512, SHA-256, bcrypt, MD5 hashes); locked,
expired and must-change accounts are refused, the comparison is constant-time. Directory accounts
(SSSD, winbind) are therefore not usable for sign-in on Alpine. The glibc build keeps PAM.
On OpenRC, Haznedar's own services (S3, WebDAV) get OpenRC scripts run by supervise-daemon,
logging to syslog; each pool's script also opens its LUKS layers from the key file and carries
the quota mount options.

### D21 — SELinux booleans are tracked per boolean, not per file

`setsebool -P` rewrites the policy store's `booleans.local` with every persistent boolean, so a
whole-file backup taken by one change would undo another's. Haznedar reads `getsebool -a` and
the file's lines before and after each package install, first service start and its own
switch (`Tx.SetBool`). Undo switches each boolean that is still as it was left back with `-P`
(so the compiled policy matches), removes the line if there was none, and the file if it did
not exist and holds no entries. Alternatives: semanage boolean -d (not installed on openSUSE by
default), keeping a copy of the file (loses an admin's later `setsebool -P`).

### D20 — FTP users without a home folder get an empty one, not a changed account
vsftpd refuses a sign-in when it cannot enter the user's home folder, even with `local_root`
and `chroot_local_user` (seen on Ubuntu 24.04: "500 OOPS: cannot change directory:/home/alice").
Share users are created without a home folder. Changing the account (`usermod -d`) fails while the
user is connected; so Haznedar creates the missing folder (empty, root-owned), records it per
user and removes it when the user leaves the FTP list or FTP is turned off.
