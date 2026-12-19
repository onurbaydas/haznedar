#!/usr/bin/env bash
# shellcheck disable=SC2015,SC2016 # pass/fail never fail themselves; the quoted text runs on the VM
# The UPS service with Network UPS Tools, end to end on one lab VM, with NUT's dummy-ups driver
# standing in for a UPS: it reads the UPS's state from a file, so a power cut is a line written
# to that file. The file is in /run, so it is gone after the VM stops and a battery that is
# "empty" cannot shut the VM down again at the next boot.
#   1. on mains: the state is read and shown;
#   2. on battery, above the chosen level: no shutdown;
#   3. on battery, below the chosen level: upsmon shuts the VM down by itself;
#   4. after the restart, the UPS turned off and an uninstall that leaves the system as it was.
#
#   dev/lab/e2e-ups.sh <vm>
set -euo pipefail
cd "$(dirname "$0")/../.."
VM=${1:-deb12}
L=dev/lab/lab.sh
pass() { printf '\033[1;32mPASS\033[0m %s\n' "$*"; }
fail() { printf '\033[1;31mFAIL\033[0m %s\n' "$*"; H 'haznedar services | head -60; journalctl -u "nut*" --no-pager | tail -20' 2>/dev/null || true; exit 1; }
step() { printf '\033[1;36m==>\033[0m %s\n' "$*"; }
H() { $L ssh "$VM" "$@"; }
js() { python3 -c "import json,sys; d=json.load(sys.stdin); print($1)"; }
DEV=/run/hz-ups.dev
# The charge comes before the status: with ignorelb the driver decides "low battery" when the
# status is set, from the charge it has at that moment.
ups() { H "printf 'battery.charge: %s\nbattery.runtime: %s\nups.model: Lab UPS\nups.status: %s\n' $2 $3 $1 > $DEV.new && mv $DEV.new $DEV"; }
status() { H 'haznedar services' | js "[s for s in d if s['id']=='ups'][0].get('status',{}).get('$1','')"; }
wait_for() { # wait_for KEY VALUE: until the status shows it (dummy-ups reads the file again after changes)
	for _ in $(seq 1 30); do [ "$(status "$1")" = "$2" ] && return 0; sleep 2; done
	return 1
}

step "clean up an earlier run and install"
H 'haznedar uninstall --yes; true' >/dev/null 2>&1 || true
H 'test ! -e /var/lib/haznedar' || fail "Haznedar from an earlier run is still installed"
$L put "$VM" dev/lab/snapshot.sh /root/snapshot.sh
H 'sh /root/snapshot.sh /root/ups-before.txt'
$L put "$VM" dist/haznedar-linux-amd64 /root/hz
$L put "$VM" scripts/install.sh /root/install.sh
H 'sh /root/install.sh --binary /root/hz >/dev/null' || fail install

step "1. on mains"
ups OL 100 3600
H "haznedar service-set ups '{\"enabled\":true,\"settings\":{\"mode\":\"local\",\"driver\":\"dummy-ups\",\"port\":\"$DEV\",\"shutdownPercent\":30}}'" >/dev/null || fail "ups on"
wait_for ups.status OL && pass "UPS read: on mains" || fail "status: $(status ups.status)"
[ "$(status ups.model)" = "Lab UPS" ] && pass "model shown" || fail "model"
[ "$(status battery.charge.low)" = 30 ] && pass "low-battery level set to 30%" || fail "battery.charge.low: $(status battery.charge.low)"

step "2. on battery at 60%: no shutdown"
ups OB 60 1800
wait_for ups.status OB && pass "on battery" || fail "status: $(status ups.status)"
sleep 20
H true && pass "still running" || fail "shut down too early"

step "3. on battery at 20%: upsmon shuts the VM down"
BOOT=$(H 'cat /proc/sys/kernel/random/boot_id')
ups OB 20 300
DOWN=
for _ in $(seq 1 60); do
	if ! H true 2>/dev/null || [ "$(virsh -q -c qemu:///system domstate "hz-$VM" 2>/dev/null)" = "shut off" ]; then DOWN=1; break; fi
	sleep 2
done
[ -n "$DOWN" ] && pass "shutdown started below 30%" || fail "no shutdown at 20%: $(H 'upsc ups@localhost ups.status' 2>&1)"
for _ in $(seq 1 60); do [ "$(virsh -q -c qemu:///system domstate "hz-$VM")" = "shut off" ] && break; sleep 2; done
[ "$(virsh -q -c qemu:///system domstate "hz-$VM")" = "shut off" ] && pass "VM powered off" || fail "VM did not power off"
virsh -q -c qemu:///system start "hz-$VM" >/dev/null
for _ in $(seq 1 100); do H true 2>/dev/null && break; sleep 3; done
[ "$(H 'cat /proc/sys/kernel/random/boot_id')" != "$BOOT" ] && pass "VM back up" || fail "same boot"
H 'journalctl -b -1 --no-pager | grep -E "upsmon.*(battery|FSD|shutdown)" | head -3'

step "4. UPS off, uninstall"
H "haznedar service-set ups '{\"enabled\":false}'" >/dev/null || fail "ups off"
H 'haznedar uninstall --yes' >/dev/null || fail uninstall
H 'rm -f /etc/killpower; sh /root/snapshot.sh /root/ups-after.txt; diff /root/ups-before.txt /root/ups-after.txt' && pass "system identical to before" || fail "system differs"
H 'rm -f /root/hz /root/install.sh'
pass "all done: UPS on $VM"
