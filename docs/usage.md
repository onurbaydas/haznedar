# Using Haznedar

Everything below can be done in the web interface, with the `haznedar` command on the server, or
through the REST API — all three go through the same code, with the same checks. Every action
that changes the system runs as a *job*: a list of steps you can watch, where a failing step
undoes all the steps before it.

| | |
|---|---|
| ![Storage](assets/screenshots/storage.png) | ![New pool](assets/screenshots/pool-wizard.png) |
| ![Snapshots](assets/screenshots/snapshots.png) | ![Monitoring](assets/screenshots/monitoring.png) |

## Overview

The first page shows capacity, pools, disks and shares, what needs attention (a degraded pool, a
failing disk, a pool over 85 % full), and a three-step "getting started" list until the first
pool, user and share exist.

## Disks

*Storage → Disks* lists every disk with model, size, type and what it is used for:

| State | Meaning |
|---|---|
| Free | Empty: can be used for a pool. |
| Has data | Partitions or a file system: usable only after you type its name to confirm it may be erased. |
| In use | Mounted, swap, or the disk the system runs from: never offered. |
| In a pool | Part of a pool, RAID array or volume group. |

*Details* shows SMART health (temperature, hours, reallocated and pending sectors, SSD wear) and
starts the disk's own short or long self-test. Virtual disks and some USB adapters have no SMART.

## Pools

A pool joins disks into one storage space mounted under `/srv/haznedar/<name>`. *New pool*:

1. Choose disks.
2. Name it.
3. Keep *Recommended* — Haznedar picks the safest layout for the number and size of disks and
   what the system supports (ZFS where its module ships ready, otherwise Btrfs, otherwise Linux
   RAID with ext4) — or *Choose myself*: type, layout, file system, ZFS compression and ashift,
   mount point.
4. Optionally encrypt the disks (LUKS2), unlocking at boot with a key kept on the system disk or
   by passphrase after every restart.

The summary shows the usable space and what the layout survives, and *What exactly will happen?*
lists every step and command before anything is done.

*Remove…* either stops using the pool and keeps all data (the disks can be adopted again), or —
after typing the pool's name — destroys it and erases the disks.

```sh
haznedar disks
haznedar pool-create '{"name":"tank","disks":["sdb","sdc"]}'            # recommended layout
haznedar pool-create '{"name":"tank","type":"mdraid","layout":"raid5","fs":"xfs","disks":["sdb","sdc","sdd"]}'
haznedar pool-remove tank               # keep the data
haznedar pool-remove tank --destroy     # erase it
```

## Users and groups

Users made here can use shares (SMB password included) but cannot log in to the server itself:
they have no shell and no home directory. Existing accounts of the server can be given access to
shares too; they get an SMB password with *Set password*. Groups give many people the same access.

```sh
echo 'their-password' | haznedar user-create alice
```

## Shares

A share is a folder on a pool that people reach over the network. On ZFS it is its own dataset,
on Btrfs its own subvolume (so it can have snapshots and a size limit), otherwise a folder.

- **Who can use it**: read-only or read-write per user and group. Haznedar sets POSIX ACLs on the
  folder, so the same rights apply over SMB, NFS and on the server.
- **SMB** (Windows, macOS, Linux, phones): guest access, Time Machine target for Macs (with a size
  limit), a recycle bin, snapshots as Windows *Previous Versions*, required encryption, hiding
  unreadable files, and any other `smb.conf` share option for experts (options that run commands
  as root are refused).
- **NFS** (Linux and Unix): per client network or host, read-write or read-only, what happens to
  root (`root_squash` by default), mapping everyone to one user, Kerberos security, `sync`.
- **Size limit** (ZFS and Btrfs shares).

Deleting a share stops serving it; its files stay unless you type its name to delete them too.

```sh
haznedar share-save '{"name":"family","pool":"tank","users":{"alice":"rw"},"groups":{"kids":"ro"},
  "smb":{"enabled":true,"recycleBin":true,"previousVersions":true}}'
haznedar share-delete family                  # keep the files
haznedar share-delete family --delete-data    # delete them too
```

## Snapshots

For shares on ZFS and Btrfs: *Shares → Snapshots*.

- **Automatic**: how many hourly, daily, weekly and monthly snapshots to keep (*Use the
  recommended schedule*: 24 / 14 / 8 / 12). The service takes them and deletes the oldest of each
  schedule beyond its count; turning a schedule off keeps what it took.
- **By hand**, with a note. Never deleted automatically.
- **Previous Versions**: with that option on the share, Windows shows every snapshot in a
  folder's *Properties*.
- **Restore** makes the share's files those of the snapshot again (changed files come back,
  deleted ones return, newer ones go). A snapshot of the current state is taken first, so a
  restore can itself be undone.

