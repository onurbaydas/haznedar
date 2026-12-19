#!/bin/sh
# Builds dist/haznedar_<version>_<arch>.deb and dist/haznedar-<version>-1.<arch>.rpm from the
# binaries scripts/release.sh made, with each family's own tools: dpkg-deb in a Debian 12
# container, rpmbuild in an AlmaLinux 8 container (its rpm reads on RHEL 8 and later, Fedora
# and openSUSE). What a package owns and what its scripts do: docs/install.md#packages.
set -eu
cd "$(dirname "$0")/.."
VERSION=${VERSION:-$(git describe --tags --always --dirty 2>/dev/null || echo dev)}
ARCHES=${ARCHES:-amd64}
ENGINE=$(command -v podman || command -v docker)
# Package versions may not contain "-": v0.2.2-3-gabc becomes 0.2.2+3+gabc.
PKGVER=$(printf '%s' "${VERSION#v}" | tr -- - +)
case $PKGVER in [0-9]*) ;; *) PKGVER=0.0.0+$PKGVER ;; esac

work=dist/pkg
rm -rf "$work"
mkdir -p "$work"
gzip -9n -c docs/man/haznedar.8 > "$work/haznedar.8.gz"
# Completion scripts do not depend on the architecture: the amd64 binary prints them.
for sh in bash zsh fish; do dist/haznedar-linux-amd64 completion $sh > "$work/haznedar.$sh"; done

for arch in $ARCHES; do
	case $arch in amd64) rpmarch=x86_64 ;; arm64) rpmarch=aarch64 ;; *) echo "unknown arch $arch" >&2; exit 1 ;; esac
	bin=dist/haznedar-linux-$arch
	[ -x "$bin" ] || { echo "$bin is missing: run scripts/release.sh first" >&2; exit 1; }

	# --- .deb ---
	root=$work/deb-$arch
	install -D -m 0755 "$bin" "$root/usr/bin/haznedar"
	install -D -m 0644 "$work/haznedar.8.gz" "$root/usr/share/man/man8/haznedar.8.gz"
	install -D -m 0644 "$work/haznedar.bash" "$root/usr/share/bash-completion/completions/haznedar"
	install -D -m 0644 "$work/haznedar.zsh" "$root/usr/share/zsh/vendor-completions/_haznedar"
	install -D -m 0644 "$work/haznedar.fish" "$root/usr/share/fish/vendor_completions.d/haznedar.fish"
	install -D -m 0644 README.md "$root/usr/share/doc/haznedar/README.md"
	install -D -m 0644 LICENSE "$root/usr/share/doc/haznedar/LICENSE"
	install -D -m 0644 packaging/copyright "$root/usr/share/doc/haznedar/copyright"
	install -d "$root/DEBIAN"
	size=$(du -sk --exclude=DEBIAN "$root" | cut -f1)
	sed -e "s/@VERSION@/$PKGVER/" -e "s/@ARCH@/$arch/" -e "s/@SIZE@/$size/" packaging/control.in > "$root/DEBIAN/control"
	install -m 0755 packaging/postinstall.sh "$root/DEBIAN/postinst"
	install -m 0755 packaging/preremove.sh "$root/DEBIAN/prerm"
	(cd "$root" && find usr -type f -exec md5sum {} + > DEBIAN/md5sums)
	"$ENGINE" run --rm --security-opt label=disable -v "$PWD:/src" -w /src docker.io/library/debian:12 \
		dpkg-deb --root-owner-group -Zxz --build "$root" "dist/haznedar_${PKGVER}_$arch.deb"

	# --- .rpm ---
	src=$work/rpm-$arch
	mkdir -p "$src"
	cp "$bin" "$src/haznedar"
	cp "$work/haznedar.8.gz" "$work/haznedar.bash" "$work/haznedar.zsh" "$work/haznedar.fish" README.md LICENSE "$src/"
	awk -v ver="$PKGVER" '
		/^@POSTINSTALL@$/ { while ((getline l < "packaging/postinstall.sh") > 0) if (l !~ /^#!/) print l; next }
		/^@PREREMOVE@$/   { while ((getline l < "packaging/preremove.sh") > 0) if (l !~ /^#!/) print l; next }
		{ gsub(/@VERSION@/, ver); print }' packaging/haznedar.spec.in > "$src/haznedar.spec"
	"$ENGINE" run --rm --platform "linux/$arch" --security-opt label=disable -v "$PWD:/src" -w /src docker.io/library/almalinux:8 sh -euc "
		dnf -q -y install rpm-build >/dev/null
		rpmbuild --quiet -bb --target $rpmarch \
			--define '_sourcedir /src/$src' --define '_rpmdir /src/$work/rpms' \
			--define '_build_id_links none' $src/haznedar.spec >/dev/null
		cp $work/rpms/$rpmarch/haznedar-$PKGVER-1.$rpmarch.rpm dist/"
done
rm -rf "$work"
echo "packages for $VERSION:"; ls -l dist/*.deb dist/*.rpm
