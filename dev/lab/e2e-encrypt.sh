#!/usr/bin/env bash
# Encrypted pools end to end on one lab VM: a pool that unlocks at boot (LUKS2 for mdadm and
# Btrfs, native encryption for ZFS), files written, a reboot that must unlock and mount it by
# itself, quotas on ext4/XFS (the mount carries both), the pool destroyed, an uninstall that
# leaves the system as it was.
#
#   dev/lab/e2e-encrypt.sh <vm> <zfs|btrfs|mdraid> [ext4|xfs]
set -euo pipefail
cd "$(dirname "$0")/../.."
VM=$1 TYPE=$2 FS=${3:-}
L=dev/lab/lab.sh
pass() { printf '\033[1;32mPASS\033[0m %s\n' "$*"; }
fail() { printf '\033[1;31mFAIL\033[0m %s\n' "$*"; exit 1; }
step() { printf '\033[1;36m==>\033[0m %s\n' "$*"; }
H() { $L ssh "$VM" "$@"; }
js() { python3 -c "import json,sys; d=json.load(sys.stdin); print($1)"; }
health() { H 'haznedar pools' | js "d[0]['health']"; }

H 'command -v haznedar' >/dev/null 2>&1 && fail "Haznedar is installed on $VM: uninstall it first"
step "snapshot and install"
$L put "$VM" dev/lab/snapshot.sh /root/snapshot.sh
H 'sh /root/snapshot.sh /root/before.txt'
BIN=dist/haznedar-linux-amd64; H 'test -f /etc/alpine-release' && BIN=dist/haznedar-linux-amd64-musl
$L put "$VM" "$BIN" /tmp/hz
$L put "$VM" scripts/install.sh /tmp/install.sh
H 'sh /tmp/install.sh --binary /tmp/hz >/dev/null; rc=$?; rm -f /tmp/hz /tmp/install.sh; exit $rc' || fail install

step "encrypted pool ($TYPE $FS), unlocked at boot"
case $TYPE in zfs) LAYOUT=mirror ;; *) LAYOUT=raid1 ;; esac
H "haznedar pool-create '{\"name\":\"data\",\"type\":\"$TYPE\",\"layout\":\"$LAYOUT\",\"fs\":\"$FS\",\"disks\":[\"vdb\",\"vdc\"],\"eraseConfirm\":[\"vdb\",\"vdc\"],\"encrypt\":true,\"passphrase\":\"Lab-Encrypt-Passphrase-1\",\"autoUnlock\":true}'" >/dev/null || fail "pool create"
for _ in $(seq 1 60); do [ "$(health)" = rebuilding ] || break; sleep 5; done
[ "$(health)" = online ] && pass "pool online" || fail "pool: $(health)"
if [ "$TYPE" = zfs ]; then
	H 'zfs get -H -o value encryption data' | grep -q aes-256-gcm && pass "ZFS native encryption" || fail "not encrypted"
else
	[ "$(H 'lsblk -nro TYPE' | grep -c '^crypt$')" -ge 1 ] && pass "LUKS layers open" || fail "no LUKS"
	H 'cryptsetup isLuks /dev/vdb || cryptsetup isLuks /dev/md/data' && pass "LUKS2 on the disks" || fail "no LUKS header"
fi

step "share and files"
H 'echo User-Lab-Passw0rd | haznedar user-create alice' >/dev/null || fail "user"
H "haznedar share-save '{\"name\":\"docs\",\"pool\":\"data\",\"users\":{\"alice\":\"rw\"},\"smb\":{\"enabled\":true}}'" >/dev/null || fail "share"
DOCS=$(H 'haznedar shares' | js "d[0]['path']")
H "dd if=/dev/urandom of=$DOCS/blob bs=1M count=4 2>/dev/null && sha256sum $DOCS/blob > /root/blob.sum"
if [ "$FS" = ext4 ] || [ "$FS" = xfs ]; then
	H 'haznedar quotas-on data' >/dev/null || fail "quotas on"
	H "haznedar quota-set '{\"target\":\"pool:data\",\"kind\":\"user\",\"name\":\"alice\",\"limit\":104857600}'" >/dev/null || fail "quota"
	pass "quotas on the encrypted $FS pool"
fi

step "reboot: the pool must unlock and mount by itself"
H 'systemctl reboot 2>/dev/null || reboot' || true
sleep 20
for _ in $(seq 1 60); do H true 2>/dev/null && break; sleep 3; done
for _ in $(seq 1 20); do [ "$(health)" = online ] && break; sleep 3; done
[ "$(health)" = online ] && pass "pool online after reboot" || fail "pool after reboot: $(health)"
H 'sha256sum -c /root/blob.sum' >/dev/null && pass "files intact" || fail "checksum"
if [ "$FS" = ext4 ] || [ "$FS" = xfs ]; then
	H 'haznedar quotas' | js "[q for t in d if t['id']=='pool:data' for q in t['quotas'] if q['name']=='alice'][0]" | grep -q 104857600 && pass "quota kept after reboot" || fail "quota after reboot: $(H 'haznedar quotas')"
fi

step "destroy and uninstall"
H 'rm -f /root/blob.sum; haznedar share-delete docs --delete-data' >/dev/null || fail "share delete"
H 'haznedar user-delete alice' >/dev/null || fail "user delete"
H 'haznedar pool-remove data --destroy' >/dev/null || fail "pool destroy"
H 'lsblk -nro TYPE' | grep -q '^crypt$' && fail "LUKS layers still open" || pass "LUKS layers closed"
H 'test -e /etc/haznedar/keys/data.key' && fail "key file left behind" || pass "key file removed with the pool"
H 'haznedar uninstall --yes' >/dev/null || fail "uninstall"
H 'sh /root/snapshot.sh /root/after.txt'
diff <(H cat /root/before.txt) <(H cat /root/after.txt) && pass "system identical to before install" || fail "system differs (diff above)"
