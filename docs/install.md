# Installing Haznedar

## One command

```sh
curl -fsSL https://github.com/onurbaydas/haznedar/releases/latest/download/install.sh | sudo sh
```

What happens, in order:

1. `install.sh` checks that this is Linux with systemd or OpenRC and glibc or musl, and picks the
   build for the processor and C library (see [supported systems](support.md)).
2. It downloads `haznedar-linux-<arch>` (`haznedar-linux-<arch>-musl` on Alpine) and `SHA256SUMS` from the release and refuses to go on if
   the checksum does not match. Everything goes to a temporary directory that is removed at the end.
3. It runs `haznedar install`, which makes these changes, each recorded in Haznedar's ledger:
   - installs `smartmontools` for disk health (with its dependencies, through the system's
     package manager);
   - copies the program to `/usr/local/bin/haznedar`;
   - on Alpine, installs util-linux's `lsblk`, `findmnt`, `wipefs` and `blkid` (busybox's lack
     options Haznedar uses);
   - writes `/etc/pam.d/haznedar`, which uses the system's own sign-in rules (not on Alpine:
     the musl build checks `/etc/shadow`, as Alpine's own login does);
   - writes `/etc/systemd/system/haznedar.service` (or `/etc/init.d/haznedar` on OpenRC) and
     enables it;
   - opens port 8421/tcp when firewalld or ufw is active.
4. It starts the service and waits until the web interface answers. If it does not, the first
   installation is undone completely.

Then open `https://<server>:8421`. Sign in with `root` or an account that is a member of `wheel`,
`sudo`, `admin` or `haznedar-admins` (the list can be changed under Settings).

### Options

```sh
curl -fsSL …/install.sh | sudo sh -s -- --version v0.1.0   # a specific release
sudo sh install.sh --binary ./haznedar-linux-amd64          # offline, with a binary you have
```

## Packages

