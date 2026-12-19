package app

import (
	"context"
	"github.com/onurbaydas/haznedar/internal/auth"
	"os"
	"strings"

	"github.com/onurbaydas/haznedar/internal/engine"
	"github.com/onurbaydas/haznedar/internal/platform"
)

// Where Haznedar installs itself. /usr/local is the administrator's own tree on every
// distribution: no package manager writes there, so the program never conflicts with one.
// The .deb and .rpm packages put the program in PackagedPath instead; the package manager
// owns that file and haznedar install only sets up the rest.
const (
	BinaryPath   = "/usr/local/bin/haznedar"
	PackagedPath = "/usr/bin/haznedar"
	ServiceName  = "haznedar"
	CoreOwner    = "core"
	WebPort      = platform.Port("8421/tcp")
)

// Installed reports whether Haznedar's own service has been set up by "haznedar install".
func (a *App) Installed() bool {
	return len(a.Engine.Ledger.Records(func(r engine.Record) bool { return r.Owner == CoreOwner })) > 0
}

// InstallPlan sets Haznedar up as a service: the program, its PAM service, its unit, and
// the firewall port of the web interface. Every change goes into the ledger under "core",
// so "haznedar uninstall" takes all of it away again. Run again with a newer program, the
// plan only replaces what changed (an upgrade).
//
// binary is the program to copy to BinaryPath. It is nil when a package installed the
// program at PackagedPath: then the package manager owns the program, and the disk health
// tools are the package's (weak) dependency, because no package manager can be run while
// one is running the package's scripts. A copy install.sh made earlier is removed.
func (a *App) InstallPlan(binary []byte) engine.Plan {
	h := a.Host
	p := engine.Plan{Title: "Install Haznedar " + Version, Owner: CoreOwner}
	add := func(title, detail string, do func(ctx context.Context, tx *engine.Tx) error) {
		p.Steps = append(p.Steps, engine.Step{Title: title, Detail: detail, Do: do})
	}
	program := BinaryPath
	if binary == nil {
		program = PackagedPath
	}
	if _, ok := platform.SpecFor(platform.PkgSmart, h.OS); ok && h.Pkgs != nil && binary != nil {
		add("Install the disk health tools", "smartmontools (smartctl)", func(ctx context.Context, tx *engine.Tx) error {
			return tx.NeedPackages(ctx, platform.PkgSmart)
		})
	}
	if binary != nil {
		add("Install the program", BinaryPath, func(ctx context.Context, tx *engine.Tx) error {
			return tx.WriteFile(BinaryPath, binary, engine.FileOpts{Mode: 0o755})
		})
	}
	if _, ok := platform.SpecFor(platform.PkgDiskTools, h.OS); ok && h.Pkgs != nil {
		add("Install the disk tools", "util-linux's lsblk, findmnt, wipefs and blkid (busybox's lack options Haznedar needs)", func(ctx context.Context, tx *engine.Tx) error {
			return tx.NeedPackages(ctx, platform.PkgDiskTools)
		})
	}
	if auth.PAMAvailable {
		add("Let this system's accounts sign in", "/etc/pam.d/haznedar, using the system's own password rules", func(ctx context.Context, tx *engine.Tx) error {
			return tx.WriteFile("/etc/pam.d/haznedar", []byte(pamConfig(tx.Path)), engine.FileOpts{})
		})
	}
	if h.Init == "openrc" {
		add("Register the service", "/etc/init.d/haznedar, added to the default runlevel", func(ctx context.Context, tx *engine.Tx) error {
			// OpenRC writes the service's output there; it goes with the service.
			if err := tx.WillCreate("/var/log/haznedar.log"); err != nil {
				return err
			}
			if err := tx.WriteFile("/etc/init.d/haznedar", []byte(openrcScript(program)), engine.FileOpts{Mode: 0o755}); err != nil {
				return err
			}
			return tx.EnableService(ctx, ServiceName, false)
		})
	} else {
		add("Register the service", "/etc/systemd/system/haznedar.service, enabled at boot", func(ctx context.Context, tx *engine.Tx) error {
			if err := tx.WriteFile("/etc/systemd/system/haznedar.service", []byte(systemdUnit(program)), engine.FileOpts{Unit: true}); err != nil {
				return err
			}
			return tx.EnableService(ctx, ServiceName, false)
		})
	}
	add("Open the web interface port", "port "+string(WebPort)+" in the firewall, when one is active", func(ctx context.Context, tx *engine.Tx) error {
		return tx.NeedPorts(ctx, WebPort)
	})
	if _, err := os.Stat(BinaryPath); binary == nil && err == nil {
		add("Remove the copy install.sh installed", BinaryPath+", now that the package provides the program", func(ctx context.Context, tx *engine.Tx) error {
			return tx.UndoFile(ctx, BinaryPath)
		})
	}
	return p
}

