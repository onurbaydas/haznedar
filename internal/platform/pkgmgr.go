package platform

import (
	"context"
	"fmt"
	"sort"
	"strings"

	"github.com/onurbaydas/haznedar/internal/sysrun"
)

// PkgManager installs and removes distribution packages.
type PkgManager interface {
	Name() string
	// InstalledSet lists every installed package name. Haznedar compares it before and after an
	// install to learn which dependencies came in with a package, so uninstall removes exactly
	// those and nothing the user had before.
	InstalledSet(ctx context.Context) (map[string]bool, error)
	Install(ctx context.Context, names []string) error
	// CanRemove fails when removing names would break or take away a package that is not in
	// names (something the user installed later depends on them).
	CanRemove(ctx context.Context, names []string) error
	Remove(ctx context.Context, names []string) error
}

// NewPkgManager returns the package manager for family f.
func NewPkgManager(f Family, r sysrun.Runner) (PkgManager, error) {
	switch f {
	case Debian:
		return &apt{r}, nil
	case RHEL, Fedora:
		return &dnf{r: r}, nil
	case SUSE:
		return &zypper{r}, nil
	case Arch:
		return &pacman{r}, nil
	case Alpine:
		return &apk{r}, nil
	}
	return nil, fmt.Errorf("no supported package manager on this system (family %s)", f)
}

func lines(s string) []string {
	var out []string
	for _, l := range strings.Split(s, "\n") {
		if l = strings.TrimSpace(l); l != "" {
			out = append(out, l)
		}
	}
	return out
}

// Diff returns the names in after that are not in before, sorted.
func Diff(before, after map[string]bool) []string {
	var out []string
	for n := range after {
		if !before[n] {
			out = append(out, n)
		}
	}
	sort.Strings(out)
	return out
}

// --- apt (Debian family) --------------------------------------------------------------------

type apt struct{ r sysrun.Runner }

func (*apt) Name() string { return "apt" }

func (a *apt) InstalledSet(ctx context.Context) (map[string]bool, error) {
	out, err := sysrun.Run(ctx, a.r, "dpkg-query", "-W", "-f=${Package}\t${db:Status-Abbrev}\n")
	if err != nil {
		return nil, err
	}
	set := map[string]bool{}
	for _, l := range lines(out) {
		name, st, _ := strings.Cut(l, "\t")
		if strings.HasPrefix(st, "ii") || strings.HasPrefix(st, "hi") {
			set[name] = true
		}
	}
	return set, nil
}

func (a *apt) Install(ctx context.Context, names []string) error {
	// The package lists may be stale on a fresh cloud image; one refresh, then the install.
	if _, err := sysrun.Run(ctx, a.r, "apt-get", "update", "-q"); err != nil {
		return err
	}
	args := append([]string{"apt-get", "install", "-y", "-q",
		"-o", "Dpkg::Options::=--force-confdef", "-o", "Dpkg::Options::=--force-confold"}, names...)
	_, err := sysrun.Run(ctx, a.r, args...)
	return err
}

func (a *apt) CanRemove(ctx context.Context, names []string) error {
	// apt-get -s prints "Remv <pkg>" for everything a removal would take away.
	out, err := sysrun.Run(ctx, a.r, append([]string{"apt-get", "-s", "-q", "purge"}, names...)...)
	if err != nil {
		return err
	}
	return extraRemovals(out, "Remv ", names)
}

func extraRemovals(out, prefix string, names []string) error {
	want := map[string]bool{}
	for _, n := range names {
		want[n] = true
	}
	var extra []string
	for _, l := range lines(out) {
		if !strings.HasPrefix(l, prefix) {
			continue
		}
		f := strings.Fields(strings.TrimPrefix(l, prefix))
		if len(f) > 0 {
			n, _, _ := strings.Cut(f[0], ":") // apt prints pkg:arch for multi-arch packages
			if !want[n] && !want[f[0]] {
				extra = append(extra, n)
			}
		}
	}
	if len(extra) > 0 {
		return fmt.Errorf("removing them would also remove %s, which you installed after Haznedar; they are kept", strings.Join(extra, ", "))
	}
	return nil
}

func (a *apt) Remove(ctx context.Context, names []string) error {
	_, err := sysrun.Run(ctx, a.r, append([]string{"apt-get", "purge", "-y", "-q"}, names...)...)
	return err
}

// --- dnf (Fedora, RHEL family) ---------------------------------------------------------------

type dnf struct{ r sysrun.Runner }

func (*dnf) Name() string { return "dnf" }

// rpmSet lists installed rpm names. Imported repository signing keys all have the name
// gpg-pubkey, so they are listed as gpg-pubkey-<version>-<release> to tell them apart.
func rpmSet(ctx context.Context, r sysrun.Runner) (map[string]bool, error) {
	out, err := sysrun.Run(ctx, r, "rpm", "-qa", "--qf", "%{NAME}|%{VERSION}-%{RELEASE}\n")
	if err != nil {
		return nil, err
	}
	set := map[string]bool{}
	for _, l := range lines(out) {
		name, vr, _ := strings.Cut(l, "|")
		if name == "gpg-pubkey" {
			name += "-" + vr
		}
		set[name] = true
	}
	return set, nil
}

// splitKeys separates imported signing keys (removed with rpm -e) from packages.
func splitKeys(names []string) (pkgs, keys []string) {
	for _, n := range names {
		if strings.HasPrefix(n, "gpg-pubkey-") {
			keys = append(keys, n)
		} else {
			pkgs = append(pkgs, n)
		}
	}
	return
}