Snapshots live on the same disks as the files: they protect against mistakes and ransomware, not
against losing the pool. On the server each snapshot is a read-only folder
(`<share>/.zfs/snapshot/<name>` on ZFS, `<share>/.snapshots/<name>` on Btrfs).

```sh
haznedar snapshots family
haznedar snapshot-take family "before the reorganisation"
haznedar snapshot-schedule family '{"keep":{"hourly":24,"daily":14,"weekly":8,"monthly":12}}'
haznedar snapshot-restore family hz-2026-12-07_11.05.09
haznedar snapshot-delete family hz-2026-12-07_11.05.09
```

## Monitoring

Haznedar looks at every pool every five minutes and at every disk's SMART data every 30 minutes.
Disks that are asleep are not woken up for it (`smartctl -n standby`); their last reading stays.

**Open problems** are what needs attention now:

| Problem | Severity |
|---|---|
| A pool is degraded, faulted, unavailable or not mounted | critical |
| A pool is 95 % full or more | critical |
| A pool is 85 % full or more | warning |
| A working pool reports errors (ZFS data errors, Btrfs error counters, a RAID check's mismatches) | warning |
| SMART: the disk predicts its own failure | critical |
| SMART: reallocated, pending or uncorrectable sectors, NVMe media errors or used-up spare blocks, a failed self-test, a temperature of 60 °C or more | warning |

A rebuilding pool is not a problem (its progress shows on the Storage page), and neither is an
encrypted pool waiting for its passphrase.

**Notifications** go out when a problem appears, when a warning becomes critical, and (if you
want) when it is resolved; critical problems are repeated every day (or 6/12 hours, a week,
never) until they are fixed. Channels:

- **E-mail** through your mail provider or a relay (STARTTLS on 587, TLS on 465, or a local
  relay without encryption; a password is never sent unencrypted).
- **ntfy** (to your phone; an access token is optional), **Gotify** (application token),
  **Telegram** (address `https://api.telegram.org`, the bot token from @BotFather and the chat
  ID), **Matrix** (the homeserver address, an access token of the account that posts, and the
  room ID such as `!abc123:example.org`; the account must be in the room), **Pushover**
  (address `https://api.pushover.net/1/messages.json`, an application token and your user or
  group key), **Slack, Mattermost, Rocket.Chat** and **Discord** (incoming webhook address), or Haznedar's
  own **JSON** for anything else:

```json
{"source": "haznedar", "host": "nas", "time": "2026-12-07T10:00:00Z", "event": "opened",
 "severity": "warning", "title": "[nas] pool tank: The pool is 86% full.",
 "issues": [{"id": "pool:tank:full", "severity": "warning", "subject": "pool tank", "text": "The pool is 86% full."}],
 "text": "pool tank: The pool is 86% full."}
```

*Send a test message* checks every channel at once. A message that cannot be delivered is
retried at the next check, and the page shows why it failed.

**Maintenance** runs at night (02:00 by default):

- a short SMART self-test every week and a long one every month on every disk that has SMART;
- a scrub every month for ZFS, Btrfs and Linux RAID pools: it reads every block and repairs what
  it can from the other copy. Where the system already scrubs a pool on its own schedule (mdadm's
  `mdcheck_start.timer` or `raid-check.timer`, the `zfsutils-linux` cron job on Debian and
  Ubuntu, a `btrfs-scrub@` timer), Haznedar leaves it to the system and says so.

*Scrub now* starts one at once. A degraded pool is never scrubbed automatically.

**Prometheus**: `https://<server>:8421/metrics` with an API token as a bearer token. It publishes
pool size, used and free space and health; disk SMART health, temperature, power-on hours, bad
sectors and wear; and the number of open problems. Values come from the last check, so scraping
never runs smartctl.

```yaml
scrape_configs:
  - job_name: haznedar
    scheme: https
    tls_config: { insecure_skip_verify: true }   # or ca_file with the server's certificate
    authorization: { credentials: hzt_… }
    static_configs: [{ targets: ['nas.example.com:8421'] }]
```

From the command line: `haznedar alerts` (check now, list problems), `haznedar alerts-test`,
`haznedar monitor`, `haznedar notify-set JSON`, `haznedar maintenance-set JSON`,
`haznedar scrub POOL`, `haznedar metrics`.

## Changing a pool's disks, adopting, quotas

**Storage → Disks…** on a pool adds or changes disks; **Check** says exactly what will happen
before anything is done. ZFS pools take a new group of disks (more space), an extra disk for a
mirror (more copies), hot spares, a read cache, a write log and a special (metadata) device;
spares, cache and log disks and extra mirror disks can be taken out again. mdadm arrays grow by
reshaping onto new disks and take spares; Btrfs adds and removes disks and can change its
profile afterwards (single → raid1); LVM pools grow onto new disks. A failing disk is replaced
with **Replace a disk**. **Grow** lets the file system use space that appeared after disks were
replaced by bigger ones.

**Adopt existing…** lists ZFS pools, RAID arrays and file systems already on the server or on
connected disks and takes one under management without changing it.

**Quotas** limit how much a user or group may store: per share on ZFS, per pool on ext4 and XFS
(turning them on unmounts the pool for a moment).

```sh
haznedar pool-disks-check tank '{"action":"spare","disks":["sdd"]}'
haznedar pool-disks tank '{"action":"replace","member":"sdb","disks":["sde"]}'
haznedar adoptable
haznedar quota-set '{"target":"share:media","kind":"user","name":"alice","limit":107374182400}'
```

## Data protection

A snapshot lives on the same disks as the data. **Data protection** copies shares elsewhere:

- **Replication** sends a share's snapshots to another pool or to another server over SSH (ZFS
  to ZFS, Btrfs to Btrfs), the first time in full and then only the changes. For another server,
  **Trust this server…** shows the key to add to its `authorized_keys` and the server's
  fingerprints to compare.
