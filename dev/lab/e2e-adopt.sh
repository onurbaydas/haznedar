#!/usr/bin/env bash
# shellcheck disable=SC2015,SC2016,SC2086 # pass/fail never fail themselves; the quoted text runs on the VM
# Adopting storage made outside Haznedar, and ext4 user quotas, end to end on one lab VM
# (Ubuntu: ZFS is in its kernel). Before Haznedar is installed, the "admin" makes:
#   - a ZFS pool "tank" on vdb, mounted at /tank,
#   - an mdadm RAID 1 on vdc and vdd with ext4, not mounted,
#   - a Btrfs file system on a disk put in (vde), mounted at /mnt/b through /etc/fstab,
# each with 100 MB of random data. Haznedar then adopts all three, turns user quotas on for the
# ext4 array and limits a user to 50 MB, the VM reboots, and the uninstall must give everything
# back as it was: the pools there, the data intact, the system identical to before the install
# (packages the admin installed on the way left out).
#
# The VM's extra disks (vdb, vdc, vdd) must be empty or hold only an earlier run of this test.
set -euo pipefail
cd "$(dirname "$0")/../.."
VM=${1:-ubu24}
L=dev/lab/lab.sh
pass() { printf '\033[1;32mPASS\033[0m %s\n' "$*"; }
fail() { printf '\033[1;31mFAIL\033[0m %s\n' "$*"; H 'haznedar pools; cat /proc/mdstat; zpool status; btrfs filesystem show' 2>/dev/null || true; exit 1; }
step() { printf '\033[1;36m==>\033[0m %s\n' "$*"; }
H() { $L ssh "$VM" "$@"; }
js() { python3 -c "import json,sys; d=json.load(sys.stdin); print($1)"; }
reboot_vm() {
	H 'systemctl reboot' >/dev/null 2>&1 || true
	sleep 15
	for _ in $(seq 1 100); do H true 2>/dev/null && break; sleep 3; done
	H 'for i in $(seq 1 60); do curl -sk -o /dev/null https://127.0.0.1:8421/healthz && break; sleep 1; done; true'
}
data_ok() { # the three checksums; the array is mounted for the check when it is not
	H 'set -e; m=$(findmnt -no TARGET /dev/md/old 2>/dev/null | head -n1); t=; if [ -z "$m" ]; then t=$(mktemp -d); mount -o ro /dev/md/old "$t"; m=$t; fi
	   (cd /tank && sha256sum --quiet -c /root/tank.sum) && (cd "$m" && sha256sum --quiet -c /root/old.sum) && (cd /mnt/b && sha256sum --quiet -c /root/b.sum); r=$?
	   if [ -n "$t" ]; then umount "$t"; rmdir "$t"; fi; exit $r' && pass "data intact ($*)" || fail "data changed ($*)"
}

step "clean up an earlier run"
H 'haznedar uninstall --yes; userdel quser; umount /mnt/b; sed -i "\|/mnt/b|d" /etc/fstab; rmdir /mnt/b; zpool destroy -f tank; rmdir /tank
   for i in 1 2 3; do for m in /sys/block/md*/md/array_state; do test -f $m && echo clear > $m; done; for d in /dev/vd[b-z]; do test -b $d && wipefs -aq $d; done; sleep 1; done
   sed -i "/^ARRAY/d" /etc/mdadm/mdadm.conf 2>/dev/null; true' >/dev/null 2>&1 || true
H 'test ! -e /var/lib/haznedar' || fail "Haznedar from an earlier run is still installed"
$L tidy "$VM" >/dev/null

