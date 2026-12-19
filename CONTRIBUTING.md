# Contributing

Thank you for helping. Issues, ideas, translations, test reports from systems not yet in
[the support list](docs/support.md), and code are all welcome.

## Ground rules

- **Never risk user data.** Anything that writes to disks must refuse system, mounted and in-use
  disks, ask for typed confirmation before erasing data, and go through the transaction engine so
  a failure rolls back.
- **Every change to the host goes through the ledger** (`internal/engine`): no direct writes to
  `/etc`, no package installs, no service changes outside a `Tx`. That is what makes uninstall exact.
- **Nothing is "supported" without a test on a real VM.** Add the system to `dev/lab` and to
  [docs/support.md](docs/support.md) only with a passing `dev/lab/e2e-install.sh` run.
- **Plain words in the interface.** Write for someone who has never configured a server; put
  commands and details in the expert view (`Step.Detail`, *Advanced* sections).
- Code taken from elsewhere must have a license compatible with AGPL-3.0, with its origin noted.

## Building

Go (version in `go.mod`), Node.js 20+:

```sh
make ui build-pam    # web interface + binary with PAM (needs libpam headers: libpam0g-dev / pam-devel)
make check           # go vet, go test, svelte-check, gofmt
```

Developing the interface without a server, against the online demo's pretend NAS
(`web/src/lib/demo.ts`, data in `web/src/lib/demo/data.json`, captured with `dev/demo/capture.py`):

```sh
cd web && npm install && npm run dev:demo
```

Developing the interface against a running server:

```sh
cd web && HAZNEDAR_URL=https://<test-server>:8421 npm run dev
```

## Testing on real systems

`dev/lab/lab.sh` makes throwaway VMs from distribution cloud images (libvirt), each with three
extra disks:

```sh
dev/lab/lab.sh up debian-13 deb13
scripts/release.sh
dev/lab/e2e-install.sh deb13        # install, sign-in, API, SMB, reboot, exact uninstall
dev/lab/e2e-snapshots.sh deb13      # snapshots, Previous Versions, restore
dev/lab/e2e-basic.sh deb13 mdraid raid5 ext4
dev/lab/lab.sh down deb13
```

## Translations

Strings are written in English in the code as `t('…')`; translations live in
`web/src/lib/locales/<language>.ts`, keyed by the English text. Copy `tr.ts`, translate the
values, and add the language to `languages` in `web/src/lib/i18n.svelte.ts`. `tr.ts` is the
reference list: a new `t('…')` text needs an entry there and in every other language, which
`node dev/i18n-check.mjs` checks (CI runs it), together with the `{placeholders}`.

German, Spanish, French, Russian and most of Brazilian Portuguese are machine-assisted
translations that no native speaker has reviewed yet. Corrections to them are very welcome: a
pull request that changes only the values in one file is enough.

## Pull requests

One topic per pull request, with tests (unit tests for logic, a lab run for anything that touches
the system — say which systems you ran it on). Commit messages: `feat:`, `fix:`, `docs:`, `test:`,
`refactor:` and a short imperative summary. By contributing you agree that your work is licensed
under AGPL-3.0-or-later.
