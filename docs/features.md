# Features and scope

Haznedar's scope is everything a NAS system offers — open source (TrueNAS, OpenMediaVault,
Unraid, CasaOS, Cockpit/45Drives modules, Webmin) and commercial (Synology DSM, QNAP QTS) — on
top of a Linux you keep. This page lists that scope and where each part stands. "Done" means
implemented and passed on real VMs ([support](support.md), [progress](../PROGRESS.md)).

## Done

| Area | What |
|---|---|
| Install | one-command installer with checksum check; recorded self-installation; upgrade by re-running; exact uninstall |
| Safety | transactions with rollback, crash recovery, reference-counted shared resources, ledger view, plan preview |
| Disks | inventory, safety classes (system/in-use/member disks never offered, data disks only with typed confirmation), SMART health, self-tests |
| Pools | ZFS (stripe, mirror, raidz1-3), Btrfs (single, raid0/1/1c3/10, raid5/6 with warning), mdadm RAID 0/1/5/6/10 with ext4/XFS/Btrfs, LVM thin, single disk; LUKS2 with key or passphrase; layout recommendation; status, rebuild progress; forget or destroy |
| Shares | dataset/subvolume per share, POSIX ACLs per user and group, size limits, SELinux labels |
| SMB | guests, Time Machine, recycle bin, Previous Versions, encryption, hide unreadable, expert options with a safety filter |
| NFS | per-client access, squash and user mapping, Kerberos flavours, sync |
| Snapshots | ZFS and Btrfs; schedules with retention; manual; restore with safety snapshot |
| Users | share users and groups, SMB passwords |
| Monitoring | open problems for pools and disks; e-mail, ntfy, Gotify, Telegram, Matrix, Pushover, Slack/Mattermost/Rocket.Chat, Discord and JSON alerts with reminders and resolutions; scheduled SMART self-tests and scrubs (leaving the system's own schedules alone); Prometheus metrics |
| Interface | web UI (English, Turkish; light and dark), CLI, REST API with tokens; PAM sign-in, TOTP, CSRF protection |
| Pool changes | ZFS: hot spares, extending a mirror, detaching a mirror disk; Btrfs: adding a device (balance) and removing one; mdadm: hot spares in and out (removed disks are left blank); a failed or missing disk replaced (mdadm, ZFS, Btrfs), larger disks put in one after the other and the pool grown to use them, a disk added; LVM: a disk added, a working disk moved off (pvmove); a Btrfs pool that lost a disk mounted degraded once, on request |
| Quotas | per-user and per-group limits per share on ZFS, per pool on XFS |
| Replication | ZFS send/receive and Btrfs send/receive, full then incremental, retention at the target |
| Backup | restic (local repository tested), schedules, retention, restore into a new folder of the share |
| Cloud sync | rclone copy and mirror to S3-compatible storage (tested against Haznedar's own S3), bandwidth limit |
| File protocols | WebDAV (built in, runs as the signed-in user), SFTP-only accounts (chroot), FTP/FTPS (vsftpd) |
| Object storage | S3 (Versity Gateway, pinned and checksum-checked): a share's folders become buckets |
| Block storage | iSCSI (LIO/targetcli) on ZFS volumes and on files in Btrfs/XFS pools, with initiator ACLs; connected sessions shown |
| Discovery | wsdd for Windows, Avahi (SMB, device icon, Time Machine) for macOS and Linux |
| Media | DLNA (MiniDLNA) with read-only access to chosen shares |
| Operations | settings export/import (secrets optional), audit log of sign-ins and every change (CSV export) |

The features from "Pool changes" on pass end to end (`dev/lab/e2e-features.sh`) on all nine
tested systems: Debian 12 and 13, Ubuntu 24.04 and 26.04, Fedora 44, Rocky 10, AlmaLinux 9,
Arch and openSUSE Tumbleweed.

## In progress, in this order

| Area | Plan |
|---|---|
| Written, not yet run on a VM | adopting existing pools; ext4 quotas; replication to another server over SSH; restic and rclone with remote back ends other than S3; iSCSI on LVM thin volumes, CHAP |
| Directory and UPS on real infrastructure | AD join and LDAP are written and their configuration is checked, but they have not been run against a real domain controller; NUT was not run against a UPS (no hardware in the lab) |
| Project quotas | ext4/XFS project quotas, so a share on such a pool gets a hard size limit |
| Translations reviewed by native speakers | German, Spanish, French, Russian and most of Brazilian Portuguese are machine-assisted |
| arm64 | the release script builds arm64 with an arm64 Go toolchain and qemu-user; published binaries stay amd64 until an arm64 machine has run the tests |
| OpenRC and Alpine | the platform layer knows OpenRC and apk; the services Haznedar runs itself (WebDAV, S3) are systemd units so far |

Nothing here is dropped or postponed indefinitely; the order follows what protects data first.
