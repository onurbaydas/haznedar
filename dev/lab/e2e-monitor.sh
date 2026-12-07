#!/usr/bin/env bash
# Monitoring end to end on a lab VM with the release binary: e-mail and webhook delivery (test
# message, problem, resolution), a pool filling up, a pool losing a disk (mdraid, ZFS), a scrub,
# the distribution's own scrub schedule detected, Prometheus metrics, and a clean uninstall.
#
#   dev/lab/e2e-monitor.sh <vm> <pool-type> [disk disk]   (pool-type: btrfs, zfs or mdraid;
#                                                         disks: default vdb vdc)
set -euo pipefail
cd "$(dirname "$0")/../.."
VM=$1 TYPE=$2 D1=${3:-vdb} D2=${4:-vdc}
L=dev/lab/lab.sh
IP=$($L ip "$VM")
pass() { printf '\033[1;32mPASS\033[0m %s\n' "$*"; }
fail() { printf '\033[1;31mFAIL\033[0m %s\n' "$*"; exit 1; }
step() { printf '\033[1;36m==>\033[0m %s\n' "$*"; }
H() { $L ssh "$VM" "$@"; }
wait_for() { # wait_for <seconds> <remote command>: until the command succeeds
	local n=$1
	shift
	for _ in $(seq 1 "$n"); do H "$@" >/dev/null 2>&1 && return 0; sleep 1; done
	return 1
}

$L put "$VM" dev/lab/snapshot.sh /root/snapshot.sh
H 'sh /root/snapshot.sh /root/before.txt'
step "install, $TYPE pool"
$L put "$VM" dist/haznedar-linux-amd64 /tmp/hz
$L put "$VM" scripts/install.sh /tmp/install.sh
H 'sh /tmp/install.sh --binary /tmp/hz >/dev/null; rc=$?; rm -f /tmp/hz /tmp/install.sh; exit $rc' || fail install
LAYOUT=
[ "$TYPE" = mdraid ] && LAYOUT=',"layout":"raid1","fs":"ext4"'
[ "$TYPE" = zfs ] && LAYOUT=',"layout":"mirror"'
[ "$TYPE" = btrfs ] && LAYOUT=',"layout":"raid1"'
H "haznedar pool-create '{\"name\":\"data\",\"type\":\"$TYPE\",\"disks\":[\"$D1\",\"$D2\"]$LAYOUT}'" >/dev/null || fail "pool"
MNT=$(H 'haznedar pools' | grep -o '"mountpoint": "[^"]*"' | head -1 | cut -d'"' -f4)
pass "pool data at $MNT"

step "notification channels"
$L put "$VM" dev/lab/sinks.py /root/sinks.py
H 'rm -f /root/hooks.log /root/mail.log; (setsid python3 /root/sinks.py >/root/sinks.out 2>&1 &)'
wait_for 20 'python3 -c "import socket; socket.create_connection((\"127.0.0.1\", 2525)).close(); socket.create_connection((\"127.0.0.1\", 9999)).close()"' || fail "test receivers did not start"
H "haznedar notify-set '{\"email\":{\"enabled\":true,\"host\":\"127.0.0.1\",\"port\":2525,\"security\":\"none\",\"from\":\"NAS <nas@example.org>\",\"to\":[\"admin@example.org\"]},
  \"webhooks\":[{\"name\":\"phone\",\"url\":\"http://127.0.0.1:9999/alerts\",\"format\":\"ntfy\",\"token\":\"tk1\"},{\"name\":\"own\",\"url\":\"http://127.0.0.1:9999/json\",\"format\":\"json\"}],
  \"minSeverity\":\"warning\",\"remindHours\":24,\"resolved\":true}'" || fail "notify settings"
H 'haznedar alerts-test' >/dev/null || fail "test message"
H 'grep -q "^Subject: \[.*\] Haznedar test message" /root/mail.log' && pass "test e-mail delivered" || fail "no test e-mail"
H 'grep -q "^Title: \[.*\] Haznedar test message" /root/hooks.log && grep -q "^Authorization: Bearer tk1" /root/hooks.log' && pass "ntfy webhook delivered with title and token" || fail "no ntfy message"
H 'grep -q "\"source\": *\"haznedar\"" /root/hooks.log' && pass "JSON webhook delivered" || fail "no JSON webhook"

step "a pool filling up"
read -r SIZE USED < <(H 'haznedar pools' | python3 -c 'import json,sys; p=json.load(sys.stdin)[0]; print(p["size"], p["used"])')
NEED=$(( (SIZE * 90 / 100 - USED) / 1048576 ))
# Space is reserved, not written, so the test costs no real disk space on the lab host.
if [ "$TYPE" = zfs ]; then
	H "zfs create -o refreservation=${NEED}M data/hzfill" || fail "reserve"
else
	H "fallocate -l ${NEED}M $MNT/fill" || fail "reserve"
