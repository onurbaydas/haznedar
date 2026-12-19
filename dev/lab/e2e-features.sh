#!/usr/bin/env bash
# The features beyond pools and shares, end to end on one lab VM with the release binary:
# changing a pool's disks, user quotas, replication (full and incremental), a restic backup
# and restore, network services used from real clients (WebDAV, FTPS, SFTP, S3 through rclone,
# discovery, DLNA), an iSCSI volume the VM connects to itself, settings export and the audit
# log, and an uninstall that leaves the system as it was.
#
#   dev/lab/e2e-features.sh <vm> [zfs|btrfs|mdraid] [xfs|ext4]
#
# ZFS (Ubuntu, Debian): a spare in and out, a 3-way mirror and back, quotas per share, zfs send.
# Btrfs: a device added and removed again, btrfs send. mdraid: a spare in and out, user quotas
# on XFS or ext4, no replication. iSCSI volumes are zvols on ZFS and files elsewhere.
# Set NO_RESTIC_RCLONE=1 where restic and rclone are not packaged (RHEL 8 family: not in EPEL 8):
# the backup must then be refused with the reason, and S3 is checked without a cloud sync.
# Set NO_WSD=1 where the distribution has no wsdd (Debian 13, RHEL family), NO_DLNA=1 where it
# has no minidlna and NO_ISCSI=1 where targetcli is not packaged (Arch): those must be refused
# with the reason. Where sshd's PAM checks /etc/shells (Arch), SFTP users get the SFTP-only shell.
set -euo pipefail
cd "$(dirname "$0")/../.."
VM=$1 TYPE=${2:-zfs} FS=${3:-xfs}
L=dev/lab/lab.sh
IP=$($L ip "$VM")
PW='Alice-Lab-Passw0rd'
pass() { printf '\033[1;32mPASS\033[0m %s\n' "$*"; }
fail() { printf '\033[1;31mFAIL\033[0m %s\n' "$*"; exit 1; }
step() { printf '\033[1;36m==>\033[0m %s\n' "$*"; }
H() { $L ssh "$VM" "$@"; }
# sv ACTION NAME…: systemctl, or OpenRC's rc-service (Alpine); sockets are systemd's only.
SVC='sv() { a=$1; shift; if command -v systemctl >/dev/null 2>&1; then systemctl "$a" "$@"; return; fi; r=1; for s; do case $s in *.socket) continue ;; esac; if [ "$a" = is-active ]; then rc-service "$s" status >/dev/null 2>&1 && { echo active; r=0; }; else rc-service "$s" "$a" >/dev/null 2>&1 && r=0; fi; done; return $r; };'
js() { python3 -c "import json,sys; d=json.load(sys.stdin); print($1)"; }
member() { H 'haznedar pools' | js "[m['path'] for m in d[0]['members'] if m['path'].endswith('$1')][0]"; }
wait_task() { # wait_task ID: until the task's last run ended; succeed if it worked
	for _ in $(seq 1 180); do
		R=$(H 'haznedar tasks' | js "[t for t in d if t['id']=='$1'][0].get('running')")
		[ "$R" = True ] || break
		sleep 2
	done
	H 'haznedar tasks' | js "[t for t in d if t['id']=='$1'][0]['runs'][0]" | tee /dev/stderr | grep -q "'ok': True"
}

# A run that stopped half-way is cleaned up first, so the test can simply be run again.
if H 'command -v haznedar' >/dev/null 2>&1; then
	step "clean up an earlier run"
	H 'for i in $(iscsiadm -m session 2>/dev/null | grep -o "iqn[^ ]*"); do iscsiadm -m node -T $i --logout; done; iscsiadm -m node -o delete; true' >/dev/null 2>&1
	H "$SVC" 'sv stop iscsid iscsid.socket; test -f /root/initiatorname.bak && mv /root/initiatorname.bak /etc/iscsi/initiatorname.iscsi; test -f /root/initiatorname.none && rm -f /etc/iscsi/initiatorname.iscsi /root/initiatorname.none; rm -f /etc/multipath/wwids; rmdir /etc/multipath; true' >/dev/null 2>&1 || true
	H 'haznedar uninstall --yes; zpool destroy -f data; umount /srv/haznedar/data; for m in /sys/block/md*/md/array_state; do echo clear > $m; done; for d in /dev/vd[bcd]?* /dev/vdb /dev/vdc /dev/vdd; do test -b $d || continue; wipefs -a $d || { n=$(($(blockdev --getsz $d) / 2048)); dd if=/dev/zero of=$d bs=1M count=8; dd if=/dev/zero of=$d bs=1M seek=$((n - 8)) count=8; }; done; for d in vdb vdc vdd; do blockdev --rereadpt /dev/$d; done; rm -rf /root/restic-repo; true' >/dev/null 2>&1 || true
