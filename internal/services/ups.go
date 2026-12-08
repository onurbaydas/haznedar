package services

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"io/fs"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/onurbaydas/haznedar/internal/engine"
	"github.com/onurbaydas/haznedar/internal/platform"
	"github.com/onurbaydas/haznedar/internal/sysrun"
)

// UPS watches an uninterruptible power supply with Network UPS Tools and shuts the server down
// cleanly before the battery runs out.
type UPS struct {
	// Mode: "local" (the UPS is connected to this server: USB or serial) or "client" (another
	// server with NUT watches it and tells this one when to shut down).
	Mode string `json:"mode"`
	// Local: the NUT driver (usbhid-ups for nearly every USB UPS; blazer_usb, nutdrv_qx …) and
	// its port ("auto" for USB).
	Driver string `json:"driver,omitempty"`
	Port   string `json:"port,omitempty"`
	// ShutdownPercent: shut down when the battery falls to this charge (the driver then decides
	// "low battery" itself: NUT's ignorelb). 0 = the UPS's own low-battery signal decides.
	ShutdownPercent int `json:"shutdownPercent,omitempty"`
	// Serve lets other servers on the network watch this UPS (port 3493) with ClientPassword.
	Serve bool `json:"serve,omitempty"`
	// Client: the NUT server, its UPS name and a monitoring account there.
	Server     string `json:"server,omitempty"`
	ServerUPS  string `json:"serverUps,omitempty"`
	ServerUser string `json:"serverUser,omitempty"`
	ServerPass string `json:"serverPass,omitempty"`
	// ClientPassword is the password of the "secondary" account other servers use (Serve).
	ClientPassword string `json:"clientPassword,omitempty"`
	// monitorPassword is the local monitoring account's (generated, kept with the settings).
	MonitorPassword string `json:"monitorPassword,omitempty"`
}

var upsWordRE = regexp.MustCompile(`^[A-Za-z0-9_.:/@-]{1,128}$`)

func init() {
	register(Def{ID: "ups", Title: "UPS", Pkgs: []platform.Pkg{platform.PkgNUT},
		Default: func() any { return &UPS{Mode: "local", Driver: "usbhid-ups", Port: "auto"} },
		Check:   checkUPS,
		Plan:    upsPlan,
		Status: func(ctx context.Context, env Env, s any) any {
			u := s.(*UPS)
			name := "ups@localhost"
			if u.Mode == "client" {
				name = u.ServerUPS + "@" + u.Server
			}
			out, err := sysrun.Run(ctx, env.Host.Runner, "upsc", name)
			if err != nil {
				return map[string]string{"error": "the UPS cannot be read: " + strings.TrimSpace(err.Error())}
			}
			return ParseUpsc(out)
		},
	})
}

func checkUPS(env Env, s any) error {
	u := s.(*UPS)
	for _, w := range []string{u.Driver, u.Port, u.Server, u.ServerUPS, u.ServerUser} {
		if w != "" && !upsWordRE.MatchString(w) {
			return fmt.Errorf("%q contains characters NUT's configuration cannot hold", w)
		}
	}
	for _, pw := range []string{u.ServerPass, u.ClientPassword} {
		if strings.ContainsAny(pw, "\"\\\n\r ") {
			return fmt.Errorf("NUT passwords cannot contain spaces, quotes or backslashes")
		}
	}
	switch u.Mode {
	case "local":
		if u.Driver == "" {
			u.Driver = "usbhid-ups"
		}
		if u.Port == "" {
			u.Port = "auto"
		}
		if u.ShutdownPercent < 0 || u.ShutdownPercent > 90 {
			return fmt.Errorf("shut down at a battery charge between 0 and 90%%")
		}
		if u.Serve && len(u.ClientPassword) < 8 {
			return fmt.Errorf("give other servers a password of at least 8 characters")
		}
	case "client":
		if u.Server == "" || u.ServerUPS == "" || u.ServerUser == "" || u.ServerPass == "" {
			return fmt.Errorf("give the NUT server, its UPS name and the account to use")
		}
	default:
		return fmt.Errorf("the UPS is connected here (local) or watched by another server (client)")
	}
	if u.MonitorPassword == "" {
		b := make([]byte, 12)
		_, _ = rand.Read(b)
		u.MonitorPassword = hex.EncodeToString(b)
	}
	return nil
}

