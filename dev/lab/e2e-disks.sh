#!/usr/bin/env bash
# shellcheck disable=SC2015,SC2016 # pass/fail never fail themselves; the quoted text runs on the VM
# Disk failures and disk changes, end to end on one lab VM, with disks really taken out of and
# put into the running VM (dev/lab/lab.sh pull/plug):
#
#   dev/lab/e2e-disks.sh <vm> mdraid|zfs|btrfs [xfs|ext4]
#   dev/lab/e2e-disks.sh <vm> lvm
#
# Redundant pools (mdraid RAID 1, ZFS mirror, Btrfs RAID 1), on 200 MB of random data whose
# checksum is checked after every step:
#   1. a disk is pulled: the pool shows degraded, a critical alert opens, the data reads
#   2. the VM reboots with the disk still missing: the pool comes back (degraded) and serves
#   3. a new disk is put in and replaces the missing one; the pool is healthy, the alert closes
#   4. both disks are replaced by larger ones while the pool runs, one right after the other;
#      the old disks leave and the pool grows to the new size
#   5. one more disk: a third mirror copy (mdraid, ZFS) or a profile conversion to raid1c3
#      (Btrfs)
#   6. a reboot, then an uninstall that leaves the system as it was and the data on the disks
# LVM: a disk added (the thin pool grows), a working disk replaced (pvmove), a reboot.
#
# The VM's original extra disks (vdb, vdc, vdd) must be empty or hold only an earlier run of
# this test; the disks put in are deleted at the end and the VM is restarted with its own.
set -euo pipefail
cd "$(dirname "$0")/../.."
VM=$1 TYPE=$2 FS=${3:-ext4}
L=dev/lab/lab.sh
pass() { printf '\033[1;32mPASS\033[0m %s\n' "$*"; }
fail() { printf '\033[1;31mFAIL\033[0m %s\n' "$*"; H 'haznedar pools; cat /proc/mdstat 2>/dev/null; zpool status 2>/dev/null; btrfs filesystem show 2>/dev/null' || true; exit 1; }
step() { printf '\033[1;36m==>\033[0m %s\n' "$*"; }
H() { $L ssh "$VM" "$@"; }
js() { python3 -c "import json,sys; d=json.load(sys.stdin); print($1)"; }
pool() { H 'haznedar pools' | js "$1"; }
health() { pool "d[0]['health']"; }
size() { H 'findmnt -bno SIZE /srv/haznedar/data 2>/dev/null || zfs get -Hpo value available data'; }
data_ok() { H 'sha256sum --quiet -c /root/blob.sum' && pass "data intact ($*)" || fail "data changed ($*)"; }
alert_open() { H 'haznedar alerts' | js "any(a['id']=='pool:data:health' for a in d)"; }
# Kernel name of a disk put in with plug (the guest may reuse a free name).
kname() { H "basename \$(readlink -f /dev/disk/by-id/virtio-$1)"; }
plug() { # plug TARGET SIZE: put a new disk in, print its kernel name and its serial
	local ser
	ser=$($L plug "$VM" "$1" "$2" | tail -n1)
	for _ in $(seq 1 20); do H "test -e /dev/disk/by-id/virtio-$ser" && break; sleep 1; done
	echo "$(kname "$ser") $ser"
}
wait_copy() { # until no rebuild, resilver, replace or balance runs
	for _ in $(seq 1 300); do
		A=$(pool "d[0].get('activity') or ''")
		B=$(H 'grep -E "recovery|resync|reshape|replace" /proc/mdstat 2>/dev/null; zpool status data 2>/dev/null | grep -E "resilver in progress"; btrfs replace status -1 /srv/haznedar/data 2>/dev/null | grep -E "% done"; btrfs balance status /srv/haznedar/data 2>/dev/null | grep -i running' || true)
		[ -z "$A$B" ] && return 0
		sleep 3
	done
	fail "a copy did not finish in 15 minutes"
}
settle() { # wait_copy, then one pass of the monitor, which lets replaced disks go and grows
	wait_copy
	# The monitor runs every 5 minutes; "haznedar alerts" runs the same check at once.
	H 'haznedar alerts >/dev/null'
}
reboot_vm() {
	H 'systemctl reboot' >/dev/null 2>&1 || true
	sleep 15
	for _ in $(seq 1 100); do H true 2>/dev/null && break; sleep 3; done
	H 'for i in $(seq 1 60); do curl -sk -o /dev/null https://127.0.0.1:8421/healthz && break; sleep 1; done'
}