fi
$L put "$VM" dev/lab/snapshot.sh /root/snapshot.sh
H 'test -f /root/before.txt || sh /root/snapshot.sh /root/before.txt'
step "install"
BIN=dist/haznedar-linux-amd64; H 'test -f /etc/alpine-release' && BIN=dist/haznedar-linux-amd64-musl
$L put "$VM" "$BIN" /tmp/hz
$L put "$VM" scripts/install.sh /tmp/install.sh
H 'sh /tmp/install.sh --binary /tmp/hz >/dev/null; rc=$?; rm -f /tmp/hz /tmp/install.sh; exit $rc' || fail install

case $TYPE in
zfs)
	step "ZFS pool and its disks"
	H "haznedar pool-create '{\"name\":\"data\",\"type\":\"zfs\",\"layout\":\"mirror\",\"disks\":[\"vdb\",\"vdc\"]}'" >/dev/null || fail "pool"
	H "haznedar pool-disks-check data '{\"action\":\"spare\",\"disks\":[\"vdd\"]}'" || fail "check spare"
	H "haznedar pool-disks data '{\"action\":\"spare\",\"disks\":[\"vdd\"]}'" >/dev/null || fail "add spare"
	H 'zpool status data' | grep -A1 '^\s*spares' | grep -q 'AVAIL' && pass "hot spare added" || fail "no spare"
	SPARE=$(H 'haznedar pools' | js "[m for m in d[0]['members'] if m.get('class')=='spare'][0]['path']")
	H "haznedar pool-disks data '{\"action\":\"remove\",\"member\":\"$SPARE\"}'" >/dev/null || fail "remove spare"
	H 'zpool status data' | grep -q spares && fail "spare still there" || pass "spare removed"
	H "haznedar pool-disks data '{\"action\":\"attach\",\"member\":\"mirror-0\",\"disks\":[\"vdd\"],\"eraseConfirm\":[\"vdd\"]}'" >/dev/null || fail "attach"
	[ "$(H 'zpool status data' | grep -c 'ONLINE.*0 *0 *0')" -ge 5 ] && pass "3-way mirror" || { H 'zpool status data'; fail "attach did not make a 3-way mirror"; }
	NEW=$(H 'haznedar pools' | js "d[0]['members'][-1]['path']")
	H "haznedar pool-disks data '{\"action\":\"remove\",\"member\":\"$NEW\"}'" >/dev/null || fail "detach"
	[ "$(H 'haznedar pools' | js "len(d[0]['members'])")" = 2 ] && pass "disk detached again" || fail "detach"
	;;
btrfs)
	step "Btrfs pool: a device added, then taken out again"
	H "haznedar pool-create '{\"name\":\"data\",\"type\":\"btrfs\",\"layout\":\"raid1\",\"disks\":[\"vdb\",\"vdc\"]}'" >/dev/null || fail "pool"
	MNT=$(H 'haznedar pools' | js "d[0]['mountpoint']")
	H "haznedar pool-disks data '{\"action\":\"add\",\"disks\":[\"vdd\"],\"eraseConfirm\":[\"vdd\"]}'" >/dev/null || fail "add"
	for _ in $(seq 1 60); do H "btrfs balance status $MNT" | grep -q 'No balance' && break; sleep 2; done
	[ "$(H "btrfs filesystem show $MNT" | grep -c devid)" = 3 ] && pass "device added (3 devices)" || fail "add: $(H "btrfs filesystem show $MNT")"
	H "haznedar pool-disks data '{\"action\":\"remove\",\"member\":\"$(member vdd)\"}'" >/dev/null || fail "remove"
	[ "$(H "btrfs filesystem show $MNT" | grep -c devid)" = 2 ] && pass "device removed again" || fail "remove: $(H "btrfs filesystem show $MNT")"
	[ "$(H 'haznedar pools' | js "len(d[0]['members'])")" = 2 ] && pass "pool record has 2 disks" || fail "pool record: $(H 'haznedar pools')"
	H 'wipefs /dev/vdd' | grep -q btrfs && fail "vdd still has a Btrfs label" || pass "removed disk is clean"
	;;