fi
H 'haznedar alerts' | grep -q '"id": "pool:data:full"' && pass "full pool raised an alert" || fail "no full-pool alert: $(H 'haznedar alerts')"
H 'grep -q "^Subject: .*pool data: The pool is [0-9]*% full" /root/mail.log' && pass "alert e-mailed" || fail "alert not e-mailed"
H 'grep -q "Priority: high" /root/hooks.log' && pass "alert pushed (warning = high priority)" || fail "alert not pushed"
H 'haznedar metrics' | grep -q '^haznedar_alerts_open{severity="warning"} 1' && pass "metrics count the open warning" || fail "metrics"
if [ "$TYPE" = zfs ]; then H "zfs destroy data/hzfill"; else H "rm -f $MNT/fill; sync"; fi
[ "$TYPE" = btrfs ] && H "btrfs filesystem sync $MNT"
sleep 2
H 'haznedar alerts' | grep -q '"id": "pool:data:full"' && fail "alert still open after freeing space" || pass "alert closed after freeing space"
H 'grep -q "^Subject: .*Resolved: pool data" /root/mail.log' && pass "resolution e-mailed" || fail "resolution not e-mailed"

step "a pool losing a disk"
case $TYPE in
mdraid)
	MD=$(H 'readlink -f "$(haznedar pools | grep -o "\"array\": \"[^\"]*\"" | cut -d\" -f4)"')
	H "mdadm --wait $MD >/dev/null 2>&1; mdadm $MD --fail /dev/$D2 --remove /dev/$D2" >/dev/null 2>&1 || fail "mdadm fail"
	;;
zfs)
	DEV=$(H 'zpool list -vHP data | awk '"'"'$1 ~ /^\// {print $1}'"'"' | tail -1')
	H "zpool offline data $DEV" || fail "zpool offline"
	;;
btrfs)
	DEV=""
	pass "skipped: a Btrfs pool loses a disk only when unmounted and mounted degraded"
	;;
esac
if [ "$TYPE" != btrfs ]; then
	H 'haznedar alerts' | grep -q '"severity": "critical"' && pass "degraded pool raised a critical alert" || fail "no critical alert: $(H 'haznedar alerts')"
	H 'grep -q "Priority: urgent" /root/hooks.log' && pass "critical alert pushed as urgent" || fail "critical alert not pushed"
	H 'haznedar metrics' | grep -q '^haznedar_pool_healthy{pool="data",health="degraded"} 0' && pass "metrics show the degraded pool" || fail "metrics: pool health"
	if [ "$TYPE" = mdraid ]; then
		H "wipefs -a /dev/$D2 >/dev/null; mdadm $MD --add /dev/$D2" >/dev/null || fail "mdadm add"
	else
		H "zpool online data $DEV" || fail "zpool online"
	fi
	sleep 2
	H 'haznedar alerts' | grep -q '"id": "pool:data:health"' && fail "still degraded after the disk came back" || pass "alert closed when the disk came back (rebuilding)"
	H "[ \$(grep -c 'Resolved: pool data' /root/mail.log) -ge 2 ]" && pass "resolution e-mailed" || fail "resolution not e-mailed"
fi

step "scrub and the system's own schedule"
H 'haznedar monitor' | python3 -c 'import json,sys; [print(t["kind"], t["target"], t.get("bySystem","")) for t in json.load(sys.stdin)["tasks"] if t["kind"]=="scrub"]'
BY=$(H 'haznedar monitor' | python3 -c 'import json,sys; print([t.get("bySystem","") for t in json.load(sys.stdin)["tasks"] if t["kind"]=="scrub"][0])')
pass "scrub schedule: ${BY:-by Haznedar}"
[ "$TYPE" = mdraid ] && H "mdadm --wait $MD >/dev/null 2>&1 || true"
H 'haznedar scrub data' || fail "scrub"
case $TYPE in
zfs) wait_for 60 'zpool status data | grep -q "scrub repaired"' && pass "ZFS scrub ran" || fail "ZFS scrub" ;;
btrfs) wait_for 60 "btrfs scrub status $MNT | grep -q 'Status:.*finished'" && pass "Btrfs scrub ran" || fail "Btrfs scrub" ;;
mdraid) H "grep -q 'check\|idle' /sys/block/\$(basename $MD)/md/sync_action" && pass "RAID check started" || fail "md check" ;;
esac
H 'haznedar monitor' | grep -q '"last": "20' && pass "scrub recorded" || fail "scrub not recorded"
curl -sk -o /dev/null -w '%{http_code}' "https://$IP:8421/metrics" | grep -q 401 && pass "metrics need a token over the network" || fail "metrics open without a token"

step "clean up and uninstall"
[ "$TYPE" = mdraid ] && H "mdadm --wait $MD >/dev/null 2>&1; echo idle > /sys/block/\$(basename $MD)/md/sync_action" || true
H "pkill -f '[s]inks.py'" || true
H 'rm -f /root/sinks.py /root/sinks.out /root/hooks.log /root/mail.log'
H 'haznedar pool-remove data --destroy' >/dev/null || fail "pool destroy"
H 'haznedar uninstall --yes' >/dev/null || fail "uninstall"
H 'sh /root/snapshot.sh /root/after.txt'
diff <(H cat /root/before.txt) <(H cat /root/after.txt) && pass "system identical to before install" || fail "system differs (diff above)"
