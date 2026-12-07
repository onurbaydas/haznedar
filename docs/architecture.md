# How Haznedar works

## One program

`haznedar` is a single Go program. `haznedar serve` is the service: the web interface (Svelte,
compiled and embedded in the binary), the REST API, the snapshot scheduler, and a root-only local
socket for the command line. Every other subcommand is the command line, which talks to the
service through that socket, or works directly when the service is not running.

```
 browser ──HTTPS──▶ api ─┐
 haznedar CLI ─socket──▶ ├─▶ app (one method per action, same checks for all) ─▶ jobs ─▶ engine ─▶ the host
 snapshot scheduler ─────┘                                                        │
                                                                   platform (packages, services, firewall)
```

| Package | Role |
|---|---|
| `internal/engine` | Transactions and the ledger: every change to the host is recorded before it is made, undone in reverse on failure, after a crash, on deletion, and on uninstall. |
| `internal/platform` | What differs between distributions: os-release detection, package managers (apt, dnf, zypper, pacman, apk), service managers (systemd, OpenRC), firewalls (firewalld, ufw), the table of package names. |
| `internal/storage` | Disk inventory and safety classification, SMART, pool plans for ZFS / Btrfs / mdadm / LVM / single disk / LUKS2, pool status. |
| `internal/shares` | Share plans: dataset/subvolume/folder, ACLs, quotas, SELinux labels, Samba and NFS configuration. |
| `internal/snapshots` | ZFS and Btrfs snapshots, schedules and retention. |
| `internal/users` | Share users and groups (system accounts without login, Samba passwords). |
| `internal/auth` | PAM sign-in, sessions, CSRF tokens, TOTP, API tokens, the self-signed certificate. |
| `internal/app` | The service layer used by API and CLI alike. |
| `internal/api` | HTTP routes, security headers, request limits. |
| `internal/store` | Haznedar's own state (pools, shares, settings): JSON files written atomically. |

## The ledger

The ledger (`/var/lib/haznedar/engine/ledger.json`, with a backup copy) is the heart of the clean
uninstall. Each record says what was changed and how to undo it:

| Kind | Example | Undo |
|---|---|---|
| file | write `/etc/samba/haznedar.d/media.conf` | delete it, or put the earlier content back; if the admin edited it since, keep their version as `.haznedar-save` |
| line | add `include = /etc/samba/haznedar.conf` to `smb.conf` | remove exactly that line |
| dir | create `/srv/haznedar/tank` | remove it when empty |
| pkg | install `samba` (+17 dependencies) | remove exactly the packages that were added, the system accounts their scripts created, and put back `/etc` files their scripts changed |
| service | enable and start `smb` | disable/stop it, and the units its start pulled in |
| port | open 445/tcp in firewalld | close it |
| exec | `zpool create …` | a recorded command (or nothing, for data: *keep* records) |
| need | share `media` needs `pkg:samba` | reference counting: the shared resource goes when its last user goes |

Rules the engine enforces:

- A record is written *before* the change (pending) and completed after it. A crash leaves a
  pending record, which the next start rolls back.
- A plan's steps run in one transaction; any failure or panic undoes every record of that
  transaction in reverse order.
- Shared resources (a package, a service, a port, a line in a shared file) are owned by
  `shared:<key>` and counted with `need` records, so removing one share never removes Samba while
  another share still uses it.
- *Keep* records (pools, file systems, user files, encryption keys) are never undone: an uninstall
  removes how data is served, never the data.
- Changes made by package scripts are not assumed away: `/etc` (and the SELinux policy store) is
  fingerprinted around every package install and first service start, and restored afterwards
  when still exactly as those scripts left it.
- A ledger that cannot be read is never replaced: Haznedar stops and says so.

## Plans and jobs

Every action builds a *plan*: a title, the owner its changes belong to (`pool:tank`,
`share:media`, `share:media/smb` …) and steps, each with a plain title for everyone and a detail
for experts. The same plan is shown as a preview before anything happens (the pool wizard) and
then run as a job whose events the interface follows live.

## Security model

- The service runs as root: it manages disks, packages, services, users and the firewall. It is
  therefore small in surface: HTTPS only (TLS 1.2+), sign-in through the system's PAM stack,
  membership in an admin group required; after five failed sign-ins within ten minutes, further
  attempts are refused for that account and, separately, for that source address; optional TOTP.
- Sessions are HttpOnly, SameSite=Strict cookies; every changing request also needs the
  session's CSRF token. API tokens are stored as SHA-256 hashes.
- Strict Content-Security-Policy (scripts only from the server itself, no framing), `X-Frame-Options: DENY`.
- Request bodies are limited (1 MiB) and decoded strictly (unknown fields refused). Names that end
  up in commands or paths are validated against narrow patterns; commands are run with argument
  vectors, never through a shell with user input; passwords are passed on standard input.
- Samba options that would run programs as root (`root preexec`, `magic script`, …) are refused.
- The command line reaches the service through a socket that checks the peer is root
  (`SO_PEERCRED`).

## Why these choices

The alternatives that were weighed for each decision (language, no database, the ledger, include
lines instead of rewriting configuration files, mount units by UUID, datasets and subvolumes per
share, ACLs, self-installation through the ledger, ZFS recommendation policy, …) are in
[PROGRESS.md](../PROGRESS.md#decisions).