mdraid)
	step "mdraid pool ($FS): a spare in and out"
	H "haznedar pool-create '{\"name\":\"data\",\"type\":\"mdraid\",\"layout\":\"raid1\",\"fs\":\"$FS\",\"disks\":[\"vdb\",\"vdc\"]}'" >/dev/null || fail "pool"
	H "haznedar pool-disks data '{\"action\":\"spare\",\"disks\":[\"vdd\"],\"eraseConfirm\":[\"vdd\"]}'" >/dev/null || fail "add spare"
	H 'cat /proc/mdstat' | grep -q 'vdd[0-9]*\[[0-9]*\](S)' && pass "hot spare added" || fail "no spare: $(H 'cat /proc/mdstat')"
	# Haznedar refuses disk changes while the new array still resyncs: wait for it.
	for _ in $(seq 1 120); do H 'grep -qE "resync|recovery" /proc/mdstat' || break; sleep 5; done
	H "haznedar pool-disks data '{\"action\":\"remove\",\"member\":\"$(member vdd)\"}'" >/dev/null || fail "remove spare"
	H 'cat /proc/mdstat' | grep -q vdd && fail "vdd still in the array" || pass "spare removed"
	H 'mdadm --examine /dev/vdd' >/dev/null 2>&1 && fail "vdd still has an md label" || pass "removed disk is clean"
	[ "$(H 'haznedar pools' | js "len(d[0]['members'])")" = 2 ] && pass "pool record has 2 disks" || fail "pool record: $(H 'haznedar pools')"
	;;
*) fail "unknown pool type $TYPE" ;;
esac
MNT=$(H 'haznedar pools' | js "d[0].get('mountpoint','')")

step "user, share, quota"
H "echo '$PW' | haznedar user-create alice" >/dev/null || fail "user"
H "haznedar share-save '{\"name\":\"docs\",\"pool\":\"data\",\"users\":{\"alice\":\"rw\"},\"smb\":{\"enabled\":true}}'" >/dev/null || fail "share docs"
H "haznedar share-save '{\"name\":\"objects\",\"pool\":\"data\",\"users\":{\"alice\":\"rw\"}}'" >/dev/null || fail "share objects"
DOCS=$(H 'haznedar shares' | js "[s for s in d if s['name']=='docs'][0]['path']")
case $TYPE in
zfs)
	H "haznedar quota-set '{\"target\":\"share:docs\",\"kind\":\"user\",\"name\":\"alice\",\"limit\":104857600}'" >/dev/null || fail "quota"
	H 'zfs get -Hp -o value userquota@alice data/docs' | grep -q '^104857600$' && pass "ZFS user quota set" || fail "quota not set"
	;;
mdraid)
	H 'haznedar quotas-on data' >/dev/null || fail "quotas on"
	H "haznedar quota-set '{\"target\":\"pool:data\",\"kind\":\"user\",\"name\":\"alice\",\"limit\":104857600}'" >/dev/null || fail "quota"
	H 'haznedar quotas' | js "[q for t in d if t['id']=='pool:data' for q in t['quotas'] if q['name']=='alice'][0]" | grep -q 104857600 && pass "$FS user quota set" || fail "quota not set: $(H 'haznedar quotas')"
	;;
btrfs)
	H 'haznedar quotas' | js "[t for t in d if t['id']=='pool:data'][0]['reason']" | grep -q Btrfs && pass "quotas explained as not available on Btrfs" || fail "quota reason: $(H 'haznedar quotas')"
	;;
