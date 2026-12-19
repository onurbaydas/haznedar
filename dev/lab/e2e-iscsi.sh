#!/usr/bin/env bash
# shellcheck disable=SC2015,SC2016 # pass/fail never fail themselves; the quoted text runs on the VM
# iSCSI on an LVM thin pool with CHAP, end to end on one lab VM, the VM being its own initiator:
#   1. a thin volume open to any initiator that knows the CHAP secret: refused without CHAP and
#      with a wrong secret, connected with the right one; 64 MB written through iSCSI and read
#      back, and the thin pool fills only by what was written;
#   2. a second volume for one named initiator, with CHAP on top;
#   3. both volumes deleted (their thin volumes stay, as their data is the person's), and an
#      uninstall that leaves the system as it was.
#
#   dev/lab/e2e-iscsi.sh <vm>      (a VM whose distribution packages targetcli: not Arch)
set -euo pipefail
cd "$(dirname "$0")/../.."
VM=${1:-deb12}
L=dev/lab/lab.sh
pass() { printf '\033[1;32mPASS\033[0m %s\n' "$*"; }
fail() { printf '\033[1;31mFAIL\033[0m %s\n' "$*"; H 'haznedar volumes; targetcli ls 2>/dev/null | head -40' 2>/dev/null || true; exit 1; }
step() { printf '\033[1;36m==>\033[0m %s\n' "$*"; }
H() { $L ssh "$VM" "$@"; }
js() { python3 -c "import json,sys; d=json.load(sys.stdin); print($1)"; }
SECRET=Chap0Secret42 # 12 to 16 letters or digits
forget() { # log out of every session and forget every node and discovery record
	H 'for i in $(iscsiadm -m session 2>/dev/null | grep -o "iqn[^ ]*"); do iscsiadm -m node -T $i --logout; done; iscsiadm -m node -o delete; iscsiadm -m discoverydb -t st -p 127.0.0.1 -o delete; true' >/dev/null 2>&1 || true
}
initiator_back() { # the initiator name file as it was before (iscsid makes it when it first starts)
	H 'systemctl stop iscsid iscsid.socket; test -f /root/initiatorname.bak && mv /root/initiatorname.bak /etc/iscsi/initiatorname.iscsi; test -f /root/initiatorname.none && rm -f /etc/iscsi/initiatorname.iscsi /root/initiatorname.none; rm -f /etc/multipath/wwids; rmdir /etc/multipath; true' >/dev/null 2>&1 || true
}
login() { # login IQN [user secret]: 0 when the session came up
	local iqn=$1 n="iscsiadm -m node -T $1 -p 127.0.0.1"
	H "iscsiadm -m discovery -t st -p 127.0.0.1 >/dev/null" || return 1
	if [ $# -eq 3 ]; then
		H "$n -o update -n node.session.auth.authmethod -v CHAP && $n -o update -n node.session.auth.username -v $2 && $n -o update -n node.session.auth.password -v $3" >/dev/null || return 1
	fi
	H "timeout 60 $n --login >/dev/null 2>&1" || { H "$n -o delete >/dev/null 2>&1; true"; return 1; }
	: "$iqn"
}
logout() { H "iscsiadm -m node -T $1 -p 127.0.0.1 --logout >/dev/null; iscsiadm -m node -T $1 -o delete >/dev/null; true"; }
disk_of() { # the block device of the session to IQN
	H "for s in /sys/class/iscsi_session/session*; do if [ \"\$(cat \$s/targetname)\" = $1 ]; then ls \$s/device/target*/*/block; fi; done" | head -n1
}

step "clean up an earlier run and install"
forget
initiator_back
H 'haznedar uninstall --yes; vgremove -ff -y data; wipefs -aq /dev/vdb /dev/vdc /dev/vdd; true' >/dev/null 2>&1 || true
H 'test ! -e /var/lib/haznedar' || fail "Haznedar from an earlier run is still installed"
H 'command -v iscsiadm >/dev/null' || fail "open-iscsi missing in the VM image"
$L put "$VM" dev/lab/snapshot.sh /root/snapshot.sh
H 'sh /root/snapshot.sh /root/iscsi-before.txt'
$L put "$VM" dist/haznedar-linux-amd64 /root/hz
$L put "$VM" scripts/install.sh /root/install.sh
H 'sh /root/install.sh --binary /root/hz >/dev/null' || fail install
H "haznedar pool-create '{\"name\":\"data\",\"type\":\"lvm\",\"layout\":\"linear\",\"disks\":[\"vdb\"]}'" >/dev/null || fail "pool"
H 'if test -f /etc/iscsi/initiatorname.iscsi; then cp -a /etc/iscsi/initiatorname.iscsi /root/initiatorname.bak; else touch /root/initiatorname.none; fi; systemctl start iscsid; sleep 1'
INI=$(H "sed -n 's/^InitiatorName=//p' /etc/iscsi/initiatorname.iscsi")

step "1. a thin volume behind CHAP only"
H "haznedar volume-create '{\"name\":\"vol1\",\"pool\":\"data\",\"size\":1073741824,\"thin\":true,\"chapUser\":\"hzlab\",\"chapPassword\":\"$SECRET\"}'" >/dev/null || fail "volume-create"
V1=$(H 'haznedar volumes' | js "[v for v in d if v['name']=='vol1'][0]")
IQN1=$(echo "$V1" | python3 -c "import ast,sys; print(ast.literal_eval(sys.stdin.read())['iqn'])")
H 'lvs --noheadings -o lv_name,pool_lv,lv_size --units b data' | grep -q 'iscsi-vol1 *thinpool *1073741824B' && pass "thin volume of 1 GiB in the thin pool" || fail "no thin volume"
echo "$V1" | grep -q "$SECRET" && fail "the CHAP secret is shown by the API" || pass "the CHAP secret is not shown"
login "$IQN1" && fail "connected without CHAP" || pass "refused without CHAP"
forget
login "$IQN1" hzlab WrongSecret99 && fail "connected with a wrong secret" || pass "refused with a wrong secret"
forget
login "$IQN1" hzlab "$SECRET" && pass "connected with CHAP" || fail "CHAP login"
sleep 2
D1=$(disk_of "$IQN1")
[ -n "$D1" ] && pass "iSCSI disk /dev/$D1" || fail "no disk for the session"
B=$(H 'lvs --noheadings -o data_percent data/iscsi-vol1' | tr -d ' ')
H "dd if=/dev/urandom of=/root/i.blob bs=1M count=64 status=none && dd if=/root/i.blob of=/dev/$D1 bs=1M oflag=direct status=none && sync"
H "echo 3 > /proc/sys/vm/drop_caches; cmp <(head -c 67108864 /dev/$D1) /root/i.blob" && pass "64 MB written and read back through iSCSI" || fail "data differs"
A=$(H 'lvs --noheadings -o data_percent data/iscsi-vol1' | tr -d ' ')
python3 -c "import sys; b,a=float('${B:-0}'.replace(',','.')),float('$A'.replace(',','.')); sys.exit(0 if 5<a-b<9 else 1)" && pass "thin volume filled by what was written ($B% → $A% of 1 GiB)" || fail "thin use $B% → $A%"
H 'haznedar volumes' | js "[v for v in d if v['name']=='vol1'][0]['sessions'][0]['initiator']" | grep -q "$INI" && pass "session shown" || fail "session not shown"
logout "$IQN1"

step "2. a volume for one initiator, with CHAP"
H "haznedar volume-create '{\"name\":\"vol2\",\"pool\":\"data\",\"size\":268435456,\"thin\":true,\"initiators\":[\"$INI\"],\"chapUser\":\"hzlab2\",\"chapPassword\":\"$SECRET\"}'" >/dev/null || fail "volume-create vol2"
IQN2=$(H 'haznedar volumes' | js "[v for v in d if v['name']=='vol2'][0]['iqn']")
forget
login "$IQN2" && fail "vol2 without CHAP" || pass "vol2 refused without CHAP"
forget
login "$IQN2" hzlab2 "$SECRET" && pass "vol2 connected (named initiator, CHAP)" || fail "vol2 login"
logout "$IQN2"
forget

step "3. reboot: the exports come back"
H 'systemctl reboot' >/dev/null 2>&1 || true
sleep 15
for _ in $(seq 1 100); do H true 2>/dev/null && break; sleep 3; done
H 'for i in $(seq 1 60); do curl -sk -o /dev/null https://127.0.0.1:8421/healthz && break; sleep 1; done; systemctl start iscsid; true'
login "$IQN1" hzlab "$SECRET" && pass "vol1 back after reboot" || fail "vol1 after reboot"
D1=$(disk_of "$IQN1")
H "cmp <(head -c 67108864 /dev/$D1) /root/i.blob" && pass "data intact after reboot" || fail "data after reboot"
logout "$IQN1"
forget

step "4. delete the volumes, uninstall"
H 'haznedar volume-delete vol1 && haznedar volume-delete vol2' >/dev/null || fail "volume-delete"
H 'lvs data/iscsi-vol1 data/iscsi-vol2 >/dev/null' && pass "thin volumes kept (their data is the person's)" || fail "thin volumes gone"
initiator_back
H 'haznedar uninstall --yes' >/dev/null || fail uninstall
H 'sh /root/snapshot.sh /root/iscsi-after.txt; diff /root/iscsi-before.txt /root/iscsi-after.txt' && pass "system identical to before" || fail "system differs"
H 'vgremove -ff -y data; wipefs -aq /dev/vdb; rm -f /root/i.blob /root/hz /root/install.sh; true' >/dev/null 2>&1
pass "all done: iSCSI on LVM with CHAP on $VM"