step "clean up an earlier run and install"
# udev assembles an array again as soon as it was stopped, so stopping and wiping is repeated;
# mdadm may be gone (the uninstall removes it when Haznedar installed it): /sys stops arrays.
H 'haznedar uninstall --yes; zpool destroy -f data; umount /srv/haznedar/data; vgremove -ff -y data; for i in 1 2 3; do for m in /sys/block/md*/md/array_state; do test -f $m && echo clear > $m; done; for d in /dev/vd[b-z]; do test -b $d && wipefs -aq $d; done; sleep 1; done; true' >/dev/null 2>&1 || true
$L put "$VM" dev/lab/snapshot.sh /root/snapshot.sh
H 'sh /root/snapshot.sh /root/disks-before.txt'
$L put "$VM" dist/haznedar-linux-amd64 /root/hz
$L put "$VM" scripts/install.sh /root/install.sh
H 'sh /root/install.sh --binary /root/hz >/dev/null' || fail install

case $TYPE in
mdraid) CREATE="{\"name\":\"data\",\"type\":\"mdraid\",\"layout\":\"raid1\",\"fs\":\"$FS\",\"disks\":[\"vdb\",\"vdc\"]}" ;;
zfs) CREATE='{"name":"data","type":"zfs","layout":"mirror","disks":["vdb","vdc"]}' ;;
btrfs) CREATE='{"name":"data","type":"btrfs","layout":"raid1","disks":["vdb","vdc"]}' ;;
lvm) CREATE='{"name":"data","type":"lvm","layout":"linear","disks":["vdb"]}' ;;
*) fail "type $TYPE" ;;
esac
step "create a $TYPE pool and write 200 MB"
H "haznedar pool-create '$CREATE'" >/dev/null || fail "pool-create"
MP=$(pool "d[0].get('mountpoint', '')")
if [ "$TYPE" = lvm ]; then
	# An LVM pool has no file system of its own: the data goes on a thin volume in it.
	H 'lvcreate -q -V 300M -T data/thinpool -n e2e >/dev/null && dd if=/dev/urandom of=/root/blob bs=1M count=200 status=none && dd if=/root/blob of=/dev/data/e2e bs=1M oflag=direct status=none && sha256sum </root/blob >/root/blob.want && rm /root/blob && sync'
	data_ok() { H 'head -c 209715200 /dev/data/e2e | sha256sum | cmp -s - /root/blob.want' && pass "data intact ($*)" || fail "data changed ($*)"; }
else
	H "dd if=/dev/urandom of=$MP/blob bs=1M count=200 status=none && sha256sum $MP/blob > /root/blob.sum && sync"
fi
settle
[ "$(health)" = online ] && pass "pool online" || fail "pool not online"

if [ "$TYPE" = lvm ]; then
	step "add a disk: the thin pool grows"
	B=$(H 'lvs --noheadings -o lv_size --units b --nosuffix data/thinpool')
	H "haznedar pool-disks data '{\"action\":\"add\",\"disks\":[\"vdc\"]}'" >/dev/null || fail "add"
	A=$(H 'lvs --noheadings -o lv_size --units b --nosuffix data/thinpool')
	[ "${A// /}" -gt "${B// /}" ] && pass "thin pool grew ($B → $A bytes)" || fail "thin pool did not grow"
	step "replace a working disk (pvmove)"
	read -r NEW _ <<<"$(plug vde 4G)"
	H "haznedar pool-disks data '{\"action\":\"replace\",\"member\":\"/dev/vdb\",\"disks\":[\"$NEW\"]}'" >/dev/null || fail "replace"
	H 'pvs --noheadings -o pv_name,vg_name' | grep -q '/dev/vdb .*data' && fail "vdb still in the volume group" || pass "vdb left the volume group"
	data_ok "after pvmove"
	reboot_vm
	[ "$(health)" = online ] && pass "online after reboot" || fail "not online after reboot"
	data_ok "after reboot"