step "the admin's storage, made without Haznedar"
SER=$($L plug "$VM" vde 4G | tail -n1)
for _ in $(seq 1 20); do H "test -e /dev/disk/by-id/virtio-$SER" && break; sleep 1; done
BDEV=/dev/disk/by-id/virtio-$SER
H "set -e
   DEBIAN_FRONTEND=noninteractive apt-get install -y -qq zfsutils-linux mdadm btrfs-progs >/dev/null
   zpool create -f -m /tank tank /dev/vdb
   mdadm --create /dev/md/old --run --level=1 --raid-devices=2 --metadata=1.2 --name=old /dev/vdc /dev/vdd >/dev/null 2>&1
   mdadm --detail --scan | grep -F /dev/md/old >> /etc/mdadm/mdadm.conf
   update-initramfs -u >/dev/null 2>&1 || true
   mkfs.ext4 -q -L old /dev/md/old
   mkfs.btrfs -q -f -L bfs $BDEV
   mkdir -p /mnt/b && echo \"UUID=\$(blkid -s UUID -o value $BDEV) /mnt/b btrfs defaults 0 0\" >> /etc/fstab && systemctl daemon-reload && mount /mnt/b
   t=\$(mktemp -d); mount /dev/md/old \$t
   for d in /tank \$t /mnt/b; do dd if=/dev/urandom of=\$d/blob bs=1M count=100 status=none; done
   (cd /tank && sha256sum blob > /root/tank.sum); (cd \$t && sha256sum blob > /root/old.sum); (cd /mnt/b && sha256sum blob > /root/b.sum)
   umount \$t; rmdir \$t; sync"
data_ok "made"
$L put "$VM" dev/lab/snapshot.sh /root/snapshot.sh
H 'sh /root/snapshot.sh /root/adopt-before.txt'

step "install and adopt"
$L put "$VM" dist/haznedar-linux-amd64 /root/hz
$L put "$VM" scripts/install.sh /root/install.sh
H 'sh /root/install.sh --binary /root/hz >/dev/null' || fail install
FOUND=$(H 'haznedar adoptable')
for k in "zfs tank" "mdraid old" "btrfs bfs"; do
	set -- $k # two words on purpose
	echo "$FOUND" | js "any(f['kind']=='$1' and f.get('label','')=='$2' and f['usable'] for f in d)" | grep -q True && pass "found $1 $2" || fail "not offered: $1 $2"
done
id_of() { echo "$FOUND" | js "[f['id'] for f in d if f['kind']=='$1'][0]"; }
H "haznedar pool-adopt '{\"kind\":\"zfs\",\"id\":\"tank\",\"name\":\"tank\"}'" >/dev/null || fail "adopt tank"
H "haznedar pool-adopt '{\"kind\":\"mdraid\",\"id\":\"$(id_of mdraid)\",\"name\":\"old\"}'" >/dev/null || fail "adopt old"
H "haznedar pool-adopt '{\"kind\":\"btrfs\",\"id\":\"$(id_of btrfs)\",\"name\":\"bfs\"}'" >/dev/null || fail "adopt bfs"
P=$(H 'haznedar pools')
for n in tank old bfs; do
	echo "$P" | js "[p for p in d if p['name']=='$n'][0]['health']" | grep -qx online && pass "$n online" || fail "$n not online"
done
[ "$(echo "$P" | js "[p for p in d if p['name']=='old'][0]['mountpoint']")" = /srv/haznedar/old ] && pass "array mounted by Haznedar" || fail "array mount point"
[ "$(echo "$P" | js "[p for p in d if p['name']=='bfs'][0]['mountpoint']")" = /mnt/b ] && pass "Btrfs left where it is" || fail "Btrfs mount point"
data_ok "adopted"

