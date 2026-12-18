<p align="center"><img src="docs/assets/logo.svg" alt="Haznedar" width="320"></p>

<p align="center"><strong>Turn the Linux you already run into a NAS.</strong><br>
Disks, pools, shares, snapshots, backups and file services from one web interface. Every change is recorded, so an uninstall puts the system back exactly as it was.</p>

<p align="center">
English ·
<a href="docs/i18n/README.tr.md">Türkçe</a> ·
<a href="docs/i18n/README.de.md">Deutsch</a> ·
<a href="docs/i18n/README.fr.md">Français</a> ·
<a href="docs/i18n/README.es.md">Español</a> ·
<a href="docs/i18n/README.pt-BR.md">Português</a> ·
<a href="docs/i18n/README.it.md">Italiano</a> ·
<a href="docs/i18n/README.pl.md">Polski</a> ·
<a href="docs/i18n/README.nl.md">Nederlands</a> ·
<a href="docs/i18n/README.ru.md">Русский</a> ·
<a href="docs/i18n/README.uk.md">Українська</a> ·
<a href="docs/i18n/README.zh-CN.md">简体中文</a> ·
<a href="docs/i18n/README.zh-TW.md">繁體中文</a> ·
<a href="docs/i18n/README.ja.md">日本語</a> ·
<a href="docs/i18n/README.ko.md">한국어</a> ·
<a href="docs/i18n/README.ar.md">العربية</a>
</p>

<p align="center">
  <a href="https://github.com/onurbaydas/haznedar/releases/latest"><img src="https://img.shields.io/github/v/release/onurbaydas/haznedar?style=flat&color=187a4e&label=release" alt="Latest release"></a>
  <a href="https://github.com/onurbaydas/haznedar/actions/workflows/ci.yml"><img src="https://github.com/onurbaydas/haznedar/actions/workflows/ci.yml/badge.svg" alt="CI"></a>
  <a href="LICENSE"><img src="https://img.shields.io/badge/License-AGPL_3.0-blue.svg" alt="License: AGPL-3.0"></a>
  <img src="https://img.shields.io/badge/Linux-amd64-333?logo=linux&logoColor=white" alt="Linux amd64">
  <a href="https://scorecard.dev/viewer/?uri=github.com/onurbaydas/haznedar"><img src="https://api.scorecard.dev/projects/github.com/onurbaydas/haznedar/badge" alt="OpenSSF Scorecard"></a>
  <a href="https://github.com/onurbaydas/haznedar/issues?q=is%3Aissue+is%3Aopen+label%3A%22good+first+issue%22"><img src="https://img.shields.io/github/issues/onurbaydas/haznedar/good%20first%20issue?style=flat&color=7057ff&label=good%20first%20issues" alt="Good first issues"></a>
</p>

<p align="center">
  <a href="https://github.com/onurbaydas/haznedar/stargazers"><img src="https://img.shields.io/github/stars/onurbaydas/haznedar?style=social" alt="Star Haznedar on GitHub"></a>
  <a href="https://github.com/onurbaydas/haznedar/fork"><img src="https://img.shields.io/github/forks/onurbaydas/haznedar?style=social" alt="Fork Haznedar"></a>
  <a href="https://github.com/onurbaydas/haznedar/subscription"><img src="https://img.shields.io/github/watchers/onurbaydas/haznedar?style=social" alt="Watch Haznedar"></a>
</p>

<p align="center">
  <a href="https://onurbaydas.github.io/haznedar/demo/"><b>▶ Live demo</b></a> ·
  <a href="#install">Install</a> ·
  <a href="docs/try-in-a-vm.md">Try it in a VM</a> ·
  <a href="docs/features.md">All features</a> ·
  <a href="#contribute">Contribute</a> ·
  <a href="https://github.com/onurbaydas/haznedar/discussions">Discussions</a>
</p>

