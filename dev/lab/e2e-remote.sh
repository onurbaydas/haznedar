#!/usr/bin/env bash
# shellcheck disable=SC2015,SC2016 # pass/fail never fail themselves; the quoted text runs on the VM
# Copies to another server, end to end with two lab VMs: SRC runs Haznedar with a ZFS pool,
# DST is a plain server (no Haznedar) with a ZFS pool "backup" and SSH. From SRC:
#   1. replication of a share to DST over SSH with zfs send, full then incremental, after
#      DST's host key was scanned and trusted and Haznedar's key was put in DST's
#      authorized_keys (what an admin does by hand);
#   2. a restic backup to an SFTP repository on DST (Haznedar's own key) and a restore;
#   3. an rclone sync to DST as an SFTP account with a password;
#   4. the tasks and the account removed and an uninstall that leaves SRC as it was.
# DST is given back as it was at the end.
#
#   dev/lab/e2e-remote.sh [src-vm] [dst-vm]      (both with ZFS: Ubuntu)
set -euo pipefail
cd "$(dirname "$0")/../.."
SRC=${1:-ubu24} DST=${2:-ubu26}
L=dev/lab/lab.sh
DIP=$($L ip "$DST")
pass() { printf '\033[1;32mPASS\033[0m %s\n' "$*"; }
fail() { printf '\033[1;31mFAIL\033[0m %s\n' "$*"; exit 1; }
step() { printf '\033[1;36m==>\033[0m %s\n' "$*"; }
H() { $L ssh "$SRC" "$@"; }
D() { $L ssh "$DST" "$@"; }
js() { python3 -c "import json,sys; d=json.load(sys.stdin); print($1)"; }
wait_task() { # wait_task ID: until the task's last run ended; succeed if it worked
	for _ in $(seq 1 180); do
		R=$(H 'haznedar tasks' | js "[t for t in d if t['id']=='$1'][0].get('running')")
		[ "$R" = True ] || break
		sleep 2
	done
	H 'haznedar tasks' | js "[t for t in d if t['id']=='$1'][0]['runs'][0]" | tee /dev/stderr | grep -q "'ok': True"
}
dst_back() {
	D 'zpool destroy -f backup; userdel -r bkp; rm -f /etc/ssh/sshd_config.d/00-hz-lab.conf; systemctl reload ssh; rm -rf /root/restic-remote; test -f /root/authorized_keys.bak && mv /root/authorized_keys.bak /root/.ssh/authorized_keys; true' >/dev/null 2>&1 || true
}

step "clean up an earlier run"
H 'haznedar uninstall --yes; zpool destroy -f data; wipefs -aq /dev/vdb /dev/vdc /dev/vdd; true' >/dev/null 2>&1 || true
H 'test ! -e /var/lib/haznedar' || fail "Haznedar from an earlier run is still installed on $SRC"
dst_back

step "DST: a ZFS pool, an SFTP account (made by its admin, without Haznedar)"
D 'set -e; DEBIAN_FRONTEND=noninteractive apt-get install -y -qq zfsutils-linux >/dev/null; wipefs -aq /dev/vdb; zpool create -f -m none backup /dev/vdb
   useradd -m -s /bin/bash bkp; echo "bkp:Bkp-Lab-Passw0rd" | chpasswd
   # Cloud images take passwords from no one over SSH: the admin lets this account use one.
   printf "Match User bkp\n  PasswordAuthentication yes\n  KbdInteractiveAuthentication yes\n" > /etc/ssh/sshd_config.d/00-hz-lab.conf; systemctl reload ssh
   cp -a /root/.ssh/authorized_keys /root/authorized_keys.bak' || fail "DST setup"

step "SRC: install, a ZFS pool and a share"
$L put "$SRC" dev/lab/snapshot.sh /root/snapshot.sh
H 'sh /root/snapshot.sh /root/remote-before.txt'
$L put "$SRC" dist/haznedar-linux-amd64 /root/hz
$L put "$SRC" scripts/install.sh /root/install.sh
H 'sh /root/install.sh --binary /root/hz >/dev/null' || fail install
H "haznedar pool-create '{\"name\":\"data\",\"type\":\"zfs\",\"layout\":\"mirror\",\"disks\":[\"vdb\",\"vdc\"]}'" >/dev/null || fail pool
H "haznedar share-save '{\"name\":\"docs\",\"pool\":\"data\"}'" >/dev/null || fail share
DOCS=$(H 'haznedar shares' | js "[s for s in d if s['name']=='docs'][0]['path']")
H "head -c 3000000 /dev/urandom > $DOCS/one.bin; (cd $DOCS && sha256sum one.bin) > /root/one.sum"

