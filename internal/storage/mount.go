package storage

import (
	"fmt"
	"strings"

	"github.com/onurbaydas/haznedar/internal/platform"
)

// UnitName is systemd's unit name for a mount point (what `systemd-escape --path --suffix=mount`
// prints): "/srv/haznedar/my-pool" -> "srv-haznedar-my\x2dpool.mount".
func UnitName(path, suffix string) string {
	p := strings.Trim(path, "/")
	if p == "" {
		return "-." + suffix
	}
	var b strings.Builder
	for i := 0; i < len(p); i++ {
		c := p[i]
		switch {
		case c == '/':
			b.WriteByte('-')
		case (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == ':' || c == '_' || (c == '.' && i > 0):
			b.WriteByte(c)
		default:
			fmt.Fprintf(&b, `\x%02x`, c)
		}
	}
	return b.String() + "." + suffix
}

// MountUnit returns the text of a systemd mount unit. nofail keeps a missing disk from
// stopping the boot; the pool then shows as unavailable in Haznedar instead.
func MountUnit(title, what, where, fstype, options string, requires []string) string {
	var req string
	for _, r := range requires {
		req += "Requires=" + r + "\nAfter=" + r + "\n"
	}
	if options == "" {
		options = "defaults"
	}
	return fmt.Sprintf(`# Written by Haznedar. Edit it through Haznedar: changes made here are kept in a .haznedar-save
# copy when Haznedar is removed, but Haznedar may rewrite this file.
[Unit]
Description=%s
Documentation=https://github.com/onurbaydas/haznedar
%s
[Mount]
What=%s
Where=%s
Type=%s
Options=%s,nofail

[Install]
WantedBy=multi-user.target
`, title, req, what, where, fstype, options)
}

// OpenRCMountName is the OpenRC service that mounts pool name (OpenRC has no mount units).
func OpenRCMountName(pool string) string { return "haznedar-pool-" + pool }

// MountService is the service that mounts p: its systemd mount unit, or its OpenRC script.
func MountService(h *platform.Host, p Pool) string {
	if h.Init == "openrc" {
		return OpenRCMountName(p.Name)
	}
	return UnitName(p.Mountpoint, "mount")
}

// OpenRCMountScript returns an OpenRC service that mounts a pool, Haznedar's counterpart of
// its systemd mount unit where systemd is not used (Alpine): what is a /dev path or UUID=….
// prepare runs first and makes the device appear (assemble the RAID array, scan for Btrfs
// devices, activate the volume group): udev does that on systemd systems, mdev does not, and
// the system's own services for it (mdadm-raid …) would stop every array when taken away
// again. A missing device fails only this service, so the boot goes on (like nofail); the pool
// then shows as unavailable.
func OpenRCMountScript(title, what, where, fstype, options string, prepare []string) string {
	if options == "" {
		options = "defaults"
	}
	dev := shQuote(what)
	if uuid, ok := strings.CutPrefix(what, "UUID="); ok {
		dev = `"$(blkid -U ` + shQuote(uuid) + `)"`
	}
	prep := ""
	for _, c := range prepare {
		prep += "\t" + c + " >/dev/null 2>&1\n"
	}
	start := prep + fmt.Sprintf("\tdev=%s\n\t[ -n \"$dev\" ] && mount -t %s -o %s \"$dev\" %s\n", dev, shQuote(fstype), shQuote(options), shQuote(where))
	stop := "\tumount " + shQuote(where) + "\n"
	verb := "Mounting "
	if where == "" {
		// Nothing to mount (a volume group for iSCSI volumes): the last preparing command
		// (vgchange) decides. Stopping leaves it active, as udev-activated ones are.
		start, stop, verb = prep, "\ttrue\n", "Activating "
	}
	return fmt.Sprintf(`#!/sbin/openrc-run
# Written by Haznedar; removed when the pool is removed or Haznedar is uninstalled.
description=%s

depend() {
	need localmount
	after modules
	before samba nfs haznedar haznedar-webdav haznedar-s3 vsftpd minidlna targetcli
}

start() {
	ebegin %s
%s	eend $?
}

stop() {
	ebegin %s
%s	eend $?
}
`, shQuote(title), shQuote(verb+title), start, shQuote("Stopping "+title), stop)
}

func shQuote(s string) string { return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'" }
