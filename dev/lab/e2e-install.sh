#!/usr/bin/env bash
# End-to-end test of the real installation path on a lab VM: the one-command installer with
# the release binary, the service, sign-in through PAM with a real system account, the web API
# (CSRF, jobs), the embedded web interface, the CLI through the daemon's socket, a reboot, and
# an uninstall that must leave the system exactly as before.
#
#   dev/lab/e2e-install.sh <vm>          (build first: scripts/release.sh)
set -euo pipefail
cd "$(dirname "$0")/../.."
VM=$1
L=dev/lab/lab.sh
IP=$($L ip "$VM")
URL=https://$IP:8421
PW='Adm1n-Lab-Passw0rd'
pass() { printf '\033[1;32mPASS\033[0m %s\n' "$*"; }
fail() { printf '\033[1;31mFAIL\033[0m %s\n' "$*"; exit 1; }
step() { printf '\033[1;36m==>\033[0m %s\n' "$*"; }
J=$(mktemp -d); trap 'rm -rf "$J"' EXIT
api() { # api METHOD PATH [JSON] -> body on stdout, HTTP code in $J/code
	curl -sk -b "$J/c" -c "$J/c" -o "$J/body" -w '%{http_code}' -X "$1" -H "X-CSRF-Token: ${CSRF:-}" \
		${3:+-H 'Content-Type: application/json' --data "$3"} "$URL/api/v1$2" >"$J/code"
	cat "$J/body"
}
job() { # job METHOD PATH JSON: start a job, wait for it, succeed if it worked
	local id st
	id=$(api "$1" "$2" "${3:-}" | jq -r .id)
	[ "$(cat "$J/code")" = 202 ] || { cat "$J/body"; return 1; }
	for _ in $(seq 1 240); do
		st=$(api GET "/jobs/$id" | jq -r .status)
		[ "$st" = running ] || break
		sleep 1
	done
	jq -e '.result.ok' "$J/body" >/dev/null || { jq '.result' "$J/body"; return 1; }
}

step "administrator account (the admin's own, before Haznedar)"
$L ssh "$VM" "id hzadmin >/dev/null 2>&1 || { G=\$(getent group sudo >/dev/null && echo sudo || echo wheel); if command -v useradd >/dev/null; then getent group \$G >/dev/null || groupadd -r \$G; useradd -m -G \$G hzadmin; else adduser -D hzadmin && addgroup hzadmin \$G; fi; }; echo 'hzadmin:$PW' | chpasswd"
$L put "$VM" dev/lab/snapshot.sh /root/snapshot.sh
$L ssh "$VM" 'sh /root/snapshot.sh /root/before.txt'

step "one-command install"
BIN=dist/haznedar-linux-amd64; $L ssh "$VM" 'test -f /etc/alpine-release' && BIN=dist/haznedar-linux-amd64-musl
$L put "$VM" "$BIN" /tmp/haznedar-linux-amd64
$L put "$VM" scripts/install.sh /tmp/install.sh
$L ssh "$VM" 'sh /tmp/install.sh --binary /tmp/haznedar-linux-amd64; rc=$?; rm -f /tmp/install.sh /tmp/haznedar-linux-amd64; exit $rc' || fail "install"
curl -sk "$URL/healthz" | grep -q '"ok":true' && pass "service answers on $URL" || fail "no answer on $URL"

step "web interface and sign-in"
curl -sk "$URL/" | grep -q '<div id="app">' && pass "web interface served" || fail "no web interface"
curl -sk -I "$URL/" | grep -qi 'content-security-policy' && pass "security headers" || fail "no CSP header"
api GET /system >/dev/null; [ "$(cat "$J/code")" = 401 ] && pass "API refuses without sign-in" || fail "API open without sign-in"
api POST /auth/login '{"user":"hzadmin","password":"wrong"}' >/dev/null; [ "$(cat "$J/code")" = 401 ] && pass "wrong password refused" || fail "wrong password: $(cat "$J/code")"
api POST /auth/login '{"user":"nobody","password":"x"}' >/dev/null; [ "$(cat "$J/code")" = 401 ] && pass "non-admin refused" || fail "non-admin: $(cat "$J/code")"
CSRF=$(api POST /auth/login "{\"user\":\"hzadmin\",\"password\":\"$PW\"}" | jq -r .csrf)
[ "$(cat "$J/code")" = 200 ] && [ -n "$CSRF" ] && pass "sign-in with a system account" || fail "sign-in: $(cat "$J/body")"
api GET /system | jq -e '.host.os.pretty' >/dev/null && pass "system info" || fail "system info"
SAVED=$CSRF; CSRF=bad; api POST /users '{"name":"x"}' >/dev/null; CSRF=$SAVED
[ "$(cat "$J/code")" = 403 ] && pass "request without the CSRF token refused" || fail "CSRF: $(cat "$J/code")"

step "pool, user and share through the API"
api POST /pools/plan '{"name":"data","disks":["vdb","vdc"]}' | jq -r '"recommended: \(.request.type) \(.request.layout), usable \(.usable)"'
job POST /pools '{"name":"data","disks":["vdb","vdc"]}' && pass "pool created" || fail "pool"
job POST /users "{\"name\":\"bob\",\"password\":\"B0b-Passw0rd\"}" && pass "user created" || fail "user"
job PUT /shares/docs '{"pool":"data","users":{"bob":"rw"},"smb":{"enabled":true}}' && pass "share created" || fail "share"
echo "api test" >"$J/f.txt"
smbclient "//$IP/docs" -U 'bob%B0b-Passw0rd' -c "put $J/f.txt f.txt" >/dev/null && pass "SMB write to the new share" || fail "SMB"
$L ssh "$VM" 'haznedar shares' | grep -q '"docs"' && pass "CLI works through the daemon" || fail "CLI via daemon"

step "reboot"
$L ssh "$VM" 'systemctl reboot 2>/dev/null || reboot' || true
sleep 20
for _ in $(seq 1 60); do curl -sk "$URL/healthz" | grep -q ok && break; sleep 3; done
curl -sk "$URL/healthz" | grep -q '"ok":true' && pass "service back after reboot" || fail "service after reboot"
for _ in $(seq 1 40); do $L ssh "$VM" true 2>/dev/null && break; sleep 3; done
CSRF=$(api POST /auth/login "{\"user\":\"hzadmin\",\"password\":\"$PW\"}" | jq -r .csrf)
api GET /pools | jq -e '.[0].health == "online"' >/dev/null && pass "pool online after reboot" || fail "pool after reboot: $(cat "$J/body")"

[ -n "${STOP_BEFORE_UNINSTALL:-}" ] && { step "stopping before uninstall as asked"; exit 0; }
step "uninstall"
$L ssh "$VM" 'haznedar uninstall --yes' || fail "uninstall reported errors"
$L ssh "$VM" 'sh /root/snapshot.sh /root/after.txt'
diff <($L ssh "$VM" cat /root/before.txt) <($L ssh "$VM" cat /root/after.txt) && pass "system identical to before install" || fail "system differs after uninstall (diff above)"
curl -sk -m 5 "$URL/healthz" >/dev/null 2>&1 && fail "still answering after uninstall" || pass "service gone"
