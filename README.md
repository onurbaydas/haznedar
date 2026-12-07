<p align="center"><img src="docs/assets/logo.svg" alt="Haznedar" width="320"></p>

<p align="center"><b>Storage manager for the Linux you already run.</b><br>
<a href="docs/install.md">Install</a> · <a href="docs/support.md">Supported systems</a> · <a href="docs/usage.md">Using it</a> · <a href="docs/architecture.md">How it works</a> · <a href="SECURITY.md">Security</a></p>

<p align="center"><img src="docs/assets/screenshots/overview.png" alt="Overview page" width="860"></p>

**Storage manager for the Linux you already run.** Haznedar turns an existing Linux server into
a NAS without reinstalling or reshaping it: disks, pools, shares and users from one web
interface, and every change it makes is recorded so that uninstalling puts the system back
exactly as it was. Your data is never touched by an uninstall.

> Status: in active development. What is listed below works and is tested on real systems;
> the rest of the scope (snapshots on a schedule, replication, backup, cloud sync, alerts,
> iSCSI, S3 and more) is being built. See [PROGRESS.md](PROGRESS.md).

## Install

```sh
curl -fsSL https://github.com/onurbaydas/haznedar/releases/latest/download/install.sh | sudo sh
```

The installer checks the download's SHA-256 sum and runs `haznedar install`, which sets up the
service and opens port 8421. Then open `https://<server>:8421` and sign in with root or an
account in the `wheel`, `sudo`, `admin` or `haznedar-admins` group.

Remove Haznedar and every change it made (pools, files and your accounts' data stay):

```sh
sudo haznedar uninstall
```

## What works today

- **Disks**: inventory with SMART health and self-tests; system disks and disks in use are never
  offered, disks with data only after typing their name.
- **Pools**: ZFS, Btrfs, Linux RAID (mdadm) with ext4/XFS/Btrfs, LVM thin, single disk; LUKS2
  encryption with or without unlock at boot. A recommended layout for people who just pick
  disks, every option for those who want them.
- **Shares**: SMB (Windows, macOS incl. Time Machine, recycle bin, previous versions) and NFS,
  with per-user and per-group access through POSIX ACLs, size limits, SELinux labels.
- **Snapshots** of shares on ZFS and Btrfs: hourly/daily/weekly/monthly schedules with retention,
  manual snapshots, Windows "Previous Versions", and a restore that first snapshots the current
  state so it can be undone.
- **Users and groups** for the shares.
- **Every change is a transaction**: a step that fails rolls back everything before it; a crash
  is rolled back on the next start; the Activity page lists every change made to the system.
- Web interface in English and Turkish, light and dark; a CLI (`haznedar help`) and a REST API
  with tokens; sign-in through PAM, optional two-step sign-in.

## Tested systems

Each of these passed the full install test on a real VM: one-command install, PAM sign-in,
pool + user + share through the API, SMB from a client, reboot, and an uninstall after which
packages, `/etc`, units, services, mounts, firewall and accounts are identical to before.

| System | Recommended pool in the test |
|---|---|
| Debian 12, Debian 13 | Btrfs RAID1 |
| Ubuntu 24.04, Ubuntu 26.04 | ZFS mirror |
| Fedora 44 | Btrfs RAID1 |
| Rocky Linux 10, AlmaLinux 9 | ZFS mirror (OpenZFS kmod) |
| Arch Linux | Btrfs RAID1 |
| openSUSE Tumbleweed | Btrfs RAID1 |

Earlier tests also covered mdraid RAID5 (Debian 13, Rocky 10), RAIDZ1 (Ubuntu 24.04) and Btrfs
raid1c3 (openSUSE) with SMB and NFS clients. `dev/lab/` holds the test lab.

## Build

Go 1.26, Node.js 20+:

```sh
make ui build-pam        # bin/haznedar with the web interface and PAM
make test check
scripts/release.sh       # release binaries (glibc 2.28, in a container)
```

## License

[AGPL-3.0](LICENSE)
