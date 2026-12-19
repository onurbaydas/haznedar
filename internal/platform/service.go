package platform

import (
	"context"
	"fmt"
	"strings"

	"github.com/onurbaydas/haznedar/internal/sysrun"
)

// Svc is a logical service.
type Svc string

const (
	SvcSamba     Svc = "samba"
	SvcNetbios   Svc = "netbios"
	SvcNFS       Svc = "nfs"
	SvcSmartd    Svc = "smartd"
	SvcTarget    Svc = "target"
	SvcVsftpd    Svc = "vsftpd"
	SvcAvahi     Svc = "avahi"
	SvcWsdd      Svc = "wsdd"
	SvcNUT       Svc = "nut-server"
	SvcNUTMon    Svc = "nut-monitor"
	SvcSSSD      Svc = "sssd"
	SvcMiniDLNA  Svc = "minidlna"
	SvcSSH       Svc = "ssh"
	SvcZFSZED    Svc = "zfs-zed"
	SvcMdmonitor Svc = "mdmonitor"
)

var svcTable = map[Svc]map[Family]string{
	SvcSamba:     {Debian: "smbd", RHEL: "smb", Fedora: "smb", SUSE: "smb", Arch: "smb", Alpine: "samba"},
	SvcNetbios:   {Debian: "nmbd", RHEL: "nmb", Fedora: "nmb", SUSE: "nmb", Arch: "nmb"},
	SvcNFS:       {Debian: "nfs-server", RHEL: "nfs-server", Fedora: "nfs-server", SUSE: "nfs-server", Arch: "nfs-server", Alpine: "nfs"},
	SvcSmartd:    {Debian: "smartmontools", RHEL: "smartd", Fedora: "smartd", SUSE: "smartd", Arch: "smartd", Alpine: "smartd"},
	SvcTarget:    {Debian: "rtslib-fb-targetctl", RHEL: "target", Fedora: "target", SUSE: "targetcli", Alpine: "targetcli"},
	SvcVsftpd:    {Debian: "vsftpd", RHEL: "vsftpd", Fedora: "vsftpd", SUSE: "vsftpd", Arch: "vsftpd", Alpine: "vsftpd"},
	SvcAvahi:     {Debian: "avahi-daemon", RHEL: "avahi-daemon", Fedora: "avahi-daemon", SUSE: "avahi-daemon", Arch: "avahi-daemon", Alpine: "avahi-daemon"},
	SvcWsdd:      {Debian: "wsdd", Fedora: "wsdd", SUSE: "wsdd", Arch: "wsdd", Alpine: "wsdd"},
	SvcNUT:       {Debian: "nut-server", RHEL: "nut-server", Fedora: "nut-server", SUSE: "nut-server", Arch: "nut-server", Alpine: "nut-upsd"},
	SvcNUTMon:    {Debian: "nut-monitor", RHEL: "nut-monitor", Fedora: "nut-monitor", SUSE: "nut-monitor", Arch: "nut-monitor", Alpine: "nut-upsmon"},
	SvcSSSD:      {Debian: "sssd", RHEL: "sssd", Fedora: "sssd", SUSE: "sssd", Arch: "sssd"},
	SvcMiniDLNA:  {Debian: "minidlna", RHEL: "minidlna", Fedora: "minidlna", SUSE: "minidlna", Arch: "minidlna", Alpine: "minidlna"},
	SvcSSH:       {Debian: "ssh", RHEL: "sshd", Fedora: "sshd", SUSE: "sshd", Arch: "sshd", Alpine: "sshd"},
	SvcZFSZED:    {Debian: "zfs-zed", RHEL: "zfs-zed", Fedora: "zfs-zed", Alpine: "zfs-zed"},
	SvcMdmonitor: {Debian: "mdmonitor", RHEL: "mdmonitor", Fedora: "mdmonitor", SUSE: "mdmonitor", Arch: "mdmonitor"},
}

// ServiceName is the unit or init script name of s on family f ("" when there is none).
func ServiceName(s Svc, f Family) string { return svcTable[s][f] }

