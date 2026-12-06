package engine

import (
	"context"
	"fmt"
	"strings"

	"github.com/onurbaydas/haznedar/internal/platform"
)

// debianContrib adds Debian's contrib component (OpenZFS lives there) in a file of its own, so
// the admin's sources.list or debian.sources is never edited.
func (t *Tx) debianContrib(ctx context.Context, key string) error {
	code := t.e.Host.OS.Codename
	if code == "" {
		return fmt.Errorf("cannot tell the Debian release codename from /etc/os-release")
	}
	src := fmt.Sprintf(`# Added by Haznedar for OpenZFS; removed when nothing needs it any more.
Types: deb
URIs: http://deb.debian.org/debian
Suites: %[1]s %[1]s-updates
Components: contrib
Signed-By: /usr/share/keyrings/debian-archive-keyring.gpg

Types: deb
URIs: http://security.debian.org/debian-security
Suites: %[1]s-security
Components: contrib
Signed-By: /usr/share/keyrings/debian-archive-keyring.gpg
`, code)
	return t.writeFile("/etc/apt/sources.list.d/haznedar-contrib.sources", []byte(src), FileOpts{}, key)
}

// needOpenZFSRepo enables the OpenZFS project's own RPM repository on Fedora and the RHEL family
// (https://openzfs.github.io/openzfs-docs/Getting%20Started/RHEL-based%20distro/). The
// zfs-release package carries the repository file and its signing key; installing it as a
// recorded package means uninstall takes the repository away again.
func (t *Tx) needOpenZFSRepo(ctx context.Context) error {
	h := t.e.Host
	if h.OS.Family != platform.RHEL && h.OS.Family != platform.Fedora {
		return nil
	}
	key := "repo:openzfs"
	return t.need(key, func() error {
		dist, err := t.Run(ctx, "rpm", "--eval", "%{dist}")
		if err != nil {
			return err
		}
		dist = strings.TrimPrefix(strings.TrimSpace(dist), ".")
		// Release package versions as published in the OpenZFS docs (checked 2026-12):
		// EL 8-10 use zfs-release-3-0, Fedora zfs-release-3-2.
		url := fmt.Sprintf("https://zfsonlinux.org/epel/zfs-release-3-0.%s.noarch.rpm", dist)
		if h.OS.Family == platform.Fedora {
			url = fmt.Sprintf("https://zfsonlinux.org/fedora/zfs-release-3-2.%s.noarch.rpm", dist)
		}
		before, err := h.Pkgs.InstalledSet(ctx)
		if err != nil {
			return err
		}
		if before["zfs-release"] {
			return nil
		}
		rec, err := t.record(Record{Kind: KindPkg, Owner: "shared:" + key, Key: key, Title: "add the OpenZFS repository",
			Data: encode(pkgData{Logical: "zfs-release", Before: []string{"zfs-release"}}), Pending: true})
		if err != nil {
			return err
		}
		if _, err := t.Run(ctx, "dnf", "-y", "-q", "install", url); err != nil {
			return fmt.Errorf("could not add the OpenZFS repository from %s: %w", url, err)
		}
		rec.Data = encode(pkgData{Logical: "zfs-release", Names: []string{"zfs-release"}})
		return t.done(rec)
	})
}