// nutDir is NUT's configuration folder: /etc/nut on Debian, Ubuntu and Arch; /etc/ups on
// Fedora, RHEL and openSUSE (their packages' choice).
func nutDir(f platform.Family) string {
	switch f {
	case platform.RHEL, platform.Fedora, platform.SUSE:
		return "/etc/ups"
	}
	return "/etc/nut"
}

func upsPlan(env Env, s any) engine.Plan {
	u := s.(*UPS)
	fam := env.Host.OS.Family
	dir := nutDir(fam)
	p := newPlan("Set up the UPS", Owner("ups"))
	p.add("Install Network UPS Tools", "nut", func(ctx context.Context, tx *engine.Tx) error {
		return tx.NeedPackages(ctx, platform.PkgNUT)
	})
	p.add("Write the NUT configuration", dir+"/nut.conf, ups.conf, upsd.conf, upsd.users, upsmon.conf", func(ctx context.Context, tx *engine.Tx) error {
		primary := nutPrimaryWord(ctx, tx)
		files := NUTFiles(u, primary)
		for _, name := range []string{"nut.conf", "ups.conf", "upsd.conf", "upsd.users", "upsmon.conf"} {
			var mode fs.FileMode = 0o640 // passwords: root and NUT's group only
			if name == "nut.conf" || name == "ups.conf" {
				mode = 0o644
			}
			if err := tx.WriteFile(dir+"/"+name, []byte(files[name]), engine.FileOpts{Mode: mode}); err != nil {
				return err
			}
			// NUT's daemons run as their own user and read these through its group.
			_, _ = tx.Run(ctx, "chgrp", nutGroup(ctx, tx), dir+"/"+name)
		}
		return nil
	})
	p.add("Start NUT", "the driver, upsd and upsmon", func(ctx context.Context, tx *engine.Tx) error {
		names := []string{}
		if u.Mode == "local" {
			// NUT 2.8 starts one driver unit per UPS (nut-driver@ups via nut-driver-enumerator);
			// older packages have a single nut-driver unit.
			for _, d := range []string{"nut-driver-enumerator.service", "nut-driver.target", "nut-driver.service"} {
				if st, _ := tx.Host().Services.State(ctx, d); st.Exists {
					names = append(names, d)
					if d == "nut-driver-enumerator.service" {
						break
					}
				}
			}
			names = append(names, platform.ServiceName(platform.SvcNUT, fam))
		}
		names = append(names, platform.ServiceName(platform.SvcNUTMon, fam))
		for _, n := range names {
			if err := tx.NeedService(ctx, n); err != nil {
				return err
			}
			if err := tx.Reload(ctx, n); err != nil {
				return err
			}
		}
		if u.Mode == "local" && u.Serve {
			return tx.NeedPorts(ctx, platform.PortsNUT...)
		}
		return nil
	})
	if u.Mode == "local" {
		p.add("Read the UPS", "upsc ups@localhost", func(ctx context.Context, tx *engine.Tx) error {
			var err error
			for i := 0; i < 15; i++ {
				if _, err = tx.Run(ctx, "upsc", "ups@localhost", "ups.status"); err == nil {
					return nil
				}
				sleep(ctx, 1)
			}
			tx.Note("NUT is set up, but the UPS cannot be read yet (%v). Check the cable and the driver; the Services page shows its state.", err)
			return nil
		})
	}
	return p.Plan
}

func sleep(ctx context.Context, sec int) {
	select {
	case <-ctx.Done():
	case <-time.After(time.Duration(sec) * time.Second):
	}
}

func nutGroup(ctx context.Context, tx *engine.Tx) string {
	for _, g := range []string{"nut", "ups"} {
		if _, err := tx.Run(ctx, "getent", "group", g); err == nil {
			return g
		}
	}
	return "root"
}

