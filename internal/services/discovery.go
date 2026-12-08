package services

import (
	"context"
	"fmt"
	"html"
	"strings"

	"github.com/onurbaydas/haznedar/internal/engine"
	"github.com/onurbaydas/haznedar/internal/platform"
)

// Discovery makes the server show up by itself in file browsers.
type Discovery struct {
	// WSD: Windows' "Network" view (WS-Discovery, wsdd). Windows 10+ no longer browses with
	// NetBIOS, so without it the server is only reached by name or address.
	WSD bool `json:"wsd"`
	// MDNS: macOS Finder, GNOME and KDE (Avahi/Bonjour), including Time Machine shares.
	MDNS bool `json:"mdns"`
}

// AvahiFile is Haznedar's Avahi service file.
const AvahiFile = "/etc/avahi/services/haznedar.service"

func init() {
	register(Def{ID: "discovery", Title: "network discovery",
		Pkgs:    []platform.Pkg{platform.PkgAvahi},
		Default: func() any { return &Discovery{WSD: true, MDNS: true} },
		Check: func(env Env, s any) error {
			d := s.(*Discovery)
			if d.WSD {
				if _, ok := platform.Spec(platform.PkgWsdd, env.Host.OS.Family); !ok {
					sp, _ := platform.Spec(platform.PkgWsdd, env.Host.OS.Family)
					return fmt.Errorf("Windows discovery is not available here: %s", sp.Note)
				}
			}
			return nil
		},
		Plan: discoveryPlan,
		Status: func(ctx context.Context, env Env, s any) any {
			out := map[string]bool{}
			for k, n := range map[string]platform.Svc{"wsd": platform.SvcWsdd, "mdns": platform.SvcAvahi} {
				if name := platform.ServiceName(n, env.Host.OS.Family); name != "" {
					st, _ := env.Host.Services.State(ctx, name)
					if !st.Active && k == "wsd" {
						st, _ = env.Host.Services.State(ctx, "wsdd-server")
					}
					out[k] = st.Active
				}
			}
			return out
		},
	})
}

func discoveryPlan(env Env, s any) engine.Plan {
	d := s.(*Discovery)
	fam := env.Host.OS.Family
	p := newPlan("Set up network discovery", Owner("discovery"))
	wsd, mdns := Owner("discovery")+"/wsd", Owner("discovery")+"/mdns"
	if d.WSD {
		p.add("Show the server in Windows' Network view", "install and start wsdd; ports 3702/udp, 5357/tcp", func(ctx context.Context, tx *engine.Tx) error {
			t := tx.As(wsd)
			pkg, svc := platform.PkgWsdd, platform.ServiceName(platform.SvcWsdd, fam)
			if fam == platform.Debian {
				// Debian and Ubuntu differ by release: from 0.7.1 the service is in wsdd-server,
				// before it is in wsdd, and Debian 13 has neither (removed from testing before
				// the release; tracker.debian.org/pkg/wsdd).
				switch {
				case aptHas(ctx, tx, "wsdd-server"):
					pkg, svc = platform.PkgWsddServer, "wsdd-server"
				case aptHas(ctx, tx, "wsdd"):
				default:
					return fmt.Errorf("wsdd is not packaged for %s; Windows still finds the server by its name or address. Turn Windows discovery off to go on", env.Host.OS.Pretty)
				}
			}
			if err := t.NeedPackages(ctx, pkg); err != nil {
				return err
			}
			if err := t.NeedService(ctx, svc); err != nil {
				return err
			}
			return t.NeedPorts(ctx, platform.PortsWSDD...)
		})
	} else {
		p.add("Stop Windows discovery", "remove wsdd's setup", func(ctx context.Context, tx *engine.Tx) error { return tx.RemoveOwner(ctx, wsd) })
	}
	if d.MDNS {
		p.add("Announce the server to Macs and Linux (mDNS)", "install Avahi; write "+AvahiFile+"; port 5353/udp", func(ctx context.Context, tx *engine.Tx) error {
			t := tx.As(mdns)
			if err := t.NeedPackages(ctx, platform.PkgAvahi); err != nil {
				return err
			}
			if err := t.Mkdir("/etc/avahi/services", 0o755); err != nil {
				return err
			}
			svc := platform.ServiceName(platform.SvcAvahi, fam)
			// Avahi watches its services folder and picks the file up by itself.
			if err := t.WriteFile(AvahiFile, []byte(AvahiServices(env)), engine.FileOpts{Reload: []string{svc}}); err != nil {
				return err
			}
			if err := t.NeedService(ctx, svc); err != nil {
				return err
			}
			return t.NeedPorts(ctx, platform.PortsMDNS...)
		})
	} else {
		p.add("Stop the mDNS announcement", "remove "+AvahiFile, func(ctx context.Context, tx *engine.Tx) error { return tx.RemoveOwner(ctx, mdns) })
	}
	return p.Plan
}

// AvahiServices announces SMB (with a NAS icon in Finder) and every Time Machine share.
func AvahiServices(env Env) string {
	var b strings.Builder
	b.WriteString(`<?xml version="1.0" standalone='no'?>
<!DOCTYPE service-group SYSTEM "avahi-service.dtd">
<!-- Written by Haznedar; removed when network discovery is turned off. -->
<service-group>
  <name replace-wildcards="yes">%h</name>
  <service>
    <type>_smb._tcp</type>
    <port>445</port>
  </service>
  <service>
    <type>_device-info._tcp</type>
    <port>0</port>
    <txt-record>model=RackMac</txt-record>
  </service>
`)
	var tm []string
	for _, s := range env.Shares {
		if s.SMB.Enabled && s.SMB.TimeMachine {
			tm = append(tm, s.Name)
		}
	}
	if len(tm) > 0 {
		// Apple's adisk record: sys=waMa=0,adVF=0x100 and one dkN per Time Machine volume with
		// adVF=0x82 (the flags Samba's own vfs_fruit announcement uses).
		b.WriteString("  <service>\n    <type>_adisk._tcp</type>\n    <port>0</port>\n    <txt-record>sys=waMa=0,adVF=0x100</txt-record>\n")
		for i, n := range tm {
			fmt.Fprintf(&b, "    <txt-record>dk%d=adVN=%s,adVF=0x82</txt-record>\n", i, html.EscapeString(n))
		}
		b.WriteString("  </service>\n")
	}
	b.WriteString("</service-group>\n")
	return b.String()
}

// aptHas says whether apt can install package name.
func aptHas(ctx context.Context, tx *engine.Tx, name string) bool {
	out, err := tx.Run(ctx, "apt-cache", "policy", name)
	return err == nil && strings.Contains(out, "Candidate:") && !strings.Contains(out, "Candidate: (none)")
}