// ServiceState is what Haznedar records before it touches a service, so it can put it back.
type ServiceState struct {
	Exists  bool `json:"exists"`
	Enabled bool `json:"enabled"`
	Active  bool `json:"active"`
}

// ServiceManager starts, stops and enables services.
type ServiceManager interface {
	Name() string
	State(ctx context.Context, name string) (ServiceState, error)
	Enable(ctx context.Context, name string, start bool) error
	Disable(ctx context.Context, name string, stop bool) error
	Restart(ctx context.Context, name string) error
	Reload(ctx context.Context, name string) error // falls back to restart
	Stop(ctx context.Context, name string) error
	Start(ctx context.Context, name string) error
	DaemonReload(ctx context.Context) error
	// StopOrphans stops running units whose unit file no longer exists (a package removal
	// took it away without stopping it, as Debian's mdadm does with mdmonitor).
	StopOrphans(ctx context.Context) error
	// Active lists active services, sockets and mounts, to learn what starting a service pulled
	// in (nfs-server mounts rpc_pipefs).
	Active(ctx context.Context) (map[string]bool, error)
}

// NewServiceManager picks systemd when it is PID 1, OpenRC otherwise.
func NewServiceManager(r sysrun.Runner, systemd bool) ServiceManager {
	if systemd {
		return &systemdMgr{r}
	}
	return &openrc{r}
}

type systemdMgr struct{ r sysrun.Runner }

func (*systemdMgr) Name() string { return "systemd" }

func (s *systemdMgr) State(ctx context.Context, name string) (ServiceState, error) {
	var st ServiceState
	out, _ := sysrun.Run(ctx, s.r, "systemctl", "show", "-p", "LoadState,UnitFileState,ActiveState", "--", name)
	for _, l := range lines(out) {
		k, v, _ := strings.Cut(l, "=")
		switch k {
		case "LoadState":
			st.Exists = v == "loaded"
		case "UnitFileState":
			st.Enabled = v == "enabled" || v == "enabled-runtime" || v == "alias"
		case "ActiveState":
			st.Active = v == "active" || v == "reloading" || v == "activating"
		}
	}
	return st, nil
}

func (s *systemdMgr) Enable(ctx context.Context, name string, start bool) error {
	args := []string{"systemctl", "enable"}
	if start {
		args = append(args, "--now")
	}
	_, err := sysrun.Run(ctx, s.r, append(args, "--", name)...)
	return err
}

func (s *systemdMgr) Disable(ctx context.Context, name string, stop bool) error {
	args := []string{"systemctl", "disable"}
	if stop {
		args = append(args, "--now", stopMode)
	}
	_, err := sysrun.Run(ctx, s.r, append(args, "--", name)...)
	return err
}

func (s *systemdMgr) Restart(ctx context.Context, name string) error {
	_, err := sysrun.Run(ctx, s.r, "systemctl", "restart", "--", name)
	return err
}

func (s *systemdMgr) Reload(ctx context.Context, name string) error {
	_, err := sysrun.Run(ctx, s.r, "systemctl", "reload-or-restart", "--", name)
	return err
}

// stopMode keeps a stop from being canceled by a start that arrives meanwhile: smbd registers
// with Avahi over D-Bus and starts avahi-daemon again while it is being stopped ("Job for
// avahi-daemon.service canceled", AlmaLinux 9).
const stopMode = "--job-mode=replace-irreversibly"

func (s *systemdMgr) Stop(ctx context.Context, name string) error {
	_, err := sysrun.Run(ctx, s.r, "systemctl", "stop", stopMode, "--", name)
	return err
}

func (s *systemdMgr) Start(ctx context.Context, name string) error {
	_, err := sysrun.Run(ctx, s.r, "systemctl", "start", "--", name)
	return err
}

func (s *systemdMgr) DaemonReload(ctx context.Context) error {
	_, err := sysrun.Run(ctx, s.r, "systemctl", "daemon-reload")
	return err
}

