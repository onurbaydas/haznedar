package storage

import (
	"fmt"
	"strings"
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
