# Haznedar — progress and decisions

This file is the project's working memory: what is done, what is being worked on, and every
decision with the alternatives that were weighed. It is updated with every change. Nothing in
the "Supported" column of any table here or in `docs/` is written before it was tested on a
real (virtual) machine; the test that proves it is named next to it.

## Status

| Area | State | Proof |
|---|---|---|
| Transaction engine (ledger, rollback, crash recovery, reference-counted shared resources, uninstall) | done | `go test ./internal/engine` |
| Platform layer (os-release, apt/dnf/zypper/pacman/apk, systemd/OpenRC, firewalld/ufw) | written, unit tested | `go test ./internal/platform`; VM matrix pending |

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
