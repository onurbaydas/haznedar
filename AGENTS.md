# AGENTS.md

Working rules for anyone changing Haznedar, people and AI coding agents alike, and a map of the
code. [CONTRIBUTING.md](CONTRIBUTING.md) has the same rules in a friendlier order.

## Rules that are never bent

1. **User data is never at risk.** Nothing writes to a disk that holds the running system, is
   mounted, is in use, or holds data, unless the user typed its name. An uninstall never
   removes pools, datasets, files or accounts' data.
2. **Every change to the host goes through a transaction** (`internal/engine`): package
   installs, files under `/etc`, units, services, firewall rules, accounts, mounts, SELinux
   booleans and labels. No direct `os.WriteFile` into `/etc`, no `exec` of a changing command
   outside a `Tx`. This is what makes a failed step roll back and an uninstall exact.
3. **"Supported" means tested on a real VM.** A system or feature goes into
   [docs/support.md](docs/support.md) or [docs/features.md](docs/features.md) as working only
   after a passing run of the `dev/lab` scripts, recorded in [PROGRESS.md](PROGRESS.md).
4. **No invented facts.** Package names, command flags, file paths and version limits are
   checked against the real system or the upstream documentation, and the source is noted in
   a comment or in PROGRESS.md.
5. **Licenses.** Code from elsewhere only under an AGPL-3.0-compatible license, with its origin.
6. **Plain words in the interface.** Write for someone who has never set up a server; exact
   commands and file contents go in the expert view (`Step.Detail`, "Show the exact commands").

## Map

| Path | What is there |
|---|---|
| `cmd/haznedar` | the one binary: `serve`, `install`, `uninstall`, and the CLI (`apiCmds` maps commands to API calls) |
| `internal/engine` | transactions and the ledger: `Tx`, records per kind (pkg, file, service, exec, bool…), undo, shared resources, crash recovery |
| `internal/app` | the service layer: one method per action, each builds a plan of steps and runs it as a job |
| `internal/api` | the JSON API under `/api/v1`, sessions, CSRF, tokens, `/metrics` |
| `internal/storage` | disks (lsblk, SMART), pools (ZFS, Btrfs, mdadm, LVM, single), LUKS2, quotas |
| `internal/shares` | one share description → Samba, NFS, ACLs, SELinux labels |
| `internal/snapshots` | ZFS and Btrfs snapshots, schedules, restore |
| `internal/protect` | replication (zfs/btrfs send), backups (restic), cloud sync (rclone) |
| `internal/services` | WebDAV, SFTP, FTP, S3, DLNA, discovery (WSD, mDNS) |
| `internal/iscsi` | iSCSI targets with LIO |
| `internal/monitor` | checks, open problems, e-mail and webhook alerts |
| `internal/users`, `internal/auth`, `internal/audit` | share users and groups; sign-in (PAM, TOTP); who did what |
| `internal/platform` | distribution differences: package names, service names, paths, firewall |
| `internal/sysrun` | every host command goes through here (logged, testable with fakes) |
| `web/` | Svelte 5 interface; `src/lib/locales/` translations; `src/lib/demo.ts` the online demo's pretend API |
| `dev/lab/` | throwaway VMs and end-to-end tests on real distributions |
| `dev/demo/` | captures the online demo's data from a lab VM and anonymizes it |

## Before you hand in a change

```sh
make check                                  # gofmt, go vet, go test, svelte-check
cd web && npm run build && npm run build:demo
dev/lab/e2e-install.sh <vm>                 # for anything that touches the host
dev/lab/e2e-features.sh <vm> [zfs|btrfs|mdraid]
```

Then update PROGRESS.md (test log and any bug found) and the docs that describe the behaviour.
Commit messages: `feat:`, `fix:`, `docs:`, `test:`, `ci:`, `refactor:` and a short summary.
