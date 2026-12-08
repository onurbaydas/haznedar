#!/usr/bin/env bash
# Haznedar test lab: throwaway virtual machines from distribution cloud images, used to test
# every supported system for real (docs/support-matrix.md lists what was tested where).
#
#   dev/lab/lab.sh up <distro> [name]   # start a VM (distro = image name, e.g. debian-13)
#   dev/lab/lab.sh ssh <name> [cmd…]    # shell or command in the VM (as root)
#   dev/lab/lab.sh put <name> <file> <dest>
#   dev/lab/lab.sh ip <name>
#   dev/lab/lab.sh down <name>          # destroy the VM and its disks
#   dev/lab/lab.sh list
#
# Needs: libvirt (qemu:///system, member of the libvirt group), a storage pool (LAB_POOL,
# default "VMs"), the "default" NAT network, mkisofs or genisoimage, and cloud images in
# LAB_IMAGES (default ~/.cache/haznedar-lab/images/<distro>.qcow2).
# Each VM gets three extra 4 GiB disks (vdb, vdc, vdd) for RAID, pool and file system tests.
set -euo pipefail

CONN=qemu:///system
POOL=${LAB_POOL:-VMs}
IMAGES=${LAB_IMAGES:-$HOME/.cache/haznedar-lab/images}
STATE=${LAB_STATE:-$HOME/.cache/haznedar-lab}
KEY=$STATE/id_ed25519
V() { virsh -q -c "$CONN" "$@"; }
die() { echo "lab: $*" >&2; exit 1; }

[ -f "$KEY" ] || ssh-keygen -q -t ed25519 -N '' -C haznedar-lab -f "$KEY"
SSHOPTS=(-i "$KEY" -o StrictHostKeyChecking=no -o UserKnownHostsFile=/dev/null -o LogLevel=ERROR -o ConnectTimeout=5)

ip_of() {
	local mac
	mac=$(V domiflist "hz-$1" | awk 'NR==1{print $5}')
	V net-dhcp-leases default | awk -v m="$mac" '$3==m{split($5,a,"/"); print a[1]}' | tail -n1
}

vol_exists() { V vol-info --pool "$POOL" "$1" >/dev/null 2>&1; }

upload() { # upload <file> <volname>
	local size
	size=$(stat -c %s "$1")
	V vol-create-as "$POOL" "$2" "$size" --format raw >/dev/null
	V vol-upload --pool "$POOL" "$2" "$1"
}

cmd_up() {
	local distro=$1 name=${2:-$1}
	local img=$IMAGES/$distro.qcow2
	[ -f "$img" ] || die "no image $img"
	local base=hz-base-$distro.qcow2
	if ! vol_exists "$base"; then
		echo "uploading base image $distro"
		local size
		size=$(stat -c %s "$img")
		V vol-create-as "$POOL" "$base" "$size" --format qcow2 >/dev/null
		V vol-upload --pool "$POOL" "$base" "$img"
	fi
	V dominfo "hz-$name" >/dev/null 2>&1 && die "hz-$name exists (lab.sh down $name)"
	V vol-create-as "$POOL" "hz-$name.qcow2" 24G --format qcow2 --backing-vol "$base" --backing-vol-format qcow2 >/dev/null
	for d in b c d; do
		V vol-create-as "$POOL" "hz-$name-vd$d.qcow2" 4G --format qcow2 >/dev/null
	done
	local tmp
	tmp=$(mktemp -d)
	trap 'rm -rf "$tmp"' RETURN
	cat >"$tmp/user-data" <<UD
#cloud-config
hostname: hz-$name
disable_root: false
ssh_pwauth: false
users:
  - name: root
    ssh_authorized_keys: ["$(cat "$KEY.pub")"]
  - name: lab
    sudo: ALL=(ALL) NOPASSWD:ALL
    shell: /bin/bash
    ssh_authorized_keys: ["$(cat "$KEY.pub")"]
runcmd:
  - [sh, -c, "sed -i 's/^#*PermitRootLogin.*/PermitRootLogin prohibit-password/' /etc/ssh/sshd_config; (systemctl restart sshd || systemctl restart ssh) 2>/dev/null || true"]
UD
	printf 'instance-id: hz-%s\nlocal-hostname: hz-%s\n' "$name" "$name" >"$tmp/meta-data"
	local mk
	mk=$(command -v genisoimage || command -v mkisofs) || die "mkisofs or genisoimage needed"
	"$mk" -quiet -output "$tmp/seed.iso" -volid cidata -joliet -rock "$tmp/user-data" "$tmp/meta-data"
	upload "$tmp/seed.iso" "hz-$name-seed.iso"
	local pp
	pp=$(V pool-dumpxml "$POOL" | sed -n 's|.*<path>\(.*\)</path>.*|\1|p' | head -n1)
	virt-install -q --connect "$CONN" --name "hz-$name" --memory 2048 --vcpus 2 --cpu host-passthrough \
		--osinfo detect=on,require=off --import --graphics none --noautoconsole \
		--disk "path=$pp/hz-$name.qcow2,bus=virtio,discard=unmap" \
		--disk "path=$pp/hz-$name-vdb.qcow2,bus=virtio,discard=unmap,serial=HZLAB-$name-B" \
		--disk "path=$pp/hz-$name-vdc.qcow2,bus=virtio,discard=unmap,serial=HZLAB-$name-C" \
		--disk "path=$pp/hz-$name-vdd.qcow2,bus=virtio,discard=unmap,serial=HZLAB-$name-D" \
		--disk "path=$pp/hz-$name-seed.iso,device=cdrom" \
		--network network=default,model=virtio
	echo -n "waiting for hz-$name"
	local ip=""
	for _ in $(seq 1 120); do
		ip=$(ip_of "$name" || true)
		if [ -n "$ip" ] && ssh "${SSHOPTS[@]}" "root@$ip" true 2>/dev/null; then
			echo " ready at $ip"
			ssh "${SSHOPTS[@]}" "root@$ip" 'cloud-init status --wait >/dev/null 2>&1 || true'
			return 0
		fi
		echo -n .
		sleep 3
	done
	die "hz-$name did not come up"
}

cmd_ssh() {
	local name=$1
	shift
	local ip
	ip=$(ip_of "$name")
	[ -n "$ip" ] || die "no address for hz-$name"
	ssh "${SSHOPTS[@]}" "root@$ip" "$@"
}

cmd_put() {
	local ip
	ip=$(ip_of "$1")
	scp -q "${SSHOPTS[@]}" "$2" "root@$ip:$3"
}

cmd_down() {
	local name=$1
	V destroy "hz-$name" >/dev/null 2>&1 || true
	V undefine "hz-$name" >/dev/null 2>&1 || true
	for v in "hz-$name.qcow2" "hz-$name-vdb.qcow2" "hz-$name-vdc.qcow2" "hz-$name-vdd.qcow2" "hz-$name-seed.iso"; do
		V vol-delete --pool "$POOL" "$v" >/dev/null 2>&1 || true
	done
	echo "hz-$name removed"
}

case "${1:-}" in
up) shift; cmd_up "$@" ;;
ssh) shift; cmd_ssh "$@" ;;
put) shift; cmd_put "$@" ;;
ip) ip_of "$2" ;;
down) shift; cmd_down "$@" ;;
list) V list --all | grep ' hz-' || true ;;
*) sed -n '2,16p' "$0"; exit 1 ;;
esac
