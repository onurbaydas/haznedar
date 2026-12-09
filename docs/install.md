# Installing Haznedar

## One command

```sh
curl -fsSL https://github.com/onurbaydas/haznedar/releases/latest/download/install.sh | sudo sh
```

What happens, in order:

1. `install.sh` checks that this is Linux with systemd or OpenRC and glibc, and picks the build
   for the processor (see [supported systems](support.md)).
2. It downloads `haznedar-linux-<arch>` and `SHA256SUMS` from the release and refuses to go on if
   the checksum does not match. Everything goes to a temporary directory that is removed at the end.
3. It runs `haznedar install`, which makes these changes, each recorded in Haznedar's ledger:
   - installs `smartmontools` for disk health (with its dependencies, through the system's
     package manager);
   - copies the program to `/usr/local/bin/haznedar`;
   - writes `/etc/pam.d/haznedar`, which uses the system's own sign-in rules;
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

## The certificate

The web interface uses HTTPS from the start, with a certificate the server makes for itself at
the first start (`/var/lib/haznedar/tls.crt` and `tls.key`). Browsers warn about it once because
no public authority signed it. To use your own certificate, replace both files (PEM) and run
`sudo systemctl restart haznedar`. Behind a reverse proxy that terminates TLS, run the service with
`serve -tls off -listen 127.0.0.1:8421` through a systemd drop-in (`systemctl edit haznedar`).

## Upgrading

Run the installer again. `haznedar install` replaces the program, restarts the service, and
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
