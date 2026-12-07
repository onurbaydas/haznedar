#!/usr/bin/env bash
# Snapshots end to end on a lab VM with the release binary: manual snapshot, Previous Versions
# over SMB, restore (with the safety snapshot), a scheduled snapshot, deleting a share that has
# snapshots, and a clean uninstall.
#
#   dev/lab/e2e-snapshots.sh <vm> [pool-type]      (pool-type: zfs or btrfs; default: recommended)
set -euo pipefail
cd "$(dirname "$0")/../.."
VM=$1 TYPE=${2:-}
L=dev/lab/lab.sh
IP=$($L ip "$VM")
pass() { printf '\033[1;32mPASS\033[0m %s\n' "$*"; }
fail() { printf '\033[1;31mFAIL\033[0m %s\n' "$*"; exit 1; }
step() { printf '\033[1;36m==>\033[0m %s\n' "$*"; }
H() { $L ssh "$VM" "$@"; }
T=$(mktemp -d); trap 'rm -rf "$T"' EXIT

$L put "$VM" dev/lab/snapshot.sh /root/snapshot.sh
H 'sh /root/snapshot.sh /root/before.txt'
step "install, pool, user, share with Previous Versions"
$L put "$VM" dist/haznedar-linux-amd64 /tmp/hz
$L put "$VM" scripts/install.sh /tmp/install.sh
H 'sh /tmp/install.sh --binary /tmp/hz >/dev/null; rc=$?; rm -f /tmp/hz /tmp/install.sh; exit $rc' || fail install
POOL="{\"name\":\"data\",\"disks\":[\"vdb\",\"vdc\"]${TYPE:+,\"type\":\"$TYPE\"}}"
H "haznedar pool-create '$POOL'" >/dev/null || fail "pool"
H 'echo Sn4p-Passw0rd | haznedar user-create carol' >/dev/null || fail "user"
H "haznedar share-save '{\"name\":\"docs\",\"pool\":\"data\",\"users\":{\"carol\":\"rw\"},\"smb\":{\"enabled\":true,\"previousVersions\":true}}'" >/dev/null || fail "share"
H 'haznedar snapshots docs' | grep -q '"supported": true' && pass "share supports snapshots ($(H 'haznedar pools' | grep -o '"type": "[a-z]*"' | head -1))" || fail "no snapshot support"

step "manual snapshot and Previous Versions"
S="//$IP/docs"; U='carol%Sn4p-Passw0rd'
echo "version one" >"$T/a.txt"
smbclient "$S" -U "$U" -c "put $T/a.txt a.txt" >/dev/null || fail "SMB put"
SNAP=$(H 'haznedar snapshot-take docs first version')
[[ $SNAP == hz-* ]] && pass "snapshot $SNAP taken" || fail "snapshot: $SNAP"
echo "version two" >"$T/a.txt"
smbclient "$S" -U "$U" -c "put $T/a.txt a.txt; put $T/a.txt new.txt" >/dev/null
smbclient "$S" -U "$U" -c "allinfo a.txt" | grep -q '@GMT-' && pass "Previous Versions offered over SMB" || fail "no previous versions over SMB"

step "restore"
H "haznedar snapshot-restore docs $SNAP" >/dev/null || fail "restore"
smbclient "$S" -U "$U" -c "get a.txt $T/back.txt" >/dev/null
grep -q "version one" "$T/back.txt" && pass "file content restored" || fail "content not restored"
smbclient "$S" -U "$U" -c "ls new.txt" >/dev/null 2>&1 && fail "file made after the snapshot still there" || pass "file made after the snapshot removed"
[ "$(H 'haznedar snapshots docs' | grep -c '"name": "hz-')" -ge 2 ] && pass "safety snapshot taken before the restore" || fail "no safety snapshot"

step "scheduled snapshots"
H "haznedar snapshot-schedule docs '{\"keep\":{\"hourly\":2,\"daily\":1}}'" || fail "schedule"
for _ in $(seq 1 30); do H 'haznedar snapshots docs' | grep -q '"hourly"' && break; sleep 5; done
H 'haznedar snapshots docs' | grep -q '"hourly"' && pass "scheduled snapshot taken by the daemon" || fail "no scheduled snapshot"

step "delete the share with its files and snapshots, then uninstall"
H 'haznedar share-delete docs --delete-data' >/dev/null || fail "share delete with snapshots"
pass "share with snapshots deleted"
H 'haznedar pool-remove data --destroy' >/dev/null || fail "pool destroy"
H 'haznedar user-delete carol' >/dev/null || fail "user delete"
H 'haznedar uninstall --yes' >/dev/null || fail "uninstall"
H 'sh /root/snapshot.sh /root/after.txt'
diff <(H cat /root/before.txt) <(H cat /root/after.txt) && pass "system identical to before install" || fail "system differs (diff above)"
