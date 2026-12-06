package platform

import (
	"context"
	"os"
	"runtime"
	"strings"

	"github.com/onurbaydas/haznedar/internal/sysrun"
)

// Host is everything Haznedar knows about the system it runs on.
type Host struct {
	OS        OSRelease `json:"os"`
	Kernel    string    `json:"kernel"`
	Arch      string    `json:"arch"`
	Init      string    `json:"init"`
	PkgMgr    string    `json:"packageManager"`
	Firewall  string    `json:"firewall"`
	SELinux   bool      `json:"selinux"`
	AppArmor  bool      `json:"apparmor"`
	Container bool      `json:"container"` // running inside a container: no block devices to manage

	Runner   sysrun.Runner  `json:"-"`
	Pkgs     PkgManager     `json:"-"`
	Services ServiceManager `json:"-"`
	FW       Firewall       `json:"-"`
}

// Detect inspects the running system.
func Detect(ctx context.Context, r sysrun.Runner) *Host {
	h := &Host{OS: ReadOSRelease(), Arch: runtime.GOARCH, Runner: r}
	if b, err := os.ReadFile("/proc/sys/kernel/osrelease"); err == nil {
		h.Kernel = strings.TrimSpace(string(b))
	}
	systemd := false
	if st, err := os.Stat("/run/systemd/system"); err == nil && st.IsDir() {
		systemd = true
	}
	h.Services = NewServiceManager(r, systemd)
	h.Init = h.Services.Name()
	if pm, err := NewPkgManager(h.OS.Family, r); err == nil {
		h.Pkgs = pm
		h.PkgMgr = pm.Name()
	}
	h.FW = DetectFirewall(ctx, r)
	h.Firewall = h.FW.Name()
	if b, err := os.ReadFile("/sys/fs/selinux/enforce"); err == nil {
		h.SELinux = strings.TrimSpace(string(b)) == "1"
	}
	if b, err := os.ReadFile("/sys/module/apparmor/parameters/enabled"); err == nil {
		h.AppArmor = strings.TrimSpace(string(b)) == "Y"
	}
	if _, err := os.Stat("/run/.containerenv"); err == nil {
		h.Container = true
	}
	if _, err := os.Stat("/.dockerenv"); err == nil {
		h.Container = true
	}
	return h
}
