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
| Interface | web UI (English, Turkish; German, Spanish, French, Brazilian Portuguese and Russian machine-assisted; light and dark), CLI, REST API with tokens; PAM sign-in, TOTP, CSRF protection |
| Pool changes | ZFS: hot spares, extending a mirror, detaching a mirror disk; Btrfs: adding a device (balance) and removing one; mdadm: hot spares in and out (removed disks are left blank); a failed or missing disk replaced (mdadm, ZFS, Btrfs), larger disks put in one after the other and the pool grown to use them, a disk added; LVM: a disk added, a working disk moved off (pvmove); a Btrfs pool that lost a disk mounted degraded once, on request |
| Quotas | per-user and per-group limits per share on ZFS, per pool on XFS and ext4 (refused, with the reason, on kernels without quota_v2) |
| Replication | ZFS send/receive and Btrfs send/receive, full then incremental, to another pool or over SSH to another server (tested), retention at the target |
| Backup | restic to a local folder or an SFTP server (both tested), schedules, retention, restore into a new folder of the share |
| Cloud sync | rclone copy and mirror; tested against S3 (Haznedar's own) and SFTP; bandwidth limit |
| File protocols | WebDAV (built in, runs as the signed-in user), SFTP-only accounts (chroot), FTP/FTPS (vsftpd) |
| Object storage | S3 (Versity Gateway, pinned and checksum-checked): a share's folders become buckets |
| Block storage | iSCSI (LIO/targetcli) on ZFS volumes, LVM thin volumes and files in Btrfs/XFS pools, with initiator ACLs and CHAP; connected sessions shown |
| Discovery | wsdd for Windows, Avahi (SMB, device icon, Time Machine) for macOS and Linux |
| Media | DLNA (MiniDLNA) with read-only access to chosen shares |
| Adopting | ZFS pools, mdadm arrays and file systems the admin made, also on disks plugged in after boot; nothing on them is changed |
| Directory | Active Directory join (realmd, winbind; tested against Samba AD) and LDAP through SSSD over TLS (tested against OpenLDAP); domain users in share permissions |
| UPS | NUT: a local UPS or one on another server, shutdown at a chosen charge (tested with NUT's dummy-ups driver) |
| Operations | settings export/import (secrets optional), audit log of sign-ins and every change (CSV export) |

The features from "Pool changes" on pass end to end (`dev/lab/e2e-features.sh`) on all thirteen
tested systems: Debian 12 and 13, Ubuntu 22.04, 24.04 and 26.04, Fedora 44, Rocky 10, AlmaLinux
8 and 9, CentOS Stream 9, Arch, openSUSE Tumbleweed and Leap 16. Where a distribution does not
package what a feature needs (restic, rclone and minidlna on the RHEL 8 family, targetcli on
Arch, wsdd on Debian 13 and the RHEL family), the test checks that Haznedar refuses it with that
reason before changing anything.

## In progress, in this order

| Area | Plan |
|---|---|
| UPS on real hardware | NUT was run with its dummy-ups driver in the lab (on battery, low battery, the shutdown); a real UPS over USB has not been tried |
| Project quotas | ext4/XFS project quotas, so a share on such a pool gets a hard size limit |
| Translations reviewed by native speakers | German, Spanish, French, Russian and most of Brazilian Portuguese are machine-assisted |
| arm64 | the release script builds arm64 with an arm64 Go toolchain and qemu-user; published binaries stay amd64 until an arm64 machine has run the tests |
| OpenRC (Alpine): the rest | pools, users, SMB and NFS run on Alpine; encrypted pools, quotas, S3 and WebDAV still need OpenRC counterparts of their systemd units, and the other services a test run |

Nothing here is dropped or postponed indefinitely; the order follows what protects data first.
