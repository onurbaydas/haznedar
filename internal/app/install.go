package app

import (
	"context"
	"os"

	"github.com/onurbaydas/haznedar/internal/engine"
	"github.com/onurbaydas/haznedar/internal/platform"
)

// Where Haznedar installs itself. /usr/local is the administrator's own tree on every
// distribution: no package manager writes there, so the program never conflicts with one.
const (
	BinaryPath  = "/usr/local/bin/haznedar"
	ServiceName = "haznedar"
	CoreOwner   = "core"
	WebPort     = platform.Port("8421/tcp")
)

// Installed reports whether Haznedar's own service has been set up by "haznedar install".
func (a *App) Installed() bool {
	return len(a.Engine.Ledger.Records(func(r engine.Record) bool { return r.Owner == CoreOwner })) > 0
}

// InstallPlan sets Haznedar up as a service: the program, its PAM service, its unit, and
// the firewall port of the web interface. Every change goes into the ledger under "core",
// so "haznedar uninstall" takes all of it away again. Run again with a newer program, the
// plan only replaces what changed (an upgrade).
func (a *App) InstallPlan(binary []byte) engine.Plan {
	h := a.Host
	p := engine.Plan{Title: "Install Haznedar " + Version, Owner: CoreOwner}
	add := func(title, detail string, do func(ctx context.Context, tx *engine.Tx) error) {
		p.Steps = append(p.Steps, engine.Step{Title: title, Detail: detail, Do: do})
	}
	if _, ok := platform.Spec(platform.PkgSmart, h.OS.Family); ok && h.Pkgs != nil {
		add("Install the disk health tools", "smartmontools (smartctl)", func(ctx context.Context, tx *engine.Tx) error {
			return tx.NeedPackages(ctx, platform.PkgSmart)
		})
	}
	add("Install the program", BinaryPath, func(ctx context.Context, tx *engine.Tx) error {
		return tx.WriteFile(BinaryPath, binary, engine.FileOpts{Mode: 0o755})
	})
	add("Let this system's accounts sign in", "/etc/pam.d/haznedar, using the system's own password rules", func(ctx context.Context, tx *engine.Tx) error {
		return tx.WriteFile("/etc/pam.d/haznedar", []byte(pamConfig(tx.Path)), engine.FileOpts{})
	})
	if h.Init == "openrc" {
		add("Register the service", "/etc/init.d/haznedar, added to the default runlevel", func(ctx context.Context, tx *engine.Tx) error {
			if err := tx.WriteFile("/etc/init.d/haznedar", []byte(openrcScript), engine.FileOpts{Mode: 0o755}); err != nil {
				return err
			}
			return tx.EnableService(ctx, ServiceName, false)
		})
	} else {
		add("Register the service", "/etc/systemd/system/haznedar.service, enabled at boot", func(ctx context.Context, tx *engine.Tx) error {
			if err := tx.WriteFile("/etc/systemd/system/haznedar.service", []byte(systemdUnit), engine.FileOpts{Unit: true}); err != nil {
				return err
			}
			return tx.EnableService(ctx, ServiceName, false)
		})
	}
	add("Open the web interface port", "port "+string(WebPort)+" in the firewall, when one is active", func(ctx context.Context, tx *engine.Tx) error {
		return tx.NeedPorts(ctx, WebPort)
	})
	return p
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

const systemdUnit = `# Written by haznedar install, removed by haznedar uninstall.
[Unit]
Description=Haznedar storage manager
Documentation=https://github.com/onurbaydas/haznedar
Wants=network-online.target
After=network-online.target local-fs.target

[Service]
Type=notify
NotifyAccess=main
ExecStart=` + BinaryPath + ` serve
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

const openrcScript = `#!/sbin/openrc-run
# Written by haznedar install, removed by haznedar uninstall.
name="haznedar"
description="Haznedar storage manager"
command="` + BinaryPath + `"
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
