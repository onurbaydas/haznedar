# Try Haznedar in a VM

Haznedar changes a real system: it installs packages, writes service settings and formats the
disks you give it. To see what it does without touching a server you care about, give it a
throwaway virtual machine with two empty data disks. Everything below runs on your own Linux
desktop with KVM and `virt-install` (package `virt-install` on Debian, Ubuntu and Fedora).

Just want to click around? The [online demo](https://onurbaydas.github.io/haznedar/demo/) runs
in the browser with made-up data and needs nothing at all.

## 1. Make the VM

A Debian 13 cloud image, a 20 GB system disk based on it and two 10 GB disks for a pool:

```sh
mkdir -p ~/haznedar-try && cd ~/haznedar-try
curl -LO https://cloud.debian.org/images/cloud/trixie/latest/debian-13-generic-amd64.qcow2
qemu-img create -f qcow2 -b debian-13-generic-amd64.qcow2 -F qcow2 system.qcow2 20G
qemu-img create -f qcow2 data1.qcow2 10G
qemu-img create -f qcow2 data2.qcow2 10G

virt-install --connect qemu:///system --name haznedar-try --memory 2048 --vcpus 2 \
  --osinfo debian13 --import \
  --disk "$PWD/system.qcow2" --disk "$PWD/data1.qcow2" --disk "$PWD/data2.qcow2" \
  --network network=default --cloud-init root-password-generate=on --noautoconsole
```

`virt-install` prints the generated root password once: write it down. If the files are in
your home folder and `qemu:///system` cannot read them, move the folder to
`/var/lib/libvirt/images/`.

## 2. Install Haznedar inside it

Open the console (`virsh --connect qemu:///system console haznedar-try`, leave with `Ctrl+]`),
sign in as `root` with the generated password (press Enter once if no login prompt shows).
Debian asks you to change it right away: type the generated one again, then a new one of
your own, which is also what you sign in to Haznedar with. Then:

```sh
apt-get update && apt-get install -y curl
curl -fsSL https://github.com/onurbaydas/haznedar/releases/latest/download/install.sh | sh
ip -4 addr show scope global
```

## 3. Use it

Open `https://<the VM's address>:8421` on your desktop, accept the self-signed certificate and
sign in as `root`. Make a pool from the two 10 GB disks, a user and a share, and connect to the
share from your desktop (`smb://<address>/<share>` in the file manager).

## 4. Throw it away

Uninstalling first shows what Haznedar puts back:

```sh
haznedar uninstall     # inside the VM: every change undone, pools and files kept
```

The pool is no longer mounted after that (its mount unit was Haznedar's), but its files are
still on the disks. To see them: `mount -o ro /dev/vdb /mnt && ls /mnt` for Btrfs, or
`zpool import <pool>` for ZFS.

Then remove the VM, its disks and the storage pool `virt-install` made for the folder:

```sh
virsh --connect qemu:///system destroy haznedar-try
virsh --connect qemu:///system undefine haznedar-try
virsh --connect qemu:///system pool-destroy haznedar-try
virsh --connect qemu:///system pool-undefine haznedar-try
rm -r ~/haznedar-try
```

<sub>These steps were last run end to end on 2026-12-09 (Fedora 44 desktop, virt-install 5.1,
Debian 13 cloud image, Haznedar v0.2.1).</sub>

## From a clone of the repository

The test lab does step 1 for you, with three 4 GB data disks and SSH access as root (it needs
the cloud image in `~/.cache/haznedar-lab/images/debian-13.qcow2` and a libvirt storage pool
named `VMs`; see the top of [`dev/lab/lab.sh`](../dev/lab/lab.sh)):

```sh
dev/lab/lab.sh up debian-13 try
dev/lab/lab.sh ssh try 'curl -fsSL https://github.com/onurbaydas/haznedar/releases/latest/download/install.sh | sh'
dev/lab/lab.sh ip try
dev/lab/lab.sh down try      # when you are done
```