esac
H "head -c 9000 /dev/urandom | base64 >$DOCS/services.txt && chown alice $DOCS/services.txt"

TASKS=2
case $TYPE in
zfs)
	step "local replication with zfs send, full then incremental"
	H "haznedar task-save '{\"id\":\"rep1\",\"name\":\"docs copy\",\"kind\":\"replicate\",\"share\":\"docs\",\"enabled\":true,\"schedule\":{\"every\":\"manual\"},\"replicate\":{\"remote\":{\"host\":\"\"},\"target\":\"data/copy-docs\",\"keepRemote\":3}}'" >/dev/null || fail "replication task"
	H 'haznedar task-run rep1' >/dev/null && wait_task rep1 && pass "first replication" || fail "first replication"
	H 'zfs list -H -o name data/copy-docs' >/dev/null && pass "target dataset exists" || fail "no target"
	H "echo more > $DOCS/more.txt"
	H 'haznedar task-run rep1' >/dev/null && wait_task rep1 && pass "incremental replication" || fail "second replication"
	[ "$(H 'zfs list -H -t snapshot -o name -r data/copy-docs | wc -l')" = 2 ] && pass "two snapshots at the target" || fail "snapshots at the target: $(H 'zfs list -t snapshot -r data/copy-docs')"
	TASKS=3
	;;
btrfs)
	step "local replication with btrfs send, full then incremental"
	H "haznedar task-save '{\"id\":\"rep1\",\"name\":\"docs copy\",\"kind\":\"replicate\",\"share\":\"docs\",\"enabled\":true,\"schedule\":{\"every\":\"manual\"},\"replicate\":{\"remote\":{\"host\":\"\"},\"target\":\"$MNT/copy-docs\",\"keepRemote\":3}}'" >/dev/null || fail "replication task"
	H 'haznedar task-run rep1' >/dev/null && wait_task rep1 && pass "first replication" || fail "first replication"
	H "echo more > $DOCS/more.txt"
	H 'haznedar task-run rep1' >/dev/null && wait_task rep1 && pass "incremental replication" || fail "second replication"
	[ "$(H "ls -1 $MNT/copy-docs | wc -l")" = 2 ] && pass "two snapshots at the target" || fail "target: $(H "ls -la $MNT/copy-docs")"
	H "test -f \"\$(ls -1d $MNT/copy-docs/* | tail -n1)/more.txt\"" && pass "the newest copy has the new file" || fail "incremental content"
	TASKS=3
	;;
esac

step "restic backup and restore"
BAK='{"id":"bak1","name":"docs backup","kind":"backup","share":"docs","enabled":true,"schedule":{"every":"daily","hour":3,"minute":0},"backup":{"repository":"/root/restic-repo","password":"Backup-Passw0rd","keep":{"daily":7}}}'
if [ -n "${NO_RESTIC_RCLONE:-}" ]; then
	# Refused when saved, with the reason, and nothing is installed for it.
	OUT=$(H "haznedar task-save '$BAK'" 2>&1) && fail "backup task saved without restic" || { echo "$OUT" | grep -q "not packaged" && pass "backup refused with the reason" || fail "backup: $OUT"; }
else
H "haznedar task-save '$BAK'" >/dev/null || fail "backup task"
H 'haznedar task-run bak1' >/dev/null && wait_task bak1 && pass "backup ran" || fail "backup"
SNAP=$(H 'haznedar backups bak1' | js "d[0]['id']")
H "haznedar backup-restore bak1 $SNAP" >/dev/null || fail "restore"
sleep 5
H "find $DOCS -path '*restored-*' -name services.txt | grep -q ." && pass "restored into the share" || fail "nothing restored"
fi