func (s *systemdMgr) StopOrphans(ctx context.Context) error {
	_ = s.DaemonReload(ctx)
	out, err := sysrun.Run(ctx, s.r, "systemctl", "list-units", "--all", "--plain", "--no-legend", "--no-pager", "--type=service,timer,socket,path")
	if err != nil {
		return err
	}
	for _, l := range lines(out) {
		f := strings.Fields(l)
		if len(f) >= 3 && f[1] == "not-found" && f[2] == "active" {
			_, _ = sysrun.Run(ctx, s.r, "systemctl", "stop", "--", f[0])
		}
	}
	return nil
}

func (s *systemdMgr) Active(ctx context.Context) (map[string]bool, error) {
	out, err := sysrun.Run(ctx, s.r, "systemctl", "list-units", "--state=active", "--plain", "--no-legend", "--no-pager", "--type=service,socket,mount")
	if err != nil {
		return nil, err
	}
	set := map[string]bool{}
	for _, l := range lines(out) {
		if f := strings.Fields(l); len(f) > 0 {
			set[f[0]] = true
		}
	}
	return set, nil
}

type openrc struct{ r sysrun.Runner }

// rcName is the OpenRC script for a service Haznedar names as a systemd unit when the unit is
// its own (haznedar-webdav.service is /etc/init.d/haznedar-webdav).
func rcName(name string) string { return strings.TrimSuffix(name, ".service") }

func (*openrc) Name() string { return "openrc" }

func (o *openrc) State(ctx context.Context, name string) (ServiceState, error) {
	name = rcName(name)
	var st ServiceState
	if !o.r.LookPath("/etc/init.d/" + name) {
		return st, nil
	}
	st.Exists = true
	out, _ := sysrun.Run(ctx, o.r, "rc-update", "show", "default")
	for _, l := range lines(out) {
		if f := strings.Fields(l); len(f) > 0 && f[0] == name {
			st.Enabled = true
		}
	}
	_, err := sysrun.Run(ctx, o.r, "rc-service", name, "status")
	st.Active = err == nil
	return st, nil
}

func (o *openrc) Enable(ctx context.Context, name string, start bool) error {
	name = rcName(name)
	if _, err := sysrun.Run(ctx, o.r, "rc-update", "add", name, "default"); err != nil {
		return err
	}
	if start {
		return o.Start(ctx, name)
	}
	return nil
}

func (o *openrc) Disable(ctx context.Context, name string, stop bool) error {
	name = rcName(name)
	if stop {
		_ = o.Stop(ctx, name)
	}
	_, err := sysrun.Run(ctx, o.r, "rc-update", "del", name, "default")
	return err
}

func (o *openrc) Restart(ctx context.Context, name string) error {
	name = rcName(name)
	_, err := sysrun.Run(ctx, o.r, "rc-service", name, "restart")
	return err
}

func (o *openrc) Reload(ctx context.Context, name string) error {
	name = rcName(name)
	if _, err := sysrun.Run(ctx, o.r, "rc-service", name, "reload"); err != nil {
		return o.Restart(ctx, name)
	}
	return nil
}

func (o *openrc) Stop(ctx context.Context, name string) error {
	name = rcName(name)
	_, err := sysrun.Run(ctx, o.r, "rc-service", name, "stop")
	return err
}

func (o *openrc) Start(ctx context.Context, name string) error {
	name = rcName(name)
	_, err := sysrun.Run(ctx, o.r, "rc-service", name, "start")
	return err
}

func (*openrc) DaemonReload(context.Context) error { return nil }

func (*openrc) StopOrphans(context.Context) error { return nil }

func (o *openrc) Active(ctx context.Context) (map[string]bool, error) {
	out, err := sysrun.Run(ctx, o.r, "rc-status", "--servicelist")
	if err != nil {
		return nil, err
	}
	set := map[string]bool{}
	for _, l := range lines(out) {
		if f := strings.Fields(l); len(f) >= 3 && f[2] == "started" {
			set[f[0]] = true
		}
	}
	return set, nil
}

// ErrNoService is returned when a feature needs a service the system does not have.
func ErrNoService(s Svc, f Family) error {
	return fmt.Errorf("%s has no %s service on %s systems", s, s, f)
}