<table align="center">
<tr><td align="center"><h3>1</h3></td><td align="center"><h3>0</h3></td><td align="center"><h3>9</h3></td><td align="center"><h3>0</h3></td></tr>
<tr><td align="center"><sub>binary, web interface built in</sub></td><td align="center"><sub>databases</sub></td><td align="center"><sub>systems tested on real VMs</sub></td><td align="center"><sub>changes left behind by an uninstall</sub></td></tr>
</table>

<p align="center"><img src="docs/assets/screenshots/tour.gif" alt="A tour of Haznedar: overview, storage, the new-pool wizard, shares, snapshots, data protection, services, monitoring, activity and the dark theme" width="100%"></p>

Most NAS systems want to *be* your operating system: you reinstall the machine and hand it
over. Haznedar is a program you install on the Debian, Ubuntu, Fedora, Rocky, Alma, Arch or
openSUSE you already run. It installs only what a feature needs, through the system's own
package manager, and writes down every file, package, service and setting it touches.
`haznedar uninstall` takes all of it back. Your pools and files stay.

> **Status: 0.2, early.** Every feature listed as done in [docs/features.md](docs/features.md)
> passes our end-to-end tests on real VMs: the install and the feature test
> on nine systems. An uninstall then leaves them
> identical to before: packages, every file in `/etc` by hash, units, services, mounts,
> firewall, accounts. It has not yet run on many real NAS boxes. Try it on a spare machine or
> in a VM first, and tell us what breaks in [#5](https://github.com/onurbaydas/haznedar/issues/5).

> [!TIP]
> **Like where this is going? Give it a ⭐.** Stars are how other people find a young project.
> To hear about new versions, click **Watch → Custom → Releases**.

## Try it in 30 seconds

| | |
|---|---|
| **Just look** | Click through the [online demo](https://onurbaydas.github.io/haznedar/demo/): a made-up family NAS, nothing to install, nothing saved. |
| **Throwaway VM** | A Debian VM with two empty disks and Haznedar inside, in four commands: [Try it in a VM](docs/try-in-a-vm.md). |
| **Your server** | `curl -fsSL https://github.com/onurbaydas/haznedar/releases/latest/download/install.sh \| sudo sh` |

## Why Haznedar?

| | **Haznedar** | TrueNAS | OpenMediaVault | Unraid | Cockpit + modules |
|---|:---:|:---:|:---:|:---:|:---:|
| Installs on the Linux you already run | ✅ | ❌ it *is* the OS | ➖ Debian only | ❌ it *is* the OS | ✅ |
| Several distribution families (apt, dnf, zypper, pacman) | ✅ | — | ❌ | — | ✅ |
| Every change recorded, undone exactly on uninstall | ✅ | — | — | — | — |
| ZFS *and* Btrfs *and* Linux RAID (mdadm) | ✅ | ➖ ZFS only | ✅ ZFS by plugin | ➖ its own parity array, Btrfs, ZFS | ➖ by module |
| Shows the exact commands and files before it changes anything | ✅ | — | — | — | — |
| Free and open source | ✅ AGPL-3.0 | ✅ | ✅ | ❌ paid licence | ✅ |

<sub>"—" means the project does not describe this as a feature: not a claim that it is impossible.
Haznedar is younger and less proven than all of them; if your data matters more than your
existing system, TrueNAS and OpenMediaVault have years of real-world use behind them.</sub>

## Highlights

<table>
<tr>
<td width="50%" valign="top">
<h3>💽 Pools without fear</h3>
Pick disks and Haznedar recommends the safest layout for them: ZFS mirror or RAIDZ, Btrfs RAID1, or Linux RAID with ext4/XFS. Optional LUKS2 encryption. Disks that hold the running system or are in use are never offered; disks with data only after you type their name.
<br><br><img src="docs/assets/screenshots/pool-wizard.png" alt="The new-pool wizard">
</td>
<td width="50%" valign="top">
<h3>📁 Shares for every device</h3>
SMB for Windows and macOS (Time Machine, recycle bin, "Previous Versions"), NFS for Linux, plus WebDAV, SFTP, FTP/FTPS, S3, iSCSI and DLNA. Access per user and group, size limits, discovery in Windows and macOS network views.
<br><br><img src="docs/assets/screenshots/shares.png" alt="Shares">
</td>
</tr>
<tr>
<td valign="top">
<h3>🛟 Snapshots, backups, copies</h3>
Scheduled ZFS and Btrfs snapshots with retention, and a restore that snapshots first so it can be undone. Replication to another pool or server, encrypted backups with restic, cloud sync with rclone.
<br><br><img src="docs/assets/screenshots/protection.png" alt="Data protection tasks">
</td>
<td valign="top">
<h3>🕰️ Every change, on the record</h3>
Every action is a transaction: a step that fails rolls back everything before it, and a crash is rolled back on the next start. The Activity page lists what was done, by whom, with the exact commands.
<br><br><img src="docs/assets/screenshots/activity.png" alt="The activity log">
</td>
</tr>
<tr>
<td valign="top">
<h3>🔔 Knows when a disk is dying</h3>
SMART health, scheduled self-tests and scrubs, alerts by e-mail, ntfy, Gotify, Slack, Discord or webhook, and Prometheus metrics (<a href="contrib/prometheus">alert rules</a> included).
<br><br><img src="docs/assets/screenshots/monitoring.png" alt="Monitoring">
</td>
<td valign="top">
<h3>🌗 Plain words, light or dark</h3>
Written for people who have never set up a server, with every detail one click deeper. The web interface is available in English, Turkish, and partial Brazilian Portuguese, with light and dark themes. A CLI and REST API with tokens are available too. Sign in with your Linux account and optionally turn on two-step sign-in.
<br><br><img src="docs/assets/screenshots/storage-dark.png" alt="Storage in the dark theme">
</td>
</tr>
</table>

Everything else, from quotas and adopting existing pools to UPS and Active Directory, is in
**[the full feature list](docs/features.md)**, with what is done and what is still being tested.

<details>
<summary><b>More screenshots</b></summary>

| | |
|---|---|
| ![Storage](docs/assets/screenshots/storage.png) | ![Snapshots](docs/assets/screenshots/snapshots.png) |
| ![Users](docs/assets/screenshots/users.png) | ![Services](docs/assets/screenshots/services.png) |
| ![Settings](docs/assets/screenshots/settings.png) | ![Overview, dark](docs/assets/screenshots/overview-dark.png) |

<sub>From the <a href="https://onurbaydas.github.io/haznedar/demo/">online demo</a>: the data was captured from a test VM and made anonymous.</sub>
</details>

## How it works

```mermaid
flowchart LR
  user["Browser · CLI · REST API"] -- "HTTPS :8421" --> hz["haznedar<br/>one Go binary, web interface built in"]
  hz --> eng["Transaction engine<br/>plan → steps → ledger"]
  eng -- "apt · dnf · zypper · pacman" --> pkgs["Packages a feature needs"]
  eng --> host["/etc files, units, services,<br/>firewall, accounts, mounts"]
  eng --> stor["ZFS · Btrfs · mdadm · LVM · LUKS2"]
  host --> svc["Samba · NFS · WebDAV · SFTP · FTP<br/>S3 · iSCSI · DLNA · discovery"]
  hz -- "/metrics" --> prom["Prometheus (optional)"]
```

- **One service, `haznedar`**, running as root: it manages disks and system services, and signs people in through PAM.
- **Its own state in `/var/lib/haznedar`**: the ledger, settings, job history, audit log. No database.
- **Nothing happens without a plan.** Each action is a list of steps you can read before it runs ("Show the exact commands and files"). Each step records how to undo itself.
- **Shared things are counted.** If two shares need Samba, Samba stays until the last one is gone, and a package you had installed yourself is never removed.
- **It removes cleanly.** `sudo haznedar uninstall` undoes every recorded change in reverse order. Files you changed by hand after Haznedar are left alone. Pools, datasets and your files are never touched.

More in [docs/architecture.md](docs/architecture.md).

## Install

```sh
curl -fsSL https://github.com/onurbaydas/haznedar/releases/latest/download/install.sh | sudo sh
```

The installer checks the download's SHA-256 sum and runs `haznedar install`, which sets up the
service and opens port 8421 when firewalld or ufw is active. Then open `https://<server>:8421`,
accept the self-signed certificate once, and sign in as `root` or with an account in the
`wheel`, `sudo`, `admin` or `haznedar-admins` group.

Prefer a package? There is a signed apt and rpm repository on GitHub Pages, so updates come
with the system's own; see the [package repository](docs/install.md#package-repository). Each
release also has the `.deb` and `.rpm` (amd64).

Upgrade: run the same command again. Remove Haznedar and every change it made (your pools and
files stay):

```sh
sudo haznedar uninstall
```

Supported systems, and why others are not (yet): [docs/support.md](docs/support.md). Details:
[docs/install.md](docs/install.md) · Using it: [docs/usage.md](docs/usage.md) · The manual page:
[`haznedar(8)`](docs/man/haznedar.8) (`man ./haznedar.8`, also attached to each release).

<details>
<summary><b>Tested systems</b></summary>

Each passed the full install test on a real VM: one-command install, PAM sign-in, pool + user +
share through the API, SMB from a client, reboot, and an uninstall after which the system is
identical to before. All of them also passed the feature test (pool changes,
quotas, replication, backup, cloud sync, WebDAV, SFTP, FTP, S3, iSCSI, discovery, DLNA, settings
export). The dates and results are in [PROGRESS.md](PROGRESS.md).

| System | Recommended pool |
|---|---|
| Debian 12, Debian 13 | Btrfs RAID1 |
| Ubuntu 24.04, Ubuntu 26.04 | ZFS mirror |
| Fedora 44 | Btrfs RAID1 |
| Rocky Linux 10, AlmaLinux 9 | ZFS mirror (OpenZFS kmod) |
| Arch Linux | Btrfs RAID1 |
| openSUSE Tumbleweed | Btrfs RAID1 |
</details>

<details>
<summary><b>Build from source</b></summary>

Go (version in `go.mod`), Node.js 20+, PAM headers (`libpam0g-dev` / `pam-devel`):

```sh
git clone https://github.com/onurbaydas/haznedar && cd haznedar
make ui build-pam        # bin/haznedar with the web interface and PAM
make check               # gofmt, go vet, go test, svelte-check
scripts/release.sh       # release binaries (glibc 2.28, in a container)
```
</details>

Security problems: please report them privately, see [SECURITY.md](SECURITY.md).

<a id="contribute"></a>
## Contribute

Haznedar is built by one person together with AI coding agents (their rules are in
[AGENTS.md](AGENTS.md), which is also the best map of the code). It needs more eyes and hands
than a typical side project, and **every pull request is read and answered**.

**No server needed:** `cd web && npm install && npm run dev:demo` runs the whole interface
against the same pretend NAS as the online demo. `go test ./...` runs anywhere.

| ⏱️ | Pick one | What you touch |
|---|---|---|
| **As long as you like** | Translate the interface (a partial one helps too): [German](https://github.com/onurbaydas/haznedar/issues/6) · [Spanish](https://github.com/onurbaydas/haznedar/issues/7) · [French](https://github.com/onurbaydas/haznedar/issues/8) · [Russian](https://github.com/onurbaydas/haznedar/issues/9) · [Portuguese](https://github.com/onurbaydas/haznedar/issues/10) | one file of strings |
| **An evening** | An alert channel: [Telegram](https://github.com/onurbaydas/haznedar/issues/11) · [Matrix](https://github.com/onurbaydas/haznedar/issues/12) · [Pushover](https://github.com/onurbaydas/haznedar/issues/13) | Go, one function and a test |
| **An evening** | Tests: [users](https://github.com/onurbaydas/haznedar/issues/14) · [jobs](https://github.com/onurbaydas/haznedar/issues/15) · [sysrun](https://github.com/onurbaydas/haznedar/issues/16) | Go tests |
| **An evening** | [A man page](https://github.com/onurbaydas/haznedar/issues/31) · [shell completion](https://github.com/onurbaydas/haznedar/issues/32) · [an AUR package](https://github.com/onurbaydas/haznedar/issues/30) | docs, Go, packaging |
| **A weekend** | Run what is written but not yet tested: [pool changes](https://github.com/onurbaydas/haznedar/issues/21) · [adopt and ext4 quotas](https://github.com/onurbaydas/haznedar/issues/22) · [remote backups](https://github.com/onurbaydas/haznedar/issues/23) · [iSCSI on LVM, CHAP](https://github.com/onurbaydas/haznedar/issues/24) | the `dev/lab` scripts |

Not a coder? That helps just as much:

- 🧪 **Run it** on a system we have not tested ([Debian 11, Ubuntu 22.04, RHEL 8, Leap 16…](https://github.com/onurbaydas/haznedar/issues/18)) and tell us how it went in [#5](https://github.com/onurbaydas/haznedar/issues/5).
- 🔧 **Test what we cannot reach**: [arm64 boards](https://github.com/onurbaydas/haznedar/issues/19), [a real UPS](https://github.com/onurbaydas/haznedar/issues/26), [an Active Directory domain](https://github.com/onurbaydas/haznedar/issues/25).
- ♿ **Use it with a screen reader or only a keyboard** and [tell us what is hard](https://github.com/onurbaydas/haznedar/issues/33) ([what has been checked so far](ACCESSIBILITY.md)).
- 🌍 **Improve a translation** of this README in [`docs/i18n`](docs/i18n): they were written with an AI and native speakers will do better.
- 🔍 **Review the security-sensitive parts**: it runs as root and handles sign-in (`internal/auth`, `internal/api`). Report problems privately, see [SECURITY.md](SECURITY.md).
- 📣 **Tell someone** who runs a homelab or a family NAS.

All [good first issues](https://github.com/onurbaydas/haznedar/issues?q=is%3Aissue+is%3Aopen+label%3A%22good+first+issue%22) · [CONTRIBUTING.md](CONTRIBUTING.md) · Questions and ideas in [Discussions](https://github.com/onurbaydas/haznedar/discussions) · Found a bug? [Open an issue](https://github.com/onurbaydas/haznedar/issues/new/choose).

## Roadmap

1. **Proven everywhere it claims to work.** Finish running the features that are written but not
   yet tested on a VM ([docs/features.md](docs/features.md#in-progress-in-this-order)), then more
   distributions and arm64.
2. **Real hardware.** Test reports from real NAS boxes, USB disk enclosures and failing disks.
3. **Packages** for apt and dnf that work together with the ledger ([#29](https://github.com/onurbaydas/haznedar/issues/29)).

<p align="center">
  <b>If Haznedar is useful to you, a star helps others find it.</b><br><br>
  <a href="https://github.com/onurbaydas/haznedar/stargazers"><img src="https://img.shields.io/github/stars/onurbaydas/haznedar?style=for-the-badge&logo=github&color=187a4e&label=Star" alt="Star"></a>
  <a href="https://github.com/onurbaydas/haznedar/fork"><img src="https://img.shields.io/github/forks/onurbaydas/haznedar?style=for-the-badge&logo=github&color=3b5bdb&label=Fork" alt="Fork"></a>
  <a href="https://github.com/onurbaydas/haznedar/subscription"><img src="https://img.shields.io/github/watchers/onurbaydas/haznedar?style=for-the-badge&logo=github&color=2f9e44&label=Watch" alt="Watch"></a>
</p>

## License

Haznedar is free software under the **GNU Affero General Public License v3.0 or later**, see
[LICENSE](LICENSE). You may use, study, change and share it. If you offer a changed Haznedar to
others over a network, you must offer them its source code too.
