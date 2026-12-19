#!/bin/sh
# Builds the release binaries in dist/:
#   haznedar-linux-<arch>   PAM-enabled, linked against glibc 2.28 (AlmaLinux 8), so it runs on
#                           every glibc distribution from RHEL 8 / Debian 10 on
#   haznedar-linux-<arch>-musl  for Alpine Linux (musl, no PAM): checks /etc/shadow
#   SHA256SUMS
# Needs podman (or docker) and Node.js for the web interface. The host's Go toolchain is
# mounted into the build container, so the Go version is the one in go.mod on the host.
set -eu
cd "$(dirname "$0")/.."
VERSION=${VERSION:-$(git describe --tags --always --dirty 2>/dev/null || echo dev)}
ARCHES=${ARCHES:-amd64}
ENGINE=$(command -v podman || command -v docker)
GOROOT=$(go env GOROOT)
GOMODCACHE=$(go env GOMODCACHE)
mkdir -p dist "$GOMODCACHE"

(cd web && npm ci --no-audit --no-fund && npm run build)

for arch in $ARCHES; do
	case $arch in amd64) plat=linux/amd64 ;; arm64) plat=linux/arm64 ;; *) echo "unknown arch $arch" >&2; exit 1 ;; esac
	if [ "$arch" != "$(go env GOARCH)" ]; then
		goroot_arch=$HOME/.cache/haznedar-go-$arch
		echo "building $arch needs a Go toolchain for $arch in $goroot_arch (and qemu-user-static)" >&2
		[ -x "$goroot_arch/bin/go" ] || exit 1
		GOROOT=$goroot_arch
	fi
	"$ENGINE" run --rm --platform "$plat" --security-opt label=disable \
		-v "$PWD:/src" -v "$GOROOT:/usr/local/go:ro" -v "$GOMODCACHE:/gomod" \
		-e GOMODCACHE=/gomod -e GOCACHE=/tmp/gocache -e GOFLAGS=-mod=readonly -e GOTOOLCHAIN=local \
		-w /src docker.io/library/almalinux:8 sh -euc "
			# glibc 2.28 declares RTLD_NEXT (used by the PAM binding) only with _GNU_SOURCE.
			dnf -q -y install gcc pam-devel >/dev/null
			CGO_ENABLED=1 CGO_CFLAGS=-D_GNU_SOURCE /usr/local/go/bin/go build -trimpath -tags pam,netgo \
				-ldflags '-s -w -X github.com/onurbaydas/haznedar/internal/app.Version=$VERSION' \
				-o dist/haznedar-linux-$arch ./cmd/haznedar"
	# Alpine Linux and other musl systems: linked against musl, checks passwords against
	# /etc/shadow with musl's crypt(3), as Alpine's own login does (Alpine does not use PAM).
	"$ENGINE" run --rm --platform "$plat" --security-opt label=disable \
		-v "$PWD:/src" -v "$GOROOT:/usr/local/go:ro" -v "$GOMODCACHE:/gomod" \
		-e GOMODCACHE=/gomod -e GOCACHE=/tmp/gocache -e GOFLAGS=-mod=readonly -e GOTOOLCHAIN=local \
		-w /src docker.io/library/alpine:3.25 sh -euc "
			apk add -q --no-progress gcc musl-dev >/dev/null
			CGO_ENABLED=1 /usr/local/go/bin/go build -trimpath -tags shadow,netgo \
				-ldflags '-s -w -X github.com/onurbaydas/haznedar/internal/app.Version=$VERSION' \
				-o dist/haznedar-linux-$arch-musl ./cmd/haznedar"
done
cp scripts/install.sh dist/install.sh
(cd dist && sha256sum haznedar-linux-* install.sh > SHA256SUMS)
echo "built $VERSION:"; ls -l dist
