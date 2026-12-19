#!/usr/bin/env bash
# End-to-end test on a lab VM: pool, user, share (SMB + NFS), access from real clients, a
# failing change that must roll back, a reboot, and an uninstall that must leave the system as
# it was (except the pool's data, which must survive).
#
#   dev/lab/e2e-basic.sh <vm> <pool-type> <layout> [fs]      e.g. deb13 mdraid raid1 ext4
# Needs a running client VM named "cli" (dev/lab/lab.sh up ubuntu-24.04 cli) with nfs-common.
set -euo pipefail
cd "$(dirname "$0")/../.."
VM=$1 TYPE=$2 LAYOUT=$3 FS=${4:-}
L=dev/lab/lab.sh
IP=$($L ip "$VM")
pass() { printf '\033[1;32mPASS\033[0m %s\n' "$*"; }
fail() { printf '\033[1;31mFAIL\033[0m %s\n' "$*"; exit 1; }
step() { printf '\033[1;36m==>\033[0m %s\n' "$*"; }

step "deploy to $VM ($IP)"
BIN=bin/haznedar; $L ssh "$VM" 'test -f /etc/alpine-release' && BIN=dist/haznedar-linux-amd64-musl
$L put "$VM" "$BIN" /usr/local/bin/haznedar
$L put "$VM" dev/lab/snapshot.sh /root/snapshot.sh
$L ssh "$VM" 'sh /root/snapshot.sh /root/before.txt'
# Alpine's busybox lsblk lacks what Haznedar reads: the install puts util-linux's in place.
[ "$BIN" = bin/haznedar ] || $L ssh "$VM" 'haznedar install >/dev/null' || fail "install"

step "create pool ($TYPE $LAYOUT $FS)"
$L ssh "$VM" "haznedar pool-create '{\"name\":\"data\",\"type\":\"$TYPE\",\"layout\":\"$LAYOUT\",\"fs\":\"$FS\",\"disks\":[\"vdb\",\"vdc\",\"vdd\"]}'" || fail "pool create"
for _ in $(seq 1 60); do
	H=$($L ssh "$VM" 'haznedar pools' | grep -o '"health": "[a-z]*"' | head -n1)
	[ "$H" = '"health": "rebuilding"' ] || break
	sleep 5
done
[ "$H" = '"health": "online"' ] && pass "pool online" || fail "pool not online: $H"

step "user and share"
$L ssh "$VM" 'echo S3cretPassw0rd | haznedar user-create alice' >/dev/null || fail "user create"
SHARE='{"name":"media","pool":"data","users":{"alice":"rw"},"smb":{"enabled":true,"recycleBin":true,"previousVersions":true},"nfs":{"enabled":true,"clients":[{"host":"192.168.122.0/24","access":"rw","squash":"all","mapTo":"alice"}]}}'
$L ssh "$VM" "haznedar share-save '$SHARE'" >/dev/null || fail "share create"
pass "share created"

step "a change that fails must leave nothing behind"
$L ssh "$VM" 'sh /root/snapshot.sh /root/mid.txt'
BAD='{"name":"broken","pool":"data","users":{"alice":"rw"},"smb":{"enabled":true,"extra":{"vfs objects":"no_such_module"}},"nfs":{"enabled":true,"clients":[{"host":"bad..host..","access":"rw"}]}}'
if $L ssh "$VM" "haznedar share-save '$BAD'"; then fail "a broken share was accepted"; fi
$L ssh "$VM" 'sh /root/snapshot.sh /root/mid2.txt'
snapdiff() { diff <($L ssh "$VM" cat "/root/$1") <($L ssh "$VM" cat "/root/$2"); }
snapdiff mid.txt mid2.txt && pass "failed change rolled back completely" || fail "failed change left traces"

step "SMB from the lab host"
echo "smb test $(date)" >/tmp/hz-e2e.txt
smbclient "//$IP/media" -U 'alice%S3cretPassw0rd' -c 'put /tmp/hz-e2e.txt e2e.txt; ls e2e.txt' >/dev/null && pass "SMB write" || fail "SMB write"
smbclient "//$IP/media" -U 'alice%nope' -c ls >/dev/null 2>&1 && fail "SMB accepted a wrong password" || pass "SMB refuses wrong password"

step "NFS from the client VM"
$L ssh cli "mkdir -p /mnt/hz && mount -t nfs4 $IP:/srv/haznedar/data/media /mnt/hz && echo nfs >/mnt/hz/nfs.txt && grep -q 'smb test' /mnt/hz/e2e.txt && umount /mnt/hz" && pass "NFS read/write" || fail "NFS"

step "reboot"
$L ssh "$VM" 'systemctl reboot 2>/dev/null || reboot' || true
sleep 20
for _ in $(seq 1 40); do $L ssh "$VM" true 2>/dev/null && break; sleep 3; done
$L ssh "$VM" 'haznedar pools' | grep -q '"health": "online"' && pass "pool online after reboot" || fail "pool after reboot"
smbclient "//$IP/media" -U 'alice%S3cretPassw0rd' -c 'ls nfs.txt' >/dev/null && pass "SMB after reboot" || fail "SMB after reboot"

step "uninstall"
$L ssh "$VM" 'haznedar uninstall --yes' || fail "uninstall reported errors"
$L ssh "$VM" 'sh /root/snapshot.sh /root/after.txt'
snapdiff before.txt after.txt && pass "system identical to before install" || fail "system differs after uninstall (diff above)"
step "data survives"
case $TYPE in
mdraid) $L ssh "$VM" 'mkdir -p /mnt/check && mount /dev/md/data /mnt/check && cat /mnt/check/media/nfs.txt && umount /mnt/check && rmdir /mnt/check' ;;
zfs) # Uninstall removed the ZFS tools it had installed; the pool itself must be intact.
	$L ssh "$VM" 'apt-get -qq install -y zfsutils-linux >/dev/null 2>&1; zpool import data && cat /srv/haznedar/data/media/nfs.txt; zpool export data' ;;
btrfs) $L ssh "$VM" 'mkdir -p /mnt/check && mount /dev/vdb /mnt/check && cat /mnt/check/media/nfs.txt && umount /mnt/check && rmdir /mnt/check' ;;
esac | grep -q nfs && pass "share files intact on the pool" || fail "data lost"
