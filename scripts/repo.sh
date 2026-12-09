#!/bin/sh
# Builds the signed package repositories that GitHub Pages serves:
#   <out>/apt/   Debian/Ubuntu repository: pool/ + dists/stable/{InRelease,Release,Release.gpg}
#   <out>/rpm/   rpm-md repository for dnf and zypper: signed packages, repodata/repomd.xml.asc
#   <out>/haznedar.asc, <out>/haznedar.gpg   the public key (armored, and binary for apt)
#   <out>/haznedar.repo, <out>/haznedar.sources   ready-made dnf/zypper and apt configuration
#
#   scripts/repo.sh <dir with .deb and .rpm files> <out> <armored private key file>
#
# Built from scratch every time from the packages given (the release workflow passes every
# release's packages), with each family's own tools in containers: apt-ftparchive in Debian
# 12, rpmsign and createrepo_c in AlmaLinux 8 (so RHEL 8's rpm reads the signatures).
# The public key is also in packaging/haznedar.asc; docs/install.md#package-repository.
set -eu
[ $# -eq 3 ] || { sed -n '2,13p' "$0" | sed 's/^# \{0,1\}//'; exit 2; }
cd "$(dirname "$0")/.."
IN=$1 KEY=$3
OUT=$(mkdir -p "$2" && cd "$2" && pwd)
ENGINE=$(command -v podman || command -v docker)
BASE=${REPO_URL:-https://onurbaydas.github.io/haznedar}

rm -rf "$OUT/apt" "$OUT/rpm"
mkdir -p "$OUT/apt/pool/main" "$OUT/rpm" "$OUT/.repo-work"
cp "$IN"/*.deb "$OUT/apt/pool/main/"
cp "$IN"/*.rpm "$OUT/rpm/"
cp "$KEY" "$OUT/.repo-work/key.asc"
cp packaging/haznedar.asc "$OUT/haznedar.asc"

# Runs a shell script in a container with the key imported into a throwaway keyring.
in_container() { # image script
	"$ENGINE" run --rm --security-opt label=disable -v "$OUT:/out" -w /out "$1" sh -euc "
		export GNUPGHOME=\$(mktemp -d)
		$2"
}
# shellcheck disable=SC2016 # expanded inside the container
import='gpg --batch --quiet --import /out/.repo-work/key.asc
		FPR=$(gpg --batch --with-colons --list-secret-keys | awk -F: "/^fpr/{print \$10; exit}")'

in_container docker.io/library/debian:12 "
		apt-get -qq update && apt-get -qq install -y apt-utils gnupg >/dev/null
		$import
		gpg --batch --yes --dearmor -o /out/haznedar.gpg /out/haznedar.asc
		cd /out/apt
		mkdir -p dists/stable/main/binary-amd64
		apt-ftparchive packages pool/main > dists/stable/main/binary-amd64/Packages
		gzip -9n -k dists/stable/main/binary-amd64/Packages
		apt-ftparchive \
			-o APT::FTPArchive::Release::Origin=Haznedar -o APT::FTPArchive::Release::Label=Haznedar \
			-o APT::FTPArchive::Release::Suite=stable -o APT::FTPArchive::Release::Codename=stable \
			-o APT::FTPArchive::Release::Architectures=amd64 -o APT::FTPArchive::Release::Components=main \
			-o 'APT::FTPArchive::Release::Description=Haznedar packages' \
			release dists/stable > dists/stable/Release.new
		mv dists/stable/Release.new dists/stable/Release
		gpg --batch --yes --digest-algo SHA512 -u \"\$FPR\" --clearsign -o dists/stable/InRelease dists/stable/Release
		gpg --batch --yes --digest-algo SHA512 -u \"\$FPR\" -abs -o dists/stable/Release.gpg dists/stable/Release"

in_container docker.io/library/almalinux:8 "
		dnf -q -y install rpm-sign createrepo_c gnupg2 >/dev/null
		$import
		rpm --import /out/haznedar.asc
		cd /out/rpm
		# Packages signed in an earlier run keep their bytes (a new signature differs each time).
		for f in *.rpm; do
			if [ \"\$(rpm -qp --qf '%{RSAHEADER:pgpsig}%{SIGPGP:pgpsig}' \"\$f\")\" = '(none)(none)' ]; then
				rpmsign --addsign --define \"_gpg_name \$FPR\" --define '_gpg_digest_algo sha256' \"\$f\" >/dev/null
			fi
		done
		rpm -K *.rpm
		createrepo_c -q .
		gpg --batch --yes -u \"\$FPR\" --digest-algo SHA512 --detach-sign --armor repodata/repomd.xml
		cp /out/haznedar.asc repodata/repomd.xml.key"

rm -rf "$OUT/.repo-work"

cat > "$OUT/haznedar.repo" <<EOF
[haznedar]
name=Haznedar
baseurl=$BASE/rpm/
enabled=1
gpgcheck=1
repo_gpgcheck=1
gpgkey=$BASE/haznedar.asc
EOF
cat > "$OUT/haznedar.sources" <<EOF
Types: deb
URIs: $BASE/apt
Suites: stable
Components: main
Signed-By: /etc/apt/keyrings/haznedar.gpg
EOF
echo "repository in $OUT:"; find "$OUT/apt" "$OUT/rpm" -type f | sort