else
	step "1. pull a disk"
	$L pull "$VM" vdc >/dev/null
	sleep 5
	H 'haznedar alerts >/dev/null' # the monitor's check, now
	[ "$(health)" = degraded ] && pass "pool degraded" || fail "pool not degraded: $(health)"
	[ "$(alert_open)" = True ] && pass "critical alert open" || fail "no alert"
	data_ok "degraded"

	step "2. reboot with the disk missing"
	reboot_vm
	if [ "$TYPE" = btrfs ]; then
		# Btrfs does not mount with a disk missing: Haznedar says so, and the admin mounts it degraded.
		H "haznedar pools" | grep -q "not mounted: mount it degraded" && pass "says the pool needs a degraded mount" || fail "no word of the missing disk"
		H "haznedar pool-mount-degraded data" >/dev/null || fail "degraded mount refused"
	fi
	H "findmnt -n $MP >/dev/null" && pass "pool mounted after reboot" || fail "pool not mounted after reboot ($(health))"
	data_ok "degraded, after reboot"

	step "3. a new disk replaces the missing one"
	read -r NEW _ <<<"$(plug vde 4G)"
	MISSING=$(pool "next((m['path'] for m in d[0]['members'] if m['state'] not in ('online','spare')), '')")
	[ "$TYPE" = mdraid ] && MISSING="" # mdadm has already forgotten a pulled disk
	H "haznedar pool-disks data '{\"action\":\"replace\",\"member\":\"$MISSING\",\"disks\":[\"$NEW\"]}'" >/dev/null || fail "replace missing ($MISSING)"
	settle
	[ "$(health)" = online ] && pass "pool online again" || fail "pool not online: $(health)"
	[ "$(alert_open)" = False ] && pass "alert closed" || fail "alert still open"
	data_ok "rebuilt"

	step "4. both disks replaced by larger ones, one after the other"
	# The second replace starts as soon as the first copy is done, before the monitor has let
	# the first old disk go: both replacements must be followed to their end.
	S1=$(size)
	NEWS=" " # kernel names and serials of the larger disks
	for target in vdf vdg; do
		# A member is new when its path names one of the new disks, by kernel name (/dev/vdf)
		# or by serial (ZFS lists /dev/disk/by-id/virtio-<serial>-part1).
		OLD=$(pool "[m['path'] for m in d[0]['members'] if m['state']=='online' and m.get('class','data') in ('','data') and not any(x and (m['path'].split('/')[-1]==x or 'virtio-'+x+'-' in m['path'] or m['path'].endswith('virtio-'+x)) for x in '$NEWS'.split())][0]")
		read -r NEW SER <<<"$(plug "$target" 6G)"
		NEWS="$NEWS$NEW $SER "
		H "haznedar pool-disks data '{\"action\":\"replace\",\"member\":\"$OLD\",\"disks\":[\"$NEW\"]}'" >/dev/null || fail "replace $OLD"
		pass "replacing $OLD with $NEW"
		wait_copy
	done
	settle
	H 'haznedar alerts >/dev/null' # a second pass grows the pool once the old disks are gone
	N=$(pool "len([m for m in d[0]['members'] if m.get('class','data') in ('','data')])")
	[ "$N" = 2 ] && pass "old disks left ($N members)" || fail "$N members: old disks still there"
	H 'haznedar pool-grow data' >/dev/null 2>&1 || true
	S2=$(size)
	[ "$S2" -gt $((S1 * 13 / 10)) ] && pass "pool grew ($S1 → $S2 bytes)" || fail "pool did not grow ($S1 → $S2)"
	data_ok "on the larger disks"

	step "5. one more disk"
	read -r NEW _ <<<"$(plug vdh 6G)"
	case $TYPE in
	mdraid) C="{\"action\":\"add\",\"disks\":[\"$NEW\"]}" ;;
	zfs) C="{\"action\":\"attach\",\"member\":\"mirror-0\",\"disks\":[\"$NEW\"]}" ;;
	btrfs) C="{\"action\":\"add\",\"disks\":[\"$NEW\"],\"convert\":\"raid1c3\"}" ;;
	esac
	H "haznedar pool-disks data '$C'" >/dev/null || fail "add third disk"
	settle
	N=$(pool "len([m for m in d[0]['members'] if m.get('class','data') in ('','data')])")
	[ "$N" = 3 ] && pass "three disks" || fail "$N disks"
	if [ "$TYPE" = btrfs ]; then
		H 'btrfs filesystem df /srv/haznedar/data' | grep -q '^Data, RAID1C3' && pass "data is raid1c3" || fail "not converted"
	fi
	data_ok "three copies"

	step "6. reboot"
	reboot_vm
	[ "$(health)" = online ] && pass "online after reboot" || fail "not online after reboot: $(health)"
	data_ok "after reboot"
fi

step "uninstall"
H 'haznedar uninstall --yes' >/dev/null || fail uninstall
H 'sh /root/snapshot.sh /root/disks-after.txt; diff /root/disks-before.txt /root/disks-after.txt' && pass "system identical to before" || fail "system differs"
H "rm -f /root/hz /root/install.sh /root/blob.sum /root/blob.want"

step "take the new disks out and restart the VM with its own"
$L tidy "$VM"
pass "all done: $TYPE on $VM"