// nutPrimaryWord: NUT 2.8 calls the monitoring roles primary/secondary; 2.7 master/slave.
func nutPrimaryWord(ctx context.Context, tx *engine.Tx) string {
	for _, bin := range []string{"upsmon", "/usr/sbin/upsmon", "/sbin/upsmon", "/usr/lib/nut/upsmon"} {
		out, err := tx.RunCmd(ctx, sysrun.Cmd{Argv: []string{bin, "-V"}})
		if err == nil || out.Stdout+out.Stderr != "" {
			v := out.Stdout + out.Stderr
			if i := strings.Index(v, "2."); i >= 0 {
				minor, _ := strconv.Atoi(strings.SplitN(v[i+2:], ".", 2)[0])
				if minor < 8 {
					return "master"
				}
			}
			return "primary"
		}
	}
	return "primary"
}

// NUTFiles returns NUT's five configuration files for u.
func NUTFiles(u *UPS, primary string) map[string]string {
	head := "# Written by Haznedar; put back as it was when the UPS is turned off in Haznedar.\n"
	f := map[string]string{}
	mode := "standalone"
	if u.Mode == "client" {
		mode = "netclient"
	} else if u.Serve {
		mode = "netserver"
	}
	f["nut.conf"] = head + "MODE=" + mode + "\n"
	if u.Mode == "local" {
		ups := fmt.Sprintf("[ups]\n  driver = %s\n  port = %s\n  desc = \"UPS watched by Haznedar\"\n", u.Driver, u.Port)
		if u.ShutdownPercent > 0 {
			// The driver reports low battery once the charge falls to this value.
			ups += fmt.Sprintf("  override.battery.charge.low = %d\n  ignorelb\n", u.ShutdownPercent)
		}
		f["ups.conf"] = head + "maxretry = 3\n\n" + ups
		listen := "LISTEN 127.0.0.1 3493\nLISTEN ::1 3493\n"
		if u.Serve {
			listen = "LISTEN 0.0.0.0 3493\nLISTEN :: 3493\n"
		}
		f["upsd.conf"] = head + listen
		users := fmt.Sprintf("[haznedar]\n  password = %s\n  upsmon %s\n", u.MonitorPassword, primary)
		if u.Serve {
			sec := "secondary"
			if primary == "master" {
				sec = "slave"
			}
			users += fmt.Sprintf("\n[monuser]\n  password = %s\n  upsmon %s\n", u.ClientPassword, sec)
		}
		f["upsd.users"] = head + users
		f["upsmon.conf"] = head + fmt.Sprintf("MONITOR ups@localhost 1 haznedar %s %s\n", u.MonitorPassword, primary) + upsmonCommon
	} else {
		sec := "secondary"
		if primary == "master" {
			sec = "slave"
		}
		f["ups.conf"] = head
		f["upsd.conf"] = head
		f["upsd.users"] = head
		f["upsmon.conf"] = head + fmt.Sprintf("MONITOR %s@%s 1 %s %s %s\n", u.ServerUPS, u.Server, u.ServerUser, u.ServerPass, sec) + upsmonCommon
	}
	return f
}

const upsmonCommon = `MINSUPPLIES 1
SHUTDOWNCMD "/sbin/shutdown -h +0"
POLLFREQ 5
POLLFREQALERT 5
HOSTSYNC 15
DEADTIME 15
POWERDOWNFLAG /etc/killpower
FINALDELAY 5
`

// ParseUpsc reads "key: value" lines of upsc into the values people care about.
func ParseUpsc(out string) map[string]string {
	all := map[string]string{}
	for _, l := range strings.Split(out, "\n") {
		if k, v, ok := strings.Cut(l, ":"); ok {
			all[strings.TrimSpace(k)] = strings.TrimSpace(v)
		}
	}
	keep := map[string]string{}
	for _, k := range []string{"ups.status", "battery.charge", "battery.runtime", "ups.load", "ups.model", "ups.mfr", "input.voltage", "battery.charge.low", "device.model"} {
		if v, ok := all[k]; ok {
			keep[k] = v
		}
	}
	return keep
}
