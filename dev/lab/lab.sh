#!/usr/bin/env bash
# Haznedar test lab: throwaway virtual machines from distribution cloud images, used to test
# every supported system for real (docs/support.md lists what was tested where).
#
#   dev/lab/lab.sh up <distro> [name]   # start a VM (distro = image name, e.g. debian-13)
#   dev/lab/lab.sh ssh <name> [cmd…]    # shell or command in the VM (as root)
#   dev/lab/lab.sh put <name> <file> <dest>
#   dev/lab/lab.sh ip <name>
#   dev/lab/lab.sh down <name>          # destroy the VM and its disks
#   dev/lab/lab.sh list
#   dev/lab/lab.sh pull <name> <vdX>         # take a disk out of the running VM (a failed disk)
#   dev/lab/lab.sh plug <name> <vdX> [size]  # put a new, empty disk in (default 4G); prints its serial
#   dev/lab/lab.sh grow <name> <vdX> <size>  # make a disk bigger while the VM runs (e.g. 6G)
#   dev/lab/lab.sh tidy <name>               # remove the plugged disks, restart with the VM's own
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
SSHOPTS=(-i "$KEY" -o BatchMode=yes -o StrictHostKeyChecking=no -o UserKnownHostsFile=/dev/null -o LogLevel=ERROR -o ConnectTimeout=5)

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
	local lshell=/bin/bash unlock="" labextra="" boot=""
	# Alpine: no bash in the base system, and its sshd (no PAM) refuses keys for a locked
	# account, which is how tiny-cloud leaves it; "*" has no password but is not locked.
	case $distro in alpine*) lshell=/bin/sh unlock=$'\n    lock_passwd: false\n    passwd: "*"' labextra=$'\n    doas: ["permit nopass lab"]'
		# root exists already, so its locked "!*" stays: unlock it the same way.
		boot=$'bootcmd:\n  - sed -i -E \'s/^root:![^:]*:/root:*:/\' /etc/shadow\n' ;;
	esac
	cat >"$tmp/user-data" <<UD
#cloud-config
hostname: hz-$name
disable_root: false
ssh_pwauth: false
users:
  - name: root$unlock
    ssh_authorized_keys: ["$(cat "$KEY.pub")"]
  - name: lab
    sudo: ALL=(ALL) NOPASSWD:ALL
    shell: $lshell$unlock$labextra
    ssh_authorized_keys: ["$(cat "$KEY.pub")"]
${boot}runcmd:
  - [sh, -c, "sed -i 's/^#*PermitRootLogin.*/PermitRootLogin prohibit-password/' /etc/ssh/sshd_config; (systemctl restart sshd || systemctl restart ssh || rc-service sshd restart) 2>/dev/null || true"]
UD
	printf 'instance-id: hz-%s\nlocal-hostname: hz-%s\n' "$name" "$name" >"$tmp/meta-data"
	local mk
	mk=$(command -v genisoimage || command -v mkisofs) || die "mkisofs or genisoimage needed"
	"$mk" -quiet -output "$tmp/seed.iso" -volid cidata -joliet -rock "$tmp/user-data" "$tmp/meta-data"
	upload "$tmp/seed.iso" "hz-$name-seed.iso"
	local pp
	pp=$(V pool-dumpxml "$POOL" | sed -n 's|.*<path>\(.*\)</path>.*|\1|p' | head -n1)
	# Alpine's virt kernel has no IDE CD-ROM driver: its seed goes in as a virtio disk (vde).
	local seed="path=$pp/hz-$name-seed.iso,device=cdrom"
	case $distro in alpine*) seed="path=$pp/hz-$name-seed.iso,device=disk,bus=virtio,format=raw,readonly=on" ;; esac
	virt-install -q --connect "$CONN" --name "hz-$name" --memory 2048 --vcpus 2 --cpu host-passthrough \
		--osinfo detect=on,require=off --import --graphics none --noautoconsole \
		--disk "path=$pp/hz-$name.qcow2,bus=virtio,discard=unmap" \
		--disk "path=$pp/hz-$name-vdb.qcow2,bus=virtio,discard=unmap,serial=HZLAB-$name-B" \
		--disk "path=$pp/hz-$name-vdc.qcow2,bus=virtio,discard=unmap,serial=HZLAB-$name-C" \
		--disk "path=$pp/hz-$name-vdd.qcow2,bus=virtio,discard=unmap,serial=HZLAB-$name-D" \
		--disk "$seed" \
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
	# Disks put in later with plug.
	V vol-list "$POOL" | awk -v p="hz-$name-new-" 'index($1, p) == 1 {print $1}' | while read -r v; do
		V vol-delete --pool "$POOL" "$v" >/dev/null 2>&1 || true
	done
	echo "hz-$name removed"
}

# A pulled disk is gone from the VM at once, as when a disk dies or is unplugged; its volume
# stays, so the same test can be run again after "down".
cmd_pull() {
	V detach-disk "hz-$1" "$2" --live >/dev/null
	echo "pulled $2 from hz-$1"
}

cmd_plug() {
	local name=$1 dev=$2 size=${3:-4G} vol serial
	serial="HZN$(date +%s | tail -c 9)$dev" # at most 20 characters for virtio
	vol="hz-$name-new-$dev-$serial.qcow2"
	V vol-create-as "$POOL" "$vol" "$size" --format qcow2 >/dev/null
	V attach-disk "hz-$name" "$(V vol-path --pool "$POOL" "$vol")" "$dev" --driver qemu --subdriver qcow2 \
		--targetbus virtio --serial "$serial" --live >/dev/null
	# The guest may give it another name than dev: find it as /dev/disk/by-id/virtio-<serial>.
	echo "$serial"
}

cmd_tidy() {
	local name=$1 t src
	V domblklist "hz-$name" | while read -r t src; do
		case $src in *"hz-$name-new-"*) V detach-disk "hz-$name" "$t" --live >/dev/null 2>&1 || true ;; esac
	done
	V vol-list "$POOL" | awk -v p="hz-$name-new-" 'index($1, p) == 1 {print $1}' | while read -r v; do
		V vol-delete --pool "$POOL" "$v" >/dev/null 2>&1 || true
	done
	# Power off and on: pulled disks are back, as in the VM's definition. Sync first: a power
	# cut loses what the guest had not written yet.
	(cmd_ssh "$name" sync) >/dev/null 2>&1 || true
	V destroy "hz-$name" >/dev/null 2>&1 || true
	V start "hz-$name" >/dev/null
	for _ in $(seq 1 100); do (cmd_ssh "$name" true) 2>/dev/null && break; sleep 3; done
	echo "hz-$name back with its own disks"
}

cmd_grow() {
	V blockresize "hz-$1" "$2" "$3" >/dev/null
	echo "grew $2 of hz-$1 to $3"
}

case "${1:-}" in
up) shift; cmd_up "$@" ;;
ssh) shift; cmd_ssh "$@" ;;
put) shift; cmd_put "$@" ;;
ip) ip_of "$2" ;;
down) shift; cmd_down "$@" ;;
list) V list --all | grep ' hz-' || true ;;
pull) shift; cmd_pull "$@" ;;
plug) shift; cmd_plug "$@" ;;
grow) shift; cmd_grow "$@" ;;
tidy) shift; cmd_tidy "$@" ;;
*) sed -n '2,16p' "$0"; exit 1 ;;
esac
