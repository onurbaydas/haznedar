// Package shares turns one description of a shared folder into everything that serves it:
// the folder (a ZFS dataset or Btrfs subvolume when the pool can have one, so it gets its own
// snapshots and quota), its permissions (POSIX ACLs), SMB, NFS, discovery and firewall.
package shares

import (
	"fmt"
	"net"
	"regexp"
	"sort"
	"strings"
	"time"
)

// Access levels.
const (
	ReadWrite = "rw"
	ReadOnly  = "ro"
)

// Share is a shared folder.
type Share struct {
	Name       string            `json:"name"`
	Pool       string            `json:"pool"`
	Path       string            `json:"path"`              // the folder on the server
	Dataset    string            `json:"dataset,omitempty"` // ZFS dataset (pool/name)
	Subvolume  bool              `json:"subvolume,omitempty"`
	Comment    string            `json:"comment,omitempty"`
	Users      map[string]string `json:"users,omitempty"`  // user -> rw|ro
	Groups     map[string]string `json:"groups,omitempty"` // group -> rw|ro
	QuotaBytes int64             `json:"quotaBytes,omitempty"`
	SMB        SMB               `json:"smb"`
	NFS        NFS               `json:"nfs"`
	Created    time.Time         `json:"created"`
}

func (s Share) Key() string { return s.Name }

// Owner is the ledger owner of the share's records.
func (s Share) Owner() string { return "share:" + s.Name }

// SMB options (Windows, macOS, Linux desktops).
type SMB struct {
	Enabled          bool              `json:"enabled"`
	Guest            string            `json:"guest,omitempty"` // "", "ro", "rw": access without a password
	Browseable       *bool             `json:"browseable,omitempty"`
	TimeMachine      bool              `json:"timeMachine,omitempty"`
	TimeMachineMaxGB int               `json:"timeMachineMaxGB,omitempty"`
	RecycleBin       bool              `json:"recycleBin,omitempty"`
	PreviousVersions bool              `json:"previousVersions,omitempty"` // snapshots as "Previous Versions"
	Encrypt          bool              `json:"encrypt,omitempty"`          // require SMB3 encryption
	HideUnreadable   bool              `json:"hideUnreadable,omitempty"`
	Extra            map[string]string `json:"extra,omitempty"` // any other smb.conf share parameter (experts)
}

// NFS options (Linux, macOS, VMware, Kubernetes).
type NFS struct {
	Enabled bool        `json:"enabled"`
	Clients []NFSClient `json:"clients,omitempty"`
}

// NFSClient is one export rule.
type NFSClient struct {
	Host   string `json:"host"`             // address, CIDR network, host name or *
	Access string `json:"access"`           // rw or ro
	Squash string `json:"squash,omitempty"` // root (default), all, none
	// MapTo names the user every client user becomes with squash "all" (anonuid/anongid);
	// without it they become nobody, who usually has no access.
	MapTo    string `json:"mapTo,omitempty"`
	Sync     *bool  `json:"sync,omitempty"`     // default true: the only safe default
	Security string `json:"security,omitempty"` // sys (default), krb5, krb5i, krb5p
	Extra    string `json:"extra,omitempty"`    // more export options (experts)
}

