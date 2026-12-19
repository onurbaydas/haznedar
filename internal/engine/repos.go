package engine

import (
	"context"
	"fmt"
	"os"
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
		if err := t.done(rec); err != nil {
			return err
		}
		if h.OS.Family != platform.RHEL || h.OS.ID == "centos" {
			// CentOS Stream's kernel runs ahead of RHEL's kABI, so the kmods do not install
			// there ("nothing provides kernel(...)", found on Stream 9): it keeps DKMS.
			return nil
		}
		// zfs-release enables the DKMS repository; on the RHEL family the OpenZFS guide switches
		// to the kABI-tracking kmods instead (prebuilt, no compiler, survive kernel updates
		// within the release). The edit is recorded under the repository's owner, so it is put
		// back before zfs-release is removed and rpm leaves no .rpmsave behind.
		const repoFile = "/etc/yum.repos.d/zfs.repo"
		b, err := os.ReadFile(t.Path(repoFile))
		if err != nil {
			return err
		}
		kmod, ok := ZFSRepoKmod(string(b))
		if !ok {
			return fmt.Errorf("%s does not have the zfs and zfs-kmod sections the OpenZFS guide describes", repoFile)
		}
		return t.As("shared:"+key).WriteFile(repoFile, []byte(kmod), FileOpts{})
	})
}

// ZFSRepoKmod turns the zfs.repo of zfs-release into its kmod form: [zfs] disabled, [zfs-kmod]
// enabled. ok is false when either section is missing.
func ZFSRepoKmod(repo string) (string, bool) {
	var out []string
	section := ""
	seen := map[string]bool{}
	for _, line := range strings.Split(repo, "\n") {
		trim := strings.TrimSpace(line)
		if strings.HasPrefix(trim, "[") && strings.HasSuffix(trim, "]") {
			section = trim[1 : len(trim)-1]
		}
		if (section == "zfs" || section == "zfs-kmod") && strings.HasPrefix(strings.ReplaceAll(trim, " ", ""), "enabled=") {
			seen[section] = true
			if section == "zfs" {
				line = "enabled=0"
			} else {
				line = "enabled=1"
			}
		}
		out = append(out, line)
	}
	return strings.Join(out, "\n"), seen["zfs"] && seen["zfs-kmod"]
}