- **Backup** keeps an encrypted, deduplicated history with restic in a local folder, on an SFTP
  server or in S3, B2 and other restic repositories. **Restore…** puts a chosen backup into a new
  folder of the share; nothing is overwritten. Keep the encryption password somewhere else too:
  without it nobody can read the backups.
- **Cloud sync** copies a share to or from a cloud account (S3, B2, Google Drive, OneDrive,
  Dropbox, Azure, Swift, WebDAV, SFTP) with rclone. *Copy* never deletes; *mirror* also deletes
  what is gone at the source.

Tasks run by hand or every hour, day or week; the last runs and their logs stay visible, and a
failed run becomes an alert.

```sh
haznedar task-save '{"name":"photos","kind":"replicate","share":"photos","enabled":true,
  "schedule":{"every":"daily","hour":2},"replicate":{"remote":{"host":"nas2"},"target":"backup/photos"}}'
haznedar tasks
haznedar task-run <id>
```

## Services

**Services** turns on, configures and turns off:

| Service | What it does |
|---|---|
| Network discovery | the server appears in Windows' Network view (wsdd) and in the Finder and Linux file managers (Avahi), Time Machine shares included |
| UPS | watches a UPS on USB or from another NUT server and shuts the server down before the battery is empty |
| Media server | DLNA for TVs and players, read-only, for chosen shares |
| FTP | vsftpd with FTPS required by default; users are locked into the pools |
| SFTP | chosen users get SFTP only (no shell), locked into the pools |
| WebDAV | `https://server:8422/<share>/` for chosen shares, as the signed-in user |
| S3 | an S3 endpoint on port 9000 whose buckets are the folders of one share |
| Directory | joins Active Directory or an LDAP directory, so its users and groups can be given shares |

**iSCSI volumes** are virtual disks for other computers (hypervisors, servers): a ZFS volume, an
LVM thin volume or a file, open to the initiators listed, optionally with CHAP.

```sh
haznedar service-set webdav '{"enabled":true,"settings":{"shares":["docs"]}}'
haznedar volume-create '{"name":"vm1","pool":"tank","size":107374182400,"thin":true,"initiators":["iqn.1998-01.com.vmware:esx1"]}'
```

## Activity

- **What was done**: every job with its steps, who ran it, and the result. Open one to see each
  step, and with *Show the exact commands and files* what it ran.
- **Changes to the system**: the ledger — every change Haznedar has made, grouped by what it
  belongs to, and which ones an uninstall keeps.
- **Commands**: the latest commands run on the server (passwords never appear).

## Settings

**Settings backup** downloads every setting (shares, services, tasks, cloud accounts, alerts) as
one file and applies such a file on a new or reinstalled server; existing items are kept, nothing
is deleted, pools are adopted rather than created. Passwords are only in the file when asked for.
**Activity → Who did what** lists sign-ins, refused sign-ins and every change, with a CSV export
(`haznedar audit`).

- **Two-step sign-in** with any TOTP authenticator app (RFC 6238).
- **Who can manage this server**: the system groups whose members may sign in.
- **API tokens** for scripts (`Authorization: Bearer hzt_…`); shown once, stored only as a hash.
- **What this server can do**: every feature, available or not, and why not.

## The command line and the API

`haznedar help` lists every command. When the service runs, commands are passed to it through a
socket only root can open (`/run/haznedar/haznedar.sock`); otherwise they run directly.

The API is under `https://<server>:8421/api/v1/` (JSON). Sign in with a token header, or with a
session cookie plus the `X-CSRF-Token` header the sign-in returns. Changing requests answer
`202` with a job; `GET /api/v1/jobs/{id}` follows it.