step "ext4 user quotas"
# Ubuntu's virtual kernel has no quota_v2 module (it is in linux-modules-extra): an ext4 with
# the quota feature would not mount at all, so Haznedar must refuse and change nothing.
if ! H 'modprobe -n -q quota_v2'; then
	OUT=$(H 'haznedar quotas-on old' 2>&1) && fail "quotas turned on without kernel support"
	echo "$OUT" | grep -q "quota_v2 module is missing" && pass "refused without kernel quota support" || fail "quotas: $OUT"
	H 'findmnt -n /srv/haznedar/old >/dev/null && ! tune2fs -l /dev/md/old | grep -q "^Filesystem features:.*quota"' && pass "pool still mounted, file system unchanged" || fail "the refusal changed the pool"
	# The admin adds the module; it is left out of the comparison at the end.
	H "dpkg-query -W -f='\${Package}\n' | sort > /root/pk1; DEBIAN_FRONTEND=noninteractive apt-get install -y -qq linux-modules-extra-\$(uname -r) >/dev/null; dpkg-query -W -f='\${Package}\n' | sort | comm -13 /root/pk1 - > /root/pk-admin; rm /root/pk1" || fail "modules-extra"
	EXTRA=1
fi
H 'haznedar quotas-on old' >/dev/null || fail "quotas on"
H 'printf "Quota-pass1\n" | haznedar user-create quser' >/dev/null || fail "user"
H "haznedar quota-set '{\"target\":\"pool:old\",\"kind\":\"user\",\"name\":\"quser\",\"limit\":52428800}'" >/dev/null || fail "quota-set"
H 'mkdir -p /srv/haznedar/old/q && chown quser /srv/haznedar/old/q'
H 'setpriv --reuid=quser --regid=quser --clear-groups dd if=/dev/zero of=/srv/haznedar/old/q/big bs=1M count=100 status=none' 2>/dev/null && fail "wrote past the quota" || pass "the quota stops writes at 50 MB"
U=$(H 'haznedar quotas' | js "[q for t in d if t['id']=='pool:old' for q in t['quotas'] if q['name']=='quser'][0]['used']")
[ "$U" -gt 40000000 ] && [ "$U" -le 52428800 ] && pass "use shown ($U bytes)" || fail "use $U"
H 'rm -rf /srv/haznedar/old/q'

step "reboot"
reboot_vm
P=$(H 'haznedar pools')
for n in tank old bfs; do
	echo "$P" | js "[p for p in d if p['name']=='$n'][0]['health']" | grep -qx online && pass "$n online after reboot" || fail "$n after reboot"
done
H 'quotaon -p /srv/haznedar/old | grep -q "user quota on /srv/haznedar/old .* is on"' && pass "quotas still on" || fail "quotas off after reboot"
data_ok "after reboot"

step "uninstall gives everything back"
H 'haznedar user-delete quser' >/dev/null || fail "user-delete"
H 'haznedar uninstall --yes' >/dev/null || fail uninstall
H "sh /root/snapshot.sh /root/adopt-after.txt; [ -z '${EXTRA:-}' ] || while read -r p; do sed -i \"/^\$p /d\" /root/adopt-after.txt; done < /root/pk-admin; diff /root/adopt-before.txt /root/adopt-after.txt" && pass "system identical to before" || fail "system differs"
H 'zpool list -H -o health tank' | grep -qx ONLINE && pass "tank still imported" || fail "tank gone"
H 'findmnt -n /mnt/b >/dev/null' && pass "Btrfs still mounted" || fail "Btrfs unmounted"
H 'tune2fs -l /dev/md/old | grep -q "^Filesystem features:.*quota"' && pass "note: the quota feature stays in the ext4 file system" || true
data_ok "after uninstall"

step "take the admin's storage away again"
[ -z "${EXTRA:-}" ] || H 'DEBIAN_FRONTEND=noninteractive apt-get purge -y -qq linux-modules-extra-$(uname -r) >/dev/null 2>&1; true'
H 'umount /mnt/b; sed -i "\|/mnt/b|d" /etc/fstab; rmdir /mnt/b; zpool destroy -f tank; rmdir /tank; mdadm --stop /dev/md/old; wipefs -aq /dev/vdc /dev/vdd /dev/vdb; sed -i "/^ARRAY/d" /etc/mdadm/mdadm.conf; rm -f /root/*.sum /root/hz /root/install.sh /root/pk-admin' >/dev/null 2>&1 || true
$L tidy "$VM"
pass "all done: adopt on $VM"