var shareNameRE = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.-]{0,62}$`)

// Validate checks a share description and fills defaults.
func (s *Share) Validate(knownUsers, knownGroups map[string]bool) error {
	if !shareNameRE.MatchString(s.Name) || strings.Contains(s.Name, "..") || strings.EqualFold(s.Name, "global") || strings.EqualFold(s.Name, "homes") || strings.EqualFold(s.Name, "printers") {
		return fmt.Errorf("share name %q: letters, digits, '.', '_' and '-', up to 63 characters; not global, homes or printers", s.Name)
	}
	// Neither SMB nor NFS is fine: the folder can be used by WebDAV, FTP, SFTP, S3 or tasks.
	if strings.ContainsAny(s.Comment, "\n\r[]") {
		return fmt.Errorf("the description cannot contain line breaks or brackets")
	}
	for u, a := range s.Users {
		if !knownUsers[u] {
			return fmt.Errorf("there is no user %s", u)
		}
		if a != ReadWrite && a != ReadOnly {
			return fmt.Errorf("access for %s must be rw or ro", u)
		}
	}
	for g, a := range s.Groups {
		if !knownGroups[g] {
			return fmt.Errorf("there is no group %s", g)
		}
		if a != ReadWrite && a != ReadOnly {
			return fmt.Errorf("access for group %s must be rw or ro", g)
		}
	}
	if s.SMB.Enabled && len(s.Users) == 0 && len(s.Groups) == 0 && s.SMB.Guest == "" {
		return fmt.Errorf("nobody could use this share: add users or groups, or allow guest access")
	}
	switch s.SMB.Guest {
	case "", ReadOnly, ReadWrite:
	default:
		return fmt.Errorf("guest access must be empty, ro or rw")
	}
	for k, v := range s.SMB.Extra {
		if strings.ContainsAny(k+v, "\n\r[]") || strings.TrimSpace(k) == "" {
			return fmt.Errorf("SMB option %q is not valid", k)
		}
		if bannedSMB[strings.ToLower(strings.TrimSpace(k))] {
			return fmt.Errorf("SMB option %q is not allowed: it would run programs as root", k)
		}
	}
	if s.NFS.Enabled && len(s.NFS.Clients) == 0 {
		return fmt.Errorf("NFS needs at least one allowed client (an address, a network like 192.168.1.0/24, or *)")
	}
	for i := range s.NFS.Clients {
		c := &s.NFS.Clients[i]
		if err := validHost(c.Host); err != nil {
			return err
		}
		if c.Access != ReadWrite && c.Access != ReadOnly {
			return fmt.Errorf("NFS access for %s must be rw or ro", c.Host)
		}
		switch c.Squash {
		case "":
			c.Squash = "root"
		case "root", "all", "none":
		default:
			return fmt.Errorf("NFS squash for %s must be root, all or none", c.Host)
		}
		if c.MapTo != "" {
			if c.Squash != "all" {
				return fmt.Errorf("NFS client %s: mapping users needs squash \"all\"", c.Host)
			}
			if !knownUsers[c.MapTo] {
				return fmt.Errorf("NFS client %s: there is no user %s", c.Host, c.MapTo)
			}
		}
		switch c.Security {
		case "":
			c.Security = "sys"
		case "sys", "krb5", "krb5i", "krb5p":
		default:
			return fmt.Errorf("NFS security for %s must be sys, krb5, krb5i or krb5p", c.Host)
		}
		if strings.ContainsAny(c.Extra, " \t\n()") {
			return fmt.Errorf("extra NFS options for %s: comma-separated, no spaces or brackets", c.Host)
		}
	}
	if s.QuotaBytes < 0 {
		return fmt.Errorf("the quota cannot be negative")
	}
	return nil
}

// These parameters run commands as root; allowing them through the "extra options" box would
// turn a share setting into code execution.
var bannedSMB = map[string]bool{
	"root preexec": true, "root postexec": true, "preexec": true, "postexec": true, "exec": true,
	"magic script": true, "print command": true, "add user script": true, "delete user script": true,
	"add share command": true, "change share command": true, "delete share command": true,
	"include": true, "root preexec close": true, "message command": true, "add machine script": true,
	"username map script": true, "check password script": true, "panic action": true,
}

var hostRE = regexp.MustCompile(`^[A-Za-z0-9*?.:-]+$`)

func validHost(h string) error {
	if h == "*" {
		return nil
	}
	if _, _, err := net.ParseCIDR(h); err == nil {
		return nil
	}
	if net.ParseIP(h) != nil {
		return nil
	}
	if hostRE.MatchString(h) && len(h) <= 253 {
		return nil
	}
	return fmt.Errorf("NFS client %q is not an address, a network, a host name or *", h)
}

// SMBConf renders the share's smb.conf section.
func SMBConf(s Share) string {
	var b strings.Builder
	fmt.Fprintf(&b, "# Share %s, written by Haznedar. Change it in Haznedar.\n[%s]\n", s.Name, s.Name)
	kv := func(k, v string) { fmt.Fprintf(&b, "   %s = %s\n", k, v) }
	kv("path", s.Path)
	if s.Comment != "" {
		kv("comment", s.Comment)
	}
	browse := s.SMB.Browseable == nil || *s.SMB.Browseable
	kv("browseable", yesno(browse))
	var valid, write, read []string
	for _, u := range sortedKeys(s.Users) {
		valid = append(valid, u)
		if s.Users[u] == ReadWrite {
			write = append(write, u)
		} else {
			read = append(read, u)
		}
	}
	for _, g := range sortedKeys(s.Groups) {
		valid = append(valid, "@"+g)
		if s.Groups[g] == ReadWrite {
			write = append(write, "@"+g)
		} else {
			read = append(read, "@"+g)
		}
	}
	switch s.SMB.Guest {
	case "":
		kv("guest ok", "no")
		kv("valid users", strings.Join(valid, " "))
		kv("read only", "yes")
		if len(write) > 0 {
			kv("write list", strings.Join(write, " "))
		}
		if len(read) > 0 {
			kv("read list", strings.Join(read, " "))
		}
	default:
		kv("guest ok", "yes")
		kv("read only", yesno(s.SMB.Guest == ReadOnly))
		if len(write) > 0 {
			kv("write list", strings.Join(write, " "))
		}
	}
	// New files get the folder's default ACLs; Samba must not narrow them with a create mask.
	kv("inherit acls", "yes")
	kv("inherit permissions", "no")
	kv("create mask", "0664")
	kv("directory mask", "2775")
	if s.SMB.HideUnreadable {
		kv("hide unreadable", "yes")
		kv("access based share enum", "yes")
	}
	if s.SMB.Encrypt {
		kv("smb encrypt", "required")
	}
	var vfs []string
	if s.SMB.TimeMachine {
		vfs = append(vfs, "catia", "fruit", "streams_xattr")
		kv("fruit:time machine", "yes")
		if s.SMB.TimeMachineMaxGB > 0 {
			kv("fruit:time machine max size", fmt.Sprintf("%dG", s.SMB.TimeMachineMaxGB))
		}
		kv("fruit:metadata", "stream")
		kv("fruit:encoding", "native")
	}
	if s.SMB.PreviousVersions && s.Dataset != "" {
		vfs = append(vfs, "shadow_copy2")
		kv("shadow:snapdir", ".zfs/snapshot")
		kv("shadow:sort", "desc")
		kv("shadow:format", "hz-%Y-%m-%d_%H.%M.%S")
		kv("shadow:localtime", "no")
	} else if s.SMB.PreviousVersions && s.Subvolume {
		vfs = append(vfs, "shadow_copy2")
		kv("shadow:snapdir", ".snapshots")
		kv("shadow:sort", "desc")
		kv("shadow:format", "hz-%Y-%m-%d_%H.%M.%S")
		kv("shadow:localtime", "no")
	}
	if s.SMB.RecycleBin {
		vfs = append(vfs, "recycle")
		kv("recycle:repository", ".recycle/%U")
		kv("recycle:keeptree", "yes")
		kv("recycle:versions", "yes")
		kv("recycle:touch", "yes")
		kv("recycle:directory_mode", "0770")
		kv("veto files", "/.recycle/")
	}
	if len(vfs) > 0 {
		kv("vfs objects", strings.Join(vfs, " "))
	}
	for _, k := range sortedKeys(s.SMB.Extra) {
		kv(strings.TrimSpace(k), strings.TrimSpace(s.SMB.Extra[k]))
	}
	return b.String()
}

// IDs resolves a user name to its uid and gid (for anonuid/anongid).
type IDs func(user string) (uid, gid int, ok bool)

// Exports renders the share's lines for /etc/exports.d.
func Exports(s Share, ids IDs) string {
	var parts []string
	for _, c := range s.NFS.Clients {
		opts := []string{c.Access}
		if c.Sync == nil || *c.Sync {
			opts = append(opts, "sync")
		} else {
			opts = append(opts, "async")
		}
		switch c.Squash {
		case "all":
			opts = append(opts, "all_squash")
			if c.MapTo != "" && ids != nil {
				if uid, gid, ok := ids(c.MapTo); ok {
					opts = append(opts, fmt.Sprintf("anonuid=%d", uid), fmt.Sprintf("anongid=%d", gid))
				}
			}
		case "none":
			opts = append(opts, "no_root_squash")
		default:
			opts = append(opts, "root_squash")
		}
		opts = append(opts, "no_subtree_check", "sec="+c.Security)
		if c.Extra != "" {
			opts = append(opts, c.Extra)
		}
		parts = append(parts, fmt.Sprintf("%s(%s)", c.Host, strings.Join(opts, ",")))
	}
	return fmt.Sprintf("# Share %s, written by Haznedar. Change it in Haznedar.\n%s %s\n", s.Name, quotePath(s.Path), strings.Join(parts, " "))
}

// quotePath quotes an export path with spaces (exports(5): double quotes).
func quotePath(p string) string {
	if strings.ContainsAny(p, " \t") {
		return `"` + p + `"`
	}
	return p
}

func yesno(b bool) string {
	if b {
		return "yes"
	}
	return "no"
}

func sortedKeys[V any](m map[string]V) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// ACLSpec returns the setfacl -m specification giving the share's users and groups access,
// for the folder itself and as defaults inherited by new files.
func ACLSpec(s Share) string {
	var entries []string
	perm := func(a string) string {
		if a == ReadWrite {
			return "rwX"
		}
		return "rX"
	}
	for _, u := range sortedKeys(s.Users) {
		entries = append(entries, "u:"+u+":"+perm(s.Users[u]), "d:u:"+u+":"+perm(s.Users[u]))
	}
	for _, g := range sortedKeys(s.Groups) {
		entries = append(entries, "g:"+g+":"+perm(s.Groups[g]), "d:g:"+g+":"+perm(s.Groups[g]))
	}
	entries = append(entries, "m::rwx", "d:m::rwx")
	return strings.Join(entries, ",")
}
