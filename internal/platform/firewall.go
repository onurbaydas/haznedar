package platform

import (
	"context"
	"fmt"
	"strings"

	"github.com/onurbaydas/haznedar/internal/sysrun"
)

// Port is one firewall opening: "445/tcp" or a range "40000-40100/tcp".
type Port string

// Ports of the protocols Haznedar serves.
var (
	PortsSMB   = []Port{"445/tcp", "139/tcp", "137/udp", "138/udp"}
	PortsNFS   = []Port{"2049/tcp", "111/tcp", "111/udp", "20048/tcp", "20048/udp"}
	PortsISCSI = []Port{"3260/tcp"}
	PortsWSDD  = []Port{"3702/udp", "5357/tcp"}
	PortsMDNS  = []Port{"5353/udp"}
	PortsNUT   = []Port{"3493/tcp"}
	PortsDLNA  = []Port{"8200/tcp", "1900/udp"}
	PortsSSH   = []Port{"22/tcp"}
)

// Firewall opens and closes ports in the host's active firewall.
type Firewall interface {
	Name() string
	// IsOpen reports whether the port is already allowed (Haznedar then records nothing and
	// never closes it later: it was the admin's rule).
	IsOpen(ctx context.Context, p Port) (bool, error)
	Open(ctx context.Context, p Port) error
	Close(ctx context.Context, p Port) error
}

// DetectFirewall returns the running firewall manager, or a no-op when none is active.
func DetectFirewall(ctx context.Context, r sysrun.Runner) Firewall {
	if r.LookPath("firewall-cmd") {
		if out, err := sysrun.Run(ctx, r, "firewall-cmd", "--state"); err == nil && strings.TrimSpace(out) == "running" {
			return &firewalld{r}
		}
	}
	if r.LookPath("ufw") {
		if out, err := sysrun.Run(ctx, r, "ufw", "status"); err == nil && strings.Contains(out, "Status: active") {
			return &ufw{r}
		}
	}
	return none{}
}

type firewalld struct{ r sysrun.Runner }

func (*firewalld) Name() string { return "firewalld" }

func (f *firewalld) IsOpen(ctx context.Context, p Port) (bool, error) {
	_, err := sysrun.Run(ctx, f.r, "firewall-cmd", "--permanent", "--query-port="+string(p))
	if err != nil {
		var ee *sysrun.ExitError
		if asExit(err, &ee) && ee.Code == 1 {
			return false, nil
		}
		return false, err
	}
	return true, nil
}

func (f *firewalld) Open(ctx context.Context, p Port) error {
	if _, err := sysrun.Run(ctx, f.r, "firewall-cmd", "--permanent", "--add-port="+string(p)); err != nil {
		return err
	}
	_, err := sysrun.Run(ctx, f.r, "firewall-cmd", "--add-port="+string(p))
	return err
}

func (f *firewalld) Close(ctx context.Context, p Port) error {
	_, err := sysrun.Run(ctx, f.r, "firewall-cmd", "--permanent", "--remove-port="+string(p))
	_, _ = sysrun.Run(ctx, f.r, "firewall-cmd", "--remove-port="+string(p))
	return err
}

type ufw struct{ r sysrun.Runner }

func (*ufw) Name() string { return "ufw" }

func ufwSpec(p Port) string { return strings.Replace(string(p), "-", ":", 1) }

func (u *ufw) IsOpen(ctx context.Context, p Port) (bool, error) {
	out, err := sysrun.Run(ctx, u.r, "ufw", "show", "added")
	if err != nil {
		return false, err
	}
	return strings.Contains(out, "ufw allow "+ufwSpec(p)+"\n") || strings.HasSuffix(strings.TrimSpace(out), "ufw allow "+ufwSpec(p)), nil
}

func (u *ufw) Open(ctx context.Context, p Port) error {
	_, err := sysrun.Run(ctx, u.r, "ufw", "allow", ufwSpec(p))
	return err
}

func (u *ufw) Close(ctx context.Context, p Port) error {
	_, err := sysrun.Run(ctx, u.r, "ufw", "delete", "allow", ufwSpec(p))
	return err
}

type none struct{}

func (none) Name() string                               { return "none" }
func (none) IsOpen(context.Context, Port) (bool, error) { return true, nil }
func (none) Open(context.Context, Port) error           { return nil }
func (none) Close(context.Context, Port) error          { return nil }

func asExit(err error, target **sysrun.ExitError) bool {
	e, ok := err.(*sysrun.ExitError)
	if ok {
		*target = e
	}
	return ok
}

// Validate rejects malformed port specs before they reach a firewall command line.
func (p Port) Validate() error {
	num, proto, ok := strings.Cut(string(p), "/")
	if !ok || (proto != "tcp" && proto != "udp") {
		return fmt.Errorf("port %q: want NUM/tcp or NUM/udp", p)
	}
	for _, part := range strings.SplitN(num, "-", 2) {
		if part == "" || len(part) > 5 || strings.Trim(part, "0123456789") != "" {
			return fmt.Errorf("port %q: bad number", p)
		}
	}
	return nil
}