Every release also has a `.deb` (Debian, Ubuntu) and an `.rpm` (RHEL, AlmaLinux, Rocky, Fedora,
openSUSE) for amd64. Install them from the [package repository](#package-repository), which then
brings updates with the system's own updates. You can also download one from the
[latest release](https://github.com/onurbaydas/haznedar/releases/latest), check it against
`SHA256SUMS`, and install it with the package manager:

```sh
sudo apt install ./haznedar_<version>_amd64.deb         # Debian, Ubuntu
sudo dnf install ./haznedar-<version>-1.x86_64.rpm      # RHEL family, Fedora
sudo zypper install ./haznedar-<version>-1.x86_64.rpm   # openSUSE
```

How the work is divided between the package and Haznedar's ledger:

- The package owns the program (`/usr/bin/haznedar`), the man page, the documentation and the
  bash, zsh and fish completions. It
  recommends `smartmontools`, which apt, dnf and zypper install by default.
- After installing or upgrading, the package runs `haznedar install`. That sets up the PAM file, the
  service and the firewall port exactly as above, recorded in the ledger, and starts the service.
  If Haznedar was installed with `install.sh` before, the copy in `/usr/local/bin` is removed and
  everything else stays as it is.
- Before removal, the package runs `haznedar uninstall --package`, which undoes every recorded
  change. There is one case where it cannot: Haznedar installed packages for a feature (Samba for
  shares, for example), or features are set up. apt, dnf and zypper cannot run while they are
  removing Haznedar, so the removal stops, nothing is changed, and you are told to run
  `sudo haznedar uninstall` first. After that, remove the package again.
- Upgrades go through the package manager. `install.sh` refuses to run on a system where Haznedar
  came from a package.
- To take away everything the package brought, use `sudo apt purge --autoremove haznedar`. A plain
  `apt remove` leaves `smartmontools` and its configuration files, as apt does with every
  recommended package. dnf removes `smartmontools` together with Haznedar. If your system does
  not install recommended packages (`solver.onlyRequires = true` in zypper, as in some openSUSE
  images, or `--no-install-recommends`), install `smartmontools` yourself to see disk health.
- If dnf refuses the removal for the reason above, it has already removed `smartmontools` in the same
  transaction; that is how dnf works. Haznedar keeps running without disk health until you finish
  with `sudo haznedar uninstall` and `dnf remove haznedar`.
- A system that was installed with `install.sh` and then switched to the package also refuses the
  first removal: the `smartmontools` that Haznedar installed itself can only be removed by
  `haznedar uninstall`.

Tested on 2026-12-09, each time comparing the system with a snapshot taken before the install:

| System | Install, upgrade | Remove with features set up | Result after removal |
|---|---|---|---|
| Ubuntu 24.04 | apt, 0.3.0 → 0.3.1 | refused; after `haznedar uninstall` removed | identical (after `purge --autoremove`) |
| Ubuntu 24.04, install.sh first | the copy in `/usr/local/bin` removed | refused (smartmontools); then removed | identical |
| Debian 12 | apt | — | identical |
| AlmaLinux 9 | dnf, 0.3.0 → 0.3.1 | refused; after `haznedar uninstall` removed | identical |
| openSUSE Tumbleweed | zypper | — | identical |

### Arch Linux (AUR)

[`packaging/aur`](../packaging/aur) holds a `haznedar-bin` PKGBUILD. It downloads the release
binary and the man page, checks them against the release's SHA-256 sums, and puts them in place.
Unlike the `.deb` and `.rpm`, it runs nothing: pacman has no way to stop a removal, so Haznedar's
own setup and its undoing stay in your hands.

```sh
git clone https://github.com/onurbaydas/haznedar && cd haznedar/packaging/aur
makepkg -si                 # needs base-devel
sudo haznedar install       # set it up (recorded in the ledger)
# to remove:
sudo haznedar uninstall     # undo every change; your data stays
sudo pacman -R haznedar-bin
```

Tested on 2026-12-19 on Arch Linux: built with `makepkg`, set up, signed in over HTTPS, undone
and removed; the system was identical to a snapshot taken before. The package is not on the AUR
itself yet.

## Package repository

GitHub Pages serves a signed apt repository and a signed rpm repository at
`https://onurbaydas.github.io/haznedar/`. A workflow rebuilds both after every release from the
packages of all releases (`.github/workflows/repo.yml`, `scripts/repo.sh`).

The signing key (RSA 4096) has this fingerprint. Check it before you trust the key:

```
5F64 B296 64D7 AF42 7F42  34D5 9C20 5C82 4875 3306
```

The same key is in this repository as [`packaging/haznedar.asc`](../packaging/haznedar.asc).

**Debian, Ubuntu**

```sh
sudo install -d -m 0755 /etc/apt/keyrings
curl -fsSL https://onurbaydas.github.io/haznedar/haznedar.gpg | sudo tee /etc/apt/keyrings/haznedar.gpg >/dev/null
curl -fsSL https://onurbaydas.github.io/haznedar/haznedar.sources | sudo tee /etc/apt/sources.list.d/haznedar.sources >/dev/null
sudo apt update && sudo apt install haznedar
```

**RHEL, AlmaLinux, Rocky, Fedora**

```sh
sudo curl -fsSL -o /etc/yum.repos.d/haznedar.repo https://onurbaydas.github.io/haznedar/haznedar.repo
sudo dnf install haznedar        # asks you to accept the key: compare the fingerprint
```

**openSUSE**

```sh
sudo rpm --import https://onurbaydas.github.io/haznedar/haznedar.asc
sudo zypper addrepo https://onurbaydas.github.io/haznedar/haznedar.repo
sudo zypper install haznedar
```

Updates then come with `apt upgrade`, `dnf upgrade` or `zypper update`. The repository signs the
`InRelease` file (apt), every rpm, and `repomd.xml` (dnf and zypper check both). With a wrong key,
apt reports "NO_PUBKEY" and dnf reports "Bad GPG signature", and neither installs anything; both
were tried.

To stop using the repository after removing the package:

```sh
sudo rm /etc/apt/sources.list.d/haznedar.sources /etc/apt/keyrings/haznedar.gpg   # Debian, Ubuntu
sudo rm /etc/yum.repos.d/haznedar.repo && sudo rpm -e gpg-pubkey-48753306           # RHEL family
sudo zypper removerepo haznedar && sudo rpm -e gpg-pubkey-48753306                 # openSUSE
```

Tested on 2026-12-09 with the repository built by `scripts/repo.sh`, served to the VM as files.
Each run went through these steps: add the repository; check that a wrong key is refused; install
0.3.0 and upgrade to 0.3.1; remove the package and the repository. Ubuntu 24.04 (apt),
AlmaLinux 9 (dnf) and openSUSE Tumbleweed (zypper) were each identical to the snapshot taken
before. Then, with the published repository, the commands above exactly as written, on the
same three systems: install from GitHub Pages, the service answers, removal leaves the system
identical.

## The certificate

The web interface uses HTTPS from the start, with a certificate the server makes for itself at
the first start (`/var/lib/haznedar/tls.crt` and `tls.key`). Browsers warn about it once because
no public authority signed it. To use your own certificate, replace both files (PEM) and run
`sudo systemctl restart haznedar`. Behind a reverse proxy that terminates TLS, run the service with
`serve -tls off -listen 127.0.0.1:8421` through a systemd drop-in (`systemctl edit haznedar`). The
session cookie is always marked `Secure`, so the browser must reach Haznedar over HTTPS: directly,
or through the proxy. Plain `http://` sign-ins do not stay signed in.

## Shell completion

The packages install completions for bash, zsh and fish. After `install.sh`, print one and put
it where your shell looks (it is not recorded in the ledger, so remove it yourself when you
remove Haznedar):

```sh
haznedar completion bash | sudo tee /etc/bash_completion.d/haznedar >/dev/null
haznedar completion zsh  > "${fpath[1]}/_haznedar"
haznedar completion fish > ~/.config/fish/completions/haznedar.fish
```

## Upgrading

With a package: install the newer package. Otherwise run the installer again. `haznedar install` replaces the program, restarts the service, and
records the change so that an uninstall still removes everything.

## Uninstalling

```sh
sudo haznedar uninstall
```

Every recorded change is undone, newest first: shares are no longer served, Samba/NFS
configuration, mount units, firewall rules and the packages Haznedar installed are removed, and
files that installers of those packages changed are put back. Then Haznedar's own service,
program and state directory are removed.

What stays, always: your pools and every file on them, snapshots, the accounts' data, and the
encryption keys in `/etc/haznedar/keys` (without them encrypted pools could not be opened again).
Packages that you started to use yourself in the meantime are kept too, and the uninstall says so.
Pools are no longer mounted afterwards, because their mount units were Haznedar's: import or
mount them again with the file system's own tools (`zpool import`, `mount`, `mdadm --assemble`),
or install Haznedar again and adopt them (adopting is written but not yet tested on a VM, see #22).
