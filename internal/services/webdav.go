package services

import (
	"context"
	"encoding/json"
	"fmt"
	"os"

	"github.com/onurbaydas/haznedar/internal/engine"
	"github.com/onurbaydas/haznedar/internal/platform"
	"github.com/onurbaydas/haznedar/internal/webdav"
)

// WebDAV serves chosen shares over HTTPS WebDAV (Windows "Map network drive", macOS Finder
// "Connect to Server", Linux file managers, phones), each user with the share's permissions.
type WebDAV struct {
	Shares []string `json:"shares"`
	Port   int      `json:"port,omitempty"` // default 8422
}

// WebDAVUnit is the service's systemd unit.
const WebDAVUnit = "haznedar-webdav.service"

func init() {
	register(Def{ID: "webdav", Title: "WebDAV",
		Default: func() any { return &WebDAV{Shares: []string{}, Port: 8422} },
		Check: func(env Env, s any) error {
			w := s.(*WebDAV)
			if w.Port == 0 {
				w.Port = 8422
			}
			if w.Port < 1 || w.Port > 65535 || w.Port == 8421 {
				return fmt.Errorf("choose another port")
			}
			if len(w.Shares) == 0 {
				return fmt.Errorf("choose at least one share")
			}
			for _, n := range w.Shares {
				if _, ok := shareByName(env, n); !ok {
					return fmt.Errorf("there is no share %s", n)
				}
			}
			if env.Host.Init != "systemd" {
				return fmt.Errorf("WebDAV runs as a systemd service; this system uses %s", env.Host.Init)
			}
			return nil
		},
		Plan: webdavPlan,
	})
}

// WebDAVConfig is the service's configuration for the chosen shares.
func WebDAVConfig(env Env, w *WebDAV) webdav.Config {
	c := webdav.Config{Listen: fmt.Sprintf(":%d", w.Port)}
	for _, n := range w.Shares {
		if s, ok := shareByName(env, n); ok {
			c.Shares = append(c.Shares, webdav.Share{Name: s.Name, Path: s.Path, Users: s.Users, Groups: s.Groups})
		}
	}
	return c
}

func webdavUnit(binary string) string {
	return `# Written by Haznedar; removed when WebDAV is turned off.
[Unit]
Description=Haznedar WebDAV
Documentation=https://github.com/onurbaydas/haznedar
After=network-online.target haznedar.service
Wants=network-online.target

[Service]
Type=notify
NotifyAccess=main
ExecStart=` + binary + ` webdav
Restart=on-failure
RestartSec=3

[Install]
WantedBy=multi-user.target
`
}

func webdavPlan(env Env, s any) engine.Plan {
	w := s.(*WebDAV)
	p := newPlan("Set up WebDAV", Owner("webdav"))
	p.add("Check the service manager", "WebDAV runs as a systemd service", requireSystemd("WebDAV"))
	p.add("Write the WebDAV configuration", "shares and port in Haznedar's state; the service unit "+WebDAVUnit, func(ctx context.Context, tx *engine.Tx) error {
		b, _ := json.MarshalIndent(WebDAVConfig(env, w), "", "  ")
		if err := os.WriteFile(tx.Path(webdav.ConfigFile(env.StateDir)), b, 0o600); err != nil {
			return err
		}
		return tx.WriteFile("/etc/systemd/system/"+WebDAVUnit, []byte(webdavUnit(env.Binary)), engine.FileOpts{Unit: true})
	})
	p.add("Start WebDAV", fmt.Sprintf("%s; port %d/tcp", WebDAVUnit, w.Port), func(ctx context.Context, tx *engine.Tx) error {
		if err := tx.EnableService(ctx, WebDAVUnit, true); err != nil {
			return err
		}
		if err := tx.Host().Services.Restart(ctx, WebDAVUnit); err != nil {
			return err
		}
		return tx.NeedPorts(ctx, platform.Port(fmt.Sprintf("%d/tcp", w.Port)))
	})
	return p.Plan
}

// requireSystemd refuses, before anything changes, a service that Haznedar runs as a systemd
// unit of its own, where OpenRC runs the system (Alpine): it has no OpenRC script yet.
func requireSystemd(what string) func(context.Context, *engine.Tx) error {
	return func(_ context.Context, tx *engine.Tx) error {
		if tx.Host().Init == "openrc" {
			return fmt.Errorf("%s is not available with OpenRC yet: Haznedar runs it as a systemd service", what)
		}
		return nil
	}
}
