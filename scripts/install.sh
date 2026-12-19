#!/bin/sh
# Haznedar installer.
#
#   curl -fsSL https://github.com/onurbaydas/haznedar/releases/latest/download/install.sh | sudo sh
#
# Downloads the program for this machine, checks its SHA-256 sum against the release, and runs
# "haznedar install", which sets up the service and records every change it makes. Nothing is
# left in temporary directories. Remove everything again with: sudo haznedar uninstall
#
# Options (after "sh -s --" when piping):
#   --version vX.Y.Z   install that release instead of the latest
#   --binary FILE      install a binary you already have (offline install; no download)
#   --uninstall        remove Haznedar and every change it made (your data stays)
set -eu

REPO=${HAZNEDAR_REPO:-onurbaydas/haznedar}
VERSION=latest
BINARY=

say() { printf '%s\n' "$*"; }
die() { printf 'haznedar install: %s\n' "$*" >&2; exit 1; }

while [ $# -gt 0 ]; do
	case $1 in
		--version) [ $# -ge 2 ] || die "--version needs a value"; VERSION=$2; shift 2 ;;
		--binary) [ $# -ge 2 ] || die "--binary needs a file"; BINARY=$2; shift 2 ;;
		--uninstall)
			[ "$(id -u)" = 0 ] || die "run as root (sudo)"
			command -v haznedar >/dev/null 2>&1 || [ -x /usr/local/bin/haznedar ] || die "Haznedar is not installed"
			exec /usr/local/bin/haznedar uninstall ;;
		-h|--help) sed -n '2,15p' "$0" 2>/dev/null | sed 's/^# \{0,1\}//'; exit 0 ;;
		*) die "unknown option $1" ;;
	esac
done

[ "$(uname -s)" = Linux ] || die "Haznedar runs on Linux; this is $(uname -s). See docs/support.md."
[ "$(id -u)" = 0 ] || die "run as root, for example: curl -fsSL … | sudo sh"

case $(uname -m) in
	x86_64|amd64) ARCH=amd64 ;;
	aarch64|arm64) ARCH=arm64 ;;
	*) die "no build for $(uname -m) yet. See docs/support.md." ;;
esac

if [ -d /run/systemd/system ]; then :
elif command -v openrc-run >/dev/null 2>&1 || [ -x /sbin/openrc-run ]; then :
else die "neither systemd nor OpenRC is running the system; Haznedar needs one of them to run its service"
fi

if [ -x /usr/bin/haznedar ] && { dpkg -S /usr/bin/haznedar >/dev/null 2>&1 || rpm -qf /usr/bin/haznedar >/dev/null 2>&1; }; then
	die "Haznedar is installed from a .deb or .rpm package here; update it with apt, dnf or zypper"
fi

# glibc systems get the PAM build; musl systems (Alpine) the build that checks /etc/shadow.
LIBC=
if ldd --version 2>&1 | grep -qiE 'glibc|gnu libc'; then :
elif ldd --version 2>&1 | grep -qi musl || [ -e /lib/ld-musl-x86_64.so.1 ] || [ -e /lib/ld-musl-aarch64.so.1 ]; then LIBC=-musl
else die "this system uses neither the GNU C library nor musl. See docs/support.md for what is supported."
fi

TMP=$(mktemp -d)
trap 'rm -rf "$TMP"' EXIT INT TERM

if [ -n "$BINARY" ]; then
	[ -f "$BINARY" ] || die "$BINARY does not exist"
	cp "$BINARY" "$TMP/haznedar"
else
	if [ "$VERSION" = latest ]; then
		BASE=https://github.com/$REPO/releases/latest/download
	else
		BASE=https://github.com/$REPO/releases/download/$VERSION
	fi
	fetch() {
		if command -v curl >/dev/null 2>&1; then curl -fsSL --proto '=https' --tlsv1.2 -o "$2" "$1"
		elif command -v wget >/dev/null 2>&1; then wget -q -O "$2" "$1"
		else die "neither curl nor wget is installed"
		fi
	}
	say "Downloading Haznedar ($VERSION, $ARCH$LIBC) …"
	fetch "$BASE/haznedar-linux-$ARCH$LIBC" "$TMP/haznedar" || die "download failed: $BASE/haznedar-linux-$ARCH$LIBC"
	fetch "$BASE/SHA256SUMS" "$TMP/SHA256SUMS" || die "download failed: $BASE/SHA256SUMS"
	want=$(grep " haznedar-linux-$ARCH$LIBC\$" "$TMP/SHA256SUMS" | cut -d' ' -f1)
	got=$(sha256sum "$TMP/haznedar" | cut -d' ' -f1)
	[ -n "$want" ] && [ "$want" = "$got" ] || die "the download does not match its SHA-256 sum; nothing was installed"
	say "  ✓ checksum verified"
fi

chmod 0755 "$TMP/haznedar"
"$TMP/haznedar" version >/dev/null || die "the program does not run on this system"
# haznedar install copies itself to /usr/local/bin and records everything it changes.
"$TMP/haznedar" install
