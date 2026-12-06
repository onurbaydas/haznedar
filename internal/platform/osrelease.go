// Package platform knows the differences between the systems Haznedar runs on: which family a
// distribution belongs to, what its package manager, init system and firewall are, and what a
// package or service is called there. Everything distribution-specific lives here, so the
// feature code above it asks for "samba" and never for "smbd" or "samba-common-bin".
package platform

import (
	"bufio"
	"os"
	"strings"
)

// Family groups distributions that share a package manager and naming.
type Family string

const (
	Debian  Family = "debian"  // Debian, Ubuntu, Linux Mint, Pop!_OS, Raspberry Pi OS …
	RHEL    Family = "rhel"    // RHEL, Rocky, AlmaLinux, CentOS Stream, Oracle Linux
	Fedora  Family = "fedora"  // Fedora (separate from RHEL: newer kernels and Btrfs)
	SUSE    Family = "suse"    // openSUSE Leap/Tumbleweed, SLES
	Arch    Family = "arch"    // Arch, Manjaro, EndeavourOS
	Alpine  Family = "alpine"  // Alpine Linux (OpenRC, musl)
	Unknown Family = "unknown" // anything else: read-only features only
)

// OSRelease is the parsed /etc/os-release.
type OSRelease struct {
	ID       string   `json:"id"`
	IDLike   []string `json:"idLike,omitempty"`
	Name     string   `json:"name"`
	Version  string   `json:"version"` // VERSION_ID
	Pretty   string   `json:"pretty"`
	Codename string   `json:"codename,omitempty"`
	Family   Family   `json:"family"`
}

// ReadOSRelease parses the os-release file at path (normally /etc/os-release, falling back to
// /usr/lib/os-release as the specification says).
func ReadOSRelease(paths ...string) OSRelease {
	if len(paths) == 0 {
		paths = []string{"/etc/os-release", "/usr/lib/os-release"}
	}
	for _, p := range paths {
		f, err := os.Open(p)
		if err != nil {
			continue
		}
		defer f.Close()
		kv := map[string]string{}
		sc := bufio.NewScanner(f)
		for sc.Scan() {
			line := strings.TrimSpace(sc.Text())
			if line == "" || strings.HasPrefix(line, "#") {
				continue
			}
			k, v, ok := strings.Cut(line, "=")
			if !ok {
				continue
			}
			kv[k] = unquote(v)
		}
		o := OSRelease{
			ID: strings.ToLower(kv["ID"]), Name: kv["NAME"], Version: kv["VERSION_ID"],
			Pretty: kv["PRETTY_NAME"], Codename: kv["VERSION_CODENAME"],
		}
		if like := strings.TrimSpace(kv["ID_LIKE"]); like != "" {
			o.IDLike = strings.Fields(strings.ToLower(like))
		}
		o.Family = FamilyOf(o.ID, o.IDLike)
		return o
	}
	return OSRelease{ID: "unknown", Family: Unknown}
}

func unquote(v string) string {
	v = strings.TrimSpace(v)
	if len(v) >= 2 && (v[0] == '"' || v[0] == '\'') && v[len(v)-1] == v[0] {
		v = v[1 : len(v)-1]
	}
	return strings.NewReplacer(`\"`, `"`, `\\`, `\`, `\$`, `$`, "\\`", "`").Replace(v)
}

// FamilyOf maps an os-release ID and ID_LIKE list to a family.
func FamilyOf(id string, like []string) Family {
	for _, c := range append([]string{id}, like...) {
		switch c {
		case "fedora":
			if id == "fedora" {
				return Fedora
			}
			// ID_LIKE="rhel centos fedora" (Rocky, Alma): RHEL wins below.
		case "debian", "ubuntu":
			return Debian
		case "rhel", "centos", "rocky", "almalinux", "ol":
			return RHEL
		case "suse", "opensuse", "sles", "opensuse-leap", "opensuse-tumbleweed", "sle_hpc":
			return SUSE
		case "arch", "archlinux", "manjaro", "endeavouros":
			return Arch
		case "alpine":
			return Alpine
		}
	}
	for _, c := range like {
		if c == "fedora" {
			return Fedora
		}
	}
	return Unknown
}
