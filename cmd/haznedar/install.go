package main

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"strings"
	"time"

	"github.com/onurbaydas/haznedar/internal/app"
	"github.com/onurbaydas/haznedar/internal/engine"
)

// install sets Haznedar up as a service (or upgrades it), starts it and checks that the web
// interface answers. A first install that does not come up is undone completely.
func install(ctx context.Context, stateDir string) error {
	if os.Geteuid() != 0 {
		return errors.New("run as root (sudo haznedar install)")
	}
	self, err := os.Executable()
	if err != nil {
		return err
	}
	// Installed by a .deb or .rpm: the package manager owns the program, so it is not copied.
	var binary []byte
	if self != app.PackagedPath {
		if binary, err = os.ReadFile(self); err != nil {
			return err
		}
	}
	stopDaemon(ctx)
	lock, err := app.Lock(stateDir)
	if err != nil {
		return err
	}
	a, err := app.Open(ctx, stateDir, logger())
	if err != nil {
		lock.Close()
		return err
	}
	upgrade := a.Installed()
	if upgrade {
		fmt.Println("Haznedar is installed; upgrading it to", app.Version)
	}
	err = jobResult(a.Jobs.Run(a.InstallPlan(binary), "root", nil), nil)
	lock.Close()
	if err != nil {
		return err
	}

	fmt.Println("  … starting the service")
	startErr := a.Host.Services.Start(ctx, app.ServiceName)
	if startErr == nil {
		startErr = waitHealthy(ctx, 90*time.Second)
	}
	if startErr != nil {
		fmt.Fprintln(os.Stderr, "The service did not start:", startErr)
		fmt.Fprintln(os.Stderr, "See: journalctl -u haznedar -n 50 (systemd) or /var/log/haznedar.log (OpenRC)")
		if upgrade {
			return errors.New("the upgrade is in place but the service does not run")
		}
		fmt.Println("Undoing the installation …")
		_ = a.Host.Services.Stop(ctx, app.ServiceName)
		if l, err := app.Lock(stateDir); err == nil {
			res := a.Engine.Apply(ctx, engine.Plan{Title: "Undo the installation", Owner: "remove:" + app.CoreOwner, Steps: []engine.Step{{
				Title: "Undo the installation", Do: func(ctx context.Context, tx *engine.Tx) error { return tx.RemoveOwner(ctx, app.CoreOwner) },
			}}}, nil)
			l.Close()
			if !res.OK {
				return fmt.Errorf("installation failed and could not be undone completely (%s); run haznedar uninstall", res.Error)
			}
		}
		return errors.New("installation failed; nothing was left behind")
	}
	fmt.Println("  ✓ Haznedar is running.")
	fmt.Println()
	fmt.Println("Open the web interface:")
	for _, ip := range addresses() {
		fmt.Printf("    https://%s:8421\n", ip)
	}
	fmt.Println()
	fmt.Println("Sign in with root or an account in one of the groups wheel, sudo, admin or haznedar-admins.")
	fmt.Println("The browser warns about the certificate on the first visit: it is this server's own, made at install.")
	if binary == nil {
		fmt.Println("To remove Haznedar and every change it made (your data stays): remove the haznedar package")
		fmt.Println("(if Haznedar installed packages for features, run sudo haznedar uninstall first).")
	} else {
		fmt.Println("To remove Haznedar and every change it made (your data stays): sudo haznedar uninstall")
	}
	return nil
}

// stopDaemon stops the running service so that this process can take the state lock. It
// reports whether the service was running.
func stopDaemon(ctx context.Context) bool {
	if _, err := os.Stat(SocketPath); err != nil {
		return false // not running
	}
	serviceCtl(ctx, "stop")
	for i := 0; i < 150; i++ {
		if _, err := os.Stat(SocketPath); err != nil {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	return true
}

// serviceCtl starts or stops the service with systemd or OpenRC, whichever the system has.
func serviceCtl(ctx context.Context, action string) {
	for _, argv := range [][]string{{"systemctl", action, app.ServiceName}, {"rc-service", app.ServiceName, action}} {
		if _, err := exec.LookPath(argv[0]); err == nil {
			_ = exec.CommandContext(ctx, argv[0], argv[1:]...).Run()
			return
		}
	}
}

func waitHealthy(ctx context.Context, d time.Duration) error {
	c := &http.Client{Timeout: 3 * time.Second, Transport: &http.Transport{
		// The local daemon's own self-signed certificate; only the address is being checked.
		TLSClientConfig: &tls.Config{InsecureSkipVerify: true}, //nolint:gosec
	}}
	deadline := time.Now().Add(d)
	var last error
	for time.Now().Before(deadline) {
		resp, err := c.Get("https://127.0.0.1:8421/healthz")
		if err == nil {
			resp.Body.Close()
			if resp.StatusCode == 200 {
				return nil
			}
			err = fmt.Errorf("health check answered %s", resp.Status)
		}
		last = err
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(500 * time.Millisecond):
		}
	}
	return fmt.Errorf("the web interface did not answer within %s: %v", d, last)
}

func addresses() []string {
	var out []string
	ifs, _ := net.Interfaces()
	for _, i := range ifs {
		if i.Flags&net.FlagUp == 0 || i.Flags&net.FlagLoopback != 0 || strings.HasPrefix(i.Name, "veth") || strings.HasPrefix(i.Name, "docker") || strings.HasPrefix(i.Name, "virbr") {
			continue
		}
		addrs, _ := i.Addrs()
		for _, a := range addrs {
			if n, ok := a.(*net.IPNet); ok && n.IP.To4() != nil {
				out = append(out, n.IP.String())
			}
		}
	}
	if h, err := os.Hostname(); err == nil {
		out = append(out, h)
	}
	return out
}