func rpmRemove(ctx context.Context, r sysrun.Runner, names []string, remove func([]string) error) error {
	pkgs, keys := splitKeys(names)
	if len(pkgs) > 0 {
		if err := remove(pkgs); err != nil {
			return err
		}
	}
	for _, k := range keys {
		if _, err := sysrun.Run(ctx, r, "rpm", "-e", k); err != nil {
			return err
		}
	}
	return nil
}

// rpmCanRemove asks rpm itself: "rpm -e --test" fails when another installed package needs one of them.
func rpmCanRemove(ctx context.Context, r sysrun.Runner, names []string) error {
	names, _ = splitKeys(names)
	if len(names) == 0 {
		return nil
	}
	_, err := sysrun.Run(ctx, r, append([]string{"rpm", "-e", "--test"}, names...)...)
	if err != nil {
		return fmt.Errorf("other packages now depend on them, so they are kept: %w", err)
	}
	return nil
}

func (d *dnf) InstalledSet(ctx context.Context) (map[string]bool, error) { return rpmSet(ctx, d.r) }

func (d *dnf) Install(ctx context.Context, names []string) error {
	_, err := sysrun.Run(ctx, d.r, append([]string{"dnf", "-y", "-q", "install"}, names...)...)
	return err
}

func (d *dnf) CanRemove(ctx context.Context, names []string) error {
	return rpmCanRemove(ctx, d.r, names)
}

func (d *dnf) Remove(ctx context.Context, names []string) error {
	// noautoremove: the exact dependency set is already in names (recorded at install time).
	return rpmRemove(ctx, d.r, names, func(p []string) error {
		_, err := sysrun.Run(ctx, d.r, append([]string{"dnf", "-y", "-q", "remove", "--noautoremove"}, p...)...)
		return err
	})
}

// --- zypper (SUSE) ---------------------------------------------------------------------------

type zypper struct{ r sysrun.Runner }

func (*zypper) Name() string { return "zypper" }

func (z *zypper) InstalledSet(ctx context.Context) (map[string]bool, error) { return rpmSet(ctx, z.r) }

func (z *zypper) Install(ctx context.Context, names []string) error {
	_, err := sysrun.Run(ctx, z.r, append([]string{"zypper", "--non-interactive", "--gpg-auto-import-keys", "install", "--no-recommends"}, names...)...)
	return err
}

func (z *zypper) CanRemove(ctx context.Context, names []string) error {
	return rpmCanRemove(ctx, z.r, names)
}

func (z *zypper) Remove(ctx context.Context, names []string) error {
	return rpmRemove(ctx, z.r, names, func(p []string) error {
		_, err := sysrun.Run(ctx, z.r, append([]string{"zypper", "--non-interactive", "remove", "--no-clean-deps"}, p...)...)
		return err
	})
}

// --- pacman (Arch) ---------------------------------------------------------------------------

type pacman struct{ r sysrun.Runner }

func (*pacman) Name() string { return "pacman" }

func (p *pacman) InstalledSet(ctx context.Context) (map[string]bool, error) {
	out, err := sysrun.Run(ctx, p.r, "pacman", "-Qq")
	if err != nil {
		return nil, err
	}
	set := map[string]bool{}
	for _, l := range lines(out) {
		set[l] = true
	}
	return set, nil
}

func (p *pacman) Install(ctx context.Context, names []string) error {
	// Arch supports only full upgrades (-Syu), and a full upgrade replaces the kernel under
	// the running system: storage modules then fail to load until a reboot. That is not a
	// change Haznedar makes on its own, so it installs from the current package database
	// (no -y) and asks the admin to upgrade when the database is too old.
	_, err := sysrun.Run(ctx, p.r, append([]string{"pacman", "-S", "--noconfirm", "--needed"}, names...)...)
	if err != nil {
		return fmt.Errorf("pacman could not install %s from the current package database (%v). Bring the system up to date first (pacman -Syu, then restart if the kernel changed) and try again", strings.Join(names, " "), err)
	}
	return nil
}

func (p *pacman) CanRemove(ctx context.Context, names []string) error {
	// -Rp prints what would be removed; without -c it refuses when something else needs them.
	_, err := sysrun.Run(ctx, p.r, append([]string{"pacman", "-R", "--print"}, names...)...)
	if err != nil {
		return fmt.Errorf("other packages now depend on them, so they are kept: %w", err)
	}
	return nil
}

func (p *pacman) Remove(ctx context.Context, names []string) error {
	_, err := sysrun.Run(ctx, p.r, append([]string{"pacman", "-Rn", "--noconfirm"}, names...)...)
	return err
}

// --- apk (Alpine) ----------------------------------------------------------------------------

type apk struct{ r sysrun.Runner }

func (*apk) Name() string { return "apk" }

func (a *apk) InstalledSet(ctx context.Context) (map[string]bool, error) {
	// /etc/apk/world is what the admin asked for; dependencies are resolved from it, so it
	// is the set that matters for a clean removal.
	out, err := sysrun.Run(ctx, a.r, "cat", "/etc/apk/world")
	if err != nil {
		return nil, err
	}
	set := map[string]bool{}
	for _, l := range strings.Fields(out) {
		set[l] = true
	}
	return set, nil
}

func (a *apk) Install(ctx context.Context, names []string) error {
	_, err := sysrun.Run(ctx, a.r, append([]string{"apk", "add", "--no-progress"}, names...)...)
	return err
}

func (a *apk) CanRemove(context.Context, []string) error { return nil } // apk keeps what others need

func (a *apk) Remove(ctx context.Context, names []string) error {
	_, err := sysrun.Run(ctx, a.r, append([]string{"apk", "del", "--no-progress"}, names...)...)
	return err
}
