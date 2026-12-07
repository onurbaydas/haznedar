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
| Monitoring | open problems for pools and disks; e-mail, ntfy, Gotify, Slack/Mattermost/Rocket.Chat, Discord and JSON alerts with reminders and resolutions; scheduled SMART self-tests and scrubs (leaving the system's own schedules alone); Prometheus metrics |
| Interface | web UI (English, Turkish; light and dark), CLI, REST API with tokens; PAM sign-in, TOTP, CSRF protection |

## In progress, in this order

| Area | Plan |
|---|---|
| Replication | ZFS send/receive and Btrfs send/receive to another Haznedar or any SSH host, scheduled, incremental |
| Backup | restic to local disks, SFTP, S3 and other restic back ends, with schedules, retention and restore |
| Cloud sync | rclone to and from cloud storage (S3, Backblaze B2, Google Drive, OneDrive, Dropbox, …) |
| Block storage | iSCSI targets (LIO / targetcli) on ZFS volumes and LVM thin volumes |
| Object storage | S3-compatible service on a pool (evaluating VersityGW, Garage and SeaweedFS; MinIO's community edition was archived in 2026) |
| More file protocols | WebDAV, SFTP-only accounts, FTP/FTPS |
| Discovery | Windows network discovery (wsdd), mDNS/Bonjour (Avahi) for macOS and Linux |
| Directory services | joining Active Directory and LDAP (realmd/SSSD) so their users and groups get share access |
| UPS | NUT: shut down cleanly on battery, network UPS clients |
| Media | DLNA media server |
| Quotas | per-user and per-group quotas; project quotas for ext4/XFS shares |
| Pools | adopt existing pools, add disks, replace failed disks, hot spares, ZFS special/log/cache devices |
| Operations | configuration export/import, audit log export, more languages, arm64 builds, OpenRC and Alpine |

Nothing here is dropped or postponed indefinitely; the order follows what protects data first.