// PackageRemovalBlockers lists what keeps the package's removal script from undoing
// Haznedar's changes by itself: packages Haznedar installed (and repositories it enabled)
// can only be removed by apt, dnf or zypper, which cannot run while the package manager is
// removing Haznedar; and features that were set up are better undone knowingly. Empty when
// only the service itself is set up.
func (a *App) PackageRemovalBlockers() []string {
	var out []string
	seen := map[string]bool{}
	for _, r := range a.Engine.Ledger.Records(nil) {
		var why string
		switch {
		case r.Kind == engine.KindPkg:
			why = r.Title
		case r.Owner != CoreOwner && !strings.HasPrefix(r.Owner, "shared:"):
			why = "the settings of " + r.Owner
		}
		if why != "" && !seen[why] {
			seen[why] = true
			out = append(out, why)
		}
	}
	return out
}

// pamConfig uses the stacks the distribution itself gives network services: common-auth on
// Debian, Ubuntu and openSUSE; password-auth on Fedora and RHEL (as sshd does); system-auth
// on Arch. So lockout rules (faillock), SSSD and LDAP apply to Haznedar sign-ins as well.
func pamConfig(path func(string) string) string {
	exists := func(f string) bool { _, err := os.Stat(path("/etc/pam.d/" + f)); return err == nil }
	head := "# Haznedar web interface sign-in. Written by haznedar install, removed by haznedar uninstall.\n"
	switch {
	case exists("common-auth") && exists("common-account"):
		return head + "auth     include common-auth\naccount  include common-account\n"
	case exists("password-auth"):
		return head + "auth     include password-auth\naccount  include password-auth\n"
	default:
		return head + "auth     include system-auth\naccount  include system-auth\n"
	}
}

func systemdUnit(program string) string {
	return `# Written by haznedar install, removed by haznedar uninstall.
[Unit]
Description=Haznedar storage manager
Documentation=https://github.com/onurbaydas/haznedar
Wants=network-online.target
After=network-online.target local-fs.target

[Service]
Type=notify
NotifyAccess=main
ExecStart=` + program + ` serve
Restart=on-failure
RestartSec=3
WatchdogSec=60
# Stop only the daemon first: a command it started (mkfs, zpool) gets time to finish, and an
# interrupted change is rolled back from the ledger on the next start.
KillMode=mixed
TimeoutStopSec=120
# Haznedar manages disks, services, users and the firewall, so it needs root and the whole
# file system; the sandboxing options of systemd would stop it from doing its job.

[Install]
WantedBy=multi-user.target
`
}

func openrcScript(program string) string {
	return `#!/sbin/openrc-run
# Written by haznedar install, removed by haznedar uninstall.
name="haznedar"
description="Haznedar storage manager"
command="` + program + `"
command_args="serve"
command_background=true
pidfile="/run/haznedar.pid"
output_log="/var/log/haznedar.log"
error_log="/var/log/haznedar.log"

depend() {
	need net localmount
	after firewall
}
`
}