step "WebDAV"
H "haznedar service-set webdav '{\"enabled\":true,\"settings\":{\"shares\":[\"docs\"]}}'" >/dev/null || fail "webdav on"
echo "dav $(date)" >"${TMPDIR:-/tmp}/hz-dav.txt"
curl -skf -u "alice:$PW" -T "${TMPDIR:-/tmp}/hz-dav.txt" "https://$IP:8422/docs/dav.txt" && pass "WebDAV upload" || fail "WebDAV upload"
curl -skf -u "alice:$PW" "https://$IP:8422/docs/dav.txt" | grep -q dav && pass "WebDAV download" || fail "WebDAV download"
[ "$(H "stat -c %U $DOCS/dav.txt")" = alice ] && pass "file belongs to alice" || fail "file owner: $(H "stat -c %U $DOCS/dav.txt")"
[ "$(curl -sk -o /dev/null -w '%{http_code}' -u 'alice:wrong' "https://$IP:8422/docs/")" = 401 ] && pass "wrong password refused" || fail "wrong password accepted"

step "FTPS"
H "haznedar service-set ftp '{\"enabled\":true,\"settings\":{\"users\":[\"alice\"],\"tls\":\"required\"}}'" >/dev/null || fail "ftp on"
curl -skf --ssl-reqd -u "alice:$PW" "ftp://$IP/data/docs/" | grep -q dav.txt && pass "FTPS list" || fail "FTPS list"
curl -sk -u "alice:$PW" "ftp://$IP/data/docs/" >/dev/null 2>&1 && fail "plain FTP accepted" || pass "plain FTP refused"

step "SFTP"
SFTP_ON="haznedar service-set sftp '{\"enabled\":true,\"settings\":{\"users\":[\"alice\"]}}'"
if ! H 'grep -qiE "^[[:space:]]*Include[[:space:]]+/etc/ssh/sshd_config.d/" /etc/ssh/sshd_config'; then
	# OpenSSH before 8.2 (RHEL 8 family): Haznedar does not edit sshd_config itself; it says
	# what the admin has to add. The admin does, and takes it out again after the uninstall.
	OUT=$(H "$SFTP_ON" 2>&1) && fail "sftp on without the Include" || { echo "$OUT" | grep -q "does not include" && pass "SFTP refused with the reason" || fail "sftp: $OUT"; }
	H "$SVC" 'cp -a /etc/ssh/sshd_config /root/sshd_config.orig && sed -i "1i Include /etc/ssh/sshd_config.d/*.conf" /etc/ssh/sshd_config && { test -d /etc/ssh/sshd_config.d || { mkdir /etc/ssh/sshd_config.d && touch /root/sshd_config.d.made; }; } && sv reload sshd'
fi
H "$SFTP_ON" >/dev/null || fail "sftp on"
H 'sshd -T -C user=alice,host=x,addr=127.0.0.1 | grep -qi "^forcecommand internal-sftp"' && pass "alice: SFTP only" || fail "no ForceCommand for alice"
H 'sshd -T -C user=root,host=x,addr=127.0.0.1 | grep -qi "^forcecommand internal"' && fail "root affected" || pass "root not affected"
ASK=$(mktemp); printf '#!/bin/sh\necho %s\n' "$PW" >"$ASK"; chmod +x "$ASK"
SO="-o StrictHostKeyChecking=no -o UserKnownHostsFile=/dev/null -o PubkeyAuthentication=no -o LogLevel=ERROR"
printf 'put /etc/hostname data/docs/sftp.txt\nls /\n' | SSH_ASKPASS=$ASK SSH_ASKPASS_REQUIRE=force setsid -w sftp $SO "alice@$IP" >/dev/null 2>&1
[ "$(H "stat -c %U $DOCS/sftp.txt")" = alice ] && pass "SFTP upload as alice" || fail "SFTP upload"
OUT=$(SSH_ASKPASS=$ASK SSH_ASKPASS_REQUIRE=force setsid -w ssh $SO "alice@$IP" id 2>&1 || true)
echo "$OUT" | grep -q "sftp connections only" && pass "no shell for alice" || fail "alice got a shell"
rm -f "$ASK"

step "S3 (Versity Gateway) used through rclone by a cloud sync task"
H "haznedar service-set s3 '{\"enabled\":true,\"settings\":{\"share\":\"objects\",\"accessKey\":\"labaccesskey1\",\"secretKey\":\"labsecretkey1234567890\"}}'" >/dev/null || fail "s3 on"
H "$SVC" 'sv is-active haznedar-s3' | grep -q active && pass "S3 service running" || fail "S3 not running: $(H 'journalctl -u haznedar-s3 -n 20 --no-pager 2>/dev/null || grep haznedar-s3 /var/log/messages | tail -n 20')"
if [ -z "${NO_RESTIC_RCLONE:-}" ]; then
H "haznedar cloud-save '{\"name\":\"local-s3\",\"type\":\"s3\",\"settings\":{\"provider\":\"Other\",\"access_key_id\":\"labaccesskey1\",\"secret_access_key\":\"labsecretkey1234567890\",\"endpoint\":\"https://127.0.0.1:9000\",\"skip_tls_verify\":\"true\"}}'" >/dev/null || fail "cloud account"
H "haznedar task-save '{\"id\":\"sync1\",\"name\":\"docs to s3\",\"kind\":\"sync\",\"share\":\"docs\",\"enabled\":true,\"schedule\":{\"every\":\"manual\"},\"sync\":{\"remote\":\"local-s3\",\"path\":\"bucket1/docs\",\"direction\":\"push\",\"mode\":\"copy\"}}'" >/dev/null || fail "sync task"
H 'haznedar task-run sync1' >/dev/null && wait_task sync1 2>/dev/null && pass "cloud sync ran" || fail "cloud sync"
OBJ=$(H 'haznedar shares' | js "[s for s in d if s['name']=='objects'][0]['path']")
H "test -f $OBJ/bucket1/docs/dav.txt" && pass "objects arrived through S3" || fail "no objects in $OBJ"
fi

step "discovery and DLNA"
WSD=true; [ -n "${NO_WSD:-}" ] && WSD=false
H "haznedar service-set discovery '{\"enabled\":true,\"settings\":{\"wsd\":$WSD,\"mdns\":true}}'" >/dev/null || fail "discovery on"
H "$SVC" 'sv is-active avahi-daemon' | grep -q active && pass "mDNS running" || fail "avahi not running"
if [ "$WSD" = true ]; then
	H "$SVC" 'sv is-active wsdd wsdd-server 2>/dev/null | grep -q "^active"' && pass "WS-Discovery running" || fail "wsdd not running"
fi
if [ -z "${NO_DLNA:-}" ]; then
	H "haznedar service-set dlna '{\"enabled\":true,\"settings\":{\"shares\":[{\"share\":\"docs\"}]}}'" >/dev/null || fail "dlna on"
	H "$SVC" 'sv is-active minidlna' | grep -q active && pass "DLNA running" || fail "minidlna not running"
fi

step "iSCSI volume, connected from the VM itself"
if [ -n "${NO_ISCSI:-}" ]; then
	OUT=$(H "haznedar volume-create '{\"name\":\"vol1\",\"pool\":\"data\",\"size\":536870912,\"thin\":true,\"initiators\":[\"iqn.2026-12.lab.test:x\"]}'" 2>&1 || true)
	echo "$OUT" | grep -qi "not available" && pass "iSCSI refused with the reason" || fail "iSCSI: $OUT"
else
	H 'command -v iscsiadm >/dev/null' || fail "open-iscsi missing in the VM image"
	# The initiator name is made when iscsid first starts: keep the file as it was for the
	# uninstall comparison.
	H "$SVC" 'if test -f /etc/iscsi/initiatorname.iscsi; then cp -a /etc/iscsi/initiatorname.iscsi /root/initiatorname.bak; else touch /root/initiatorname.none; fi; sv start iscsid; sleep 1'
	INI=$(H "sed -n 's/^InitiatorName=//p' /etc/iscsi/initiatorname.iscsi")
	H "haznedar volume-create '{\"name\":\"vol1\",\"pool\":\"data\",\"size\":536870912,\"thin\":true,\"initiators\":[\"$INI\"]}'" >/dev/null || fail "volume"
	IQN=$(H 'haznedar volumes' | js "d[0]['iqn']")
	VDEV=$(H 'haznedar volumes' | js "d[0]['device']")
	H "iscsiadm -m discovery -t st -p 127.0.0.1 >/dev/null && iscsiadm -m node -T $IQN -p 127.0.0.1 --login >/dev/null" || fail "iSCSI login"
	sleep 2
	H "lsblk -S -o NAME,TRAN | grep -q iscsi" && pass "iSCSI disk visible" || fail "no iSCSI disk"
	H 'haznedar volumes' | js "d[0]['sessions'][0]['initiator']" | grep -q "$INI" && pass "session shown" || fail "session not shown"
	H "iscsiadm -m node -T $IQN -p 127.0.0.1 --logout >/dev/null; iscsiadm -m node -o delete -T $IQN >/dev/null; iscsiadm -m discoverydb -t st -p 127.0.0.1 -o delete >/dev/null 2>&1; true"
	H 'haznedar volume-delete vol1' >/dev/null || fail "volume delete"
	H "$SVC" 'sv stop iscsid iscsid.socket; test -f /root/initiatorname.bak && mv /root/initiatorname.bak /etc/iscsi/initiatorname.iscsi; test -f /root/initiatorname.none && rm -f /etc/iscsi/initiatorname.iscsi /root/initiatorname.none; grep -q /etc/multipath/wwids /root/before.txt || rm -f /etc/multipath/wwids; rmdir /etc/multipath 2>/dev/null; true'
	# ZFS: the dataset (on OpenRC the /dev/zvol link goes with the volume's script).
	if [ "$TYPE" = zfs ]; then KEPT="zfs list -H ${VDEV#/dev/zvol/}"; else KEPT="test -e $VDEV"; fi
	H "$KEPT" >/dev/null && pass "volume data kept after delete ($VDEV)" || fail "volume data gone"
	[ "$TYPE" = zfs ] || H "rm -f $VDEV; rmdir $(dirname "$VDEV") 2>/dev/null; true"
fi

step "settings export and audit log"
[ -n "${NO_RESTIC_RCLONE:-}" ] && TASKS=$((TASKS - 2)) # neither the backup nor the sync task exists
H 'haznedar config-export' | js "len(d['shares']), len(d.get('tasks') or []), d['secrets']" | grep -q "^2 $TASKS False" && pass "settings exported without secrets" || fail "export"
H 'haznedar config-export' | grep -q 'Backup-Passw0rd' && fail "password in an export without secrets" || pass "no passwords in the export"
H 'haznedar audit' | grep -q 'PUT /api/v1/services/webdav' && pass "changes in the audit log" || fail "audit log"

step "clean up and uninstall"
SVCS="discovery s3 ftp webdav"; [ -z "${NO_DLNA:-}" ] && SVCS="dlna $SVCS"; SVCS="$SVCS sftp"
for s in $SVCS; do H "haznedar service-set $s '{\"enabled\":false}'" >/dev/null || fail "turn off $s"; done
TL="sync1 bak1"; [ -n "${NO_RESTIC_RCLONE:-}" ] && TL=""; [ "$TASKS" = 3 ] && TL="$TL rep1"
for t in $TL; do H "haznedar task-delete $t" >/dev/null || fail "delete task $t"; done
[ -n "${NO_RESTIC_RCLONE:-}" ] || H 'haznedar cloud-delete local-s3' >/dev/null || fail "delete cloud account"
H 'rm -rf /root/restic-repo'
H 'haznedar share-delete docs --delete-data; haznedar share-delete objects --delete-data' >/dev/null || true
H 'haznedar pool-remove data --destroy' >/dev/null || fail "pool destroy"
H 'haznedar user-delete alice' >/dev/null || true
H 'haznedar uninstall --yes' >/dev/null || fail "uninstall"
H "$SVC" 'if test -f /root/sshd_config.orig; then mv /root/sshd_config.orig /etc/ssh/sshd_config; test -f /root/sshd_config.d.made && rmdir /etc/ssh/sshd_config.d 2>/dev/null; rm -f /root/sshd_config.d.made; sv reload sshd; fi'
H 'sh /root/snapshot.sh /root/after.txt'
diff <(H cat /root/before.txt) <(H cat /root/after.txt) && pass "system identical to before install" || fail "system differs (diff above)"