step "1. replication over SSH"
KEY=$(H 'haznedar ssh-key' | js "d['publicKey']")
D "echo '$KEY' >> /root/.ssh/authorized_keys"
H "haznedar ssh-scan '{\"host\":\"$DIP\"}' | python3 -c 'import json,sys; d=json.load(sys.stdin); print(json.dumps({\"host\":\"$DIP\",\"keys\":d[\"keys\"]}))' | haznedar ssh-trust -" >/dev/null || fail "trust"
H "haznedar task-save '{\"id\":\"rep2\",\"name\":\"docs to dst\",\"kind\":\"replicate\",\"share\":\"docs\",\"enabled\":true,\"schedule\":{\"every\":\"manual\"},\"replicate\":{\"remote\":{\"host\":\"$DIP\"},\"target\":\"backup/docs\",\"keepRemote\":3}}'" >/dev/null || fail "replication task"
H 'haznedar task-run rep2' >/dev/null && wait_task rep2 2>/dev/null && pass "first replication" || fail "first replication"
H "echo more > $DOCS/more.txt"
H 'haznedar task-run rep2' >/dev/null && wait_task rep2 2>/dev/null && pass "incremental replication" || fail "second replication"
[ "$(D 'zfs list -H -t snapshot -o name -r backup/docs | wc -l')" = 2 ] && pass "two snapshots on DST" || fail "snapshots on DST: $(D 'zfs list -t snapshot -r backup/docs')"
D 'zfs set mountpoint=/mnt/docs-copy backup/docs && zfs mount backup/docs 2>/dev/null; true'
D 'cd /mnt/docs-copy && test -f more.txt' && H 'cat /root/one.sum' | D 'cd /mnt/docs-copy && sha256sum --quiet -c -' && pass "the copy on DST has the files" || fail "copy content"
D 'zfs unmount backup/docs; zfs set mountpoint=none backup/docs; rmdir /mnt/docs-copy; true'

step "2. restic to an SFTP repository on DST"
H "haznedar task-save '{\"id\":\"bak2\",\"name\":\"docs to dst restic\",\"kind\":\"backup\",\"share\":\"docs\",\"enabled\":true,\"schedule\":{\"every\":\"manual\"},\"backup\":{\"repository\":\"sftp:root@$DIP:/root/restic-remote\",\"password\":\"Backup-Passw0rd\",\"keep\":{\"daily\":7}}}'" >/dev/null || fail "backup task"
H 'haznedar task-run bak2' >/dev/null && wait_task bak2 2>/dev/null && pass "backup to SFTP ran" || fail "backup to SFTP"
D 'test -f /root/restic-remote/config' && pass "repository on DST" || fail "no repository on DST"
SNAP=$(H 'haznedar backups bak2' | js "d[0]['id']")
H "haznedar backup-restore bak2 $SNAP" >/dev/null || fail "restore"
for _ in $(seq 1 30); do H "find $DOCS -path '*restored-*' -name one.bin | grep -q ." && break; sleep 2; done
R=$(H "find $DOCS -path '*restored-*' -name one.bin | head -n1")
[ -n "$R" ] && H "cd \$(dirname $R) && sha256sum --quiet -c /root/one.sum" && pass "restored from DST, same content" || fail "restore content"

step "3. rclone to DST as an SFTP account"
H "haznedar cloud-save '{\"name\":\"dst-sftp\",\"type\":\"sftp\",\"settings\":{\"host\":\"$DIP\",\"user\":\"bkp\",\"pass\":\"Bkp-Lab-Passw0rd\"}}'" >/dev/null || fail "cloud account"
H 'haznedar cloud' | grep -q "Bkp-Lab-Passw0rd" && fail "the password is shown" || pass "the password is not shown"
H 'haznedar cloud-test dst-sftp' >/dev/null && pass "account works" || fail "cloud-test"
H "haznedar task-save '{\"id\":\"sync2\",\"name\":\"docs to dst sftp\",\"kind\":\"sync\",\"share\":\"docs\",\"enabled\":true,\"schedule\":{\"every\":\"manual\"},\"sync\":{\"remote\":\"dst-sftp\",\"path\":\"sync-docs\",\"direction\":\"push\",\"mode\":\"copy\"}}'" >/dev/null || fail "sync task"
H 'haznedar task-run sync2' >/dev/null && wait_task sync2 2>/dev/null && pass "sync ran" || fail "sync"
H 'cat /root/one.sum' | D 'cd /home/bkp/sync-docs && sha256sum --quiet -c - && test -f more.txt' && pass "files arrived as bkp on DST" || fail "sync content"

step "4. clean up and uninstall"
for t in rep2 bak2 sync2; do H "haznedar task-delete $t" >/dev/null || fail "delete $t"; done
H 'haznedar cloud-delete dst-sftp' >/dev/null || fail "cloud-delete"
H "rm -rf $DOCS/restored-*"
H 'haznedar uninstall --yes' >/dev/null || fail uninstall
H 'sh /root/snapshot.sh /root/remote-after.txt; diff /root/remote-before.txt /root/remote-after.txt' && pass "SRC identical to before" || fail "SRC differs"
H 'zpool destroy -f data; wipefs -aq /dev/vdb /dev/vdc; rm -f /root/one.sum /root/hz /root/install.sh; true' >/dev/null 2>&1
dst_back
pass "all done: remote copies from $SRC to $DST"
