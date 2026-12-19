package engine

import (
	"context"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/onurbaydas/haznedar/internal/atomicfile"
	"github.com/onurbaydas/haznedar/internal/sysrun"
)

// Package install scripts change more than the files their packages own: openSUSE's samba
// sets SELinux booleans (which rebuilds the binary policy) and edits /etc/sysconfig, Debian
// scripts regenerate PAM and NSS files. Removing the package does not undo that. So Haznedar
// fingerprints /etc before and after every install and records what the scripts changed or
// created; after the packages are removed again, files still exactly as the scripts left
// them are put back (or deleted when they did not exist before).
//
// /usr/local is watched the same way: it is the admin's, and package triggers write there too
// (fontconfig's cache trigger creates /usr/local/share/fonts/.uuid, found on Ubuntu 22.04). There
// directories are recorded as well, so one the install created goes once it is empty again.

type etcChange struct {
	Path    string `json:"path"`
	Existed bool   `json:"existed"`
	Backup  string `json:"backup,omitempty"` // content before the install
	Mode    uint32 `json:"mode,omitempty"`
	After   string `json:"after"` // sha256 right after the install
}

const etcScanLimit = 16 << 20 // files larger than this are not tracked (none of /etc is)

// etcScan returns sha256 per regular file under root/etc (symlinks as "->target"), and of the
// top-level files of the SELinux policy stores (/var/lib/selinux/<type>/active), which a
// package's policy module changes along with the binary policy in /etc/selinux.
func (e *Engine) etcScan() map[string]string {
	out := map[string]string{}
	stores, _ := filepath.Glob(e.path("/var/lib/selinux/*/active"))
	for _, dir := range stores {
		ents, _ := os.ReadDir(dir)
		for _, d := range ents {
			if !d.Type().IsRegular() || d.Name() == "booleans.local" {
				continue
			}
			if b, err := os.ReadFile(filepath.Join(dir, d.Name())); err == nil {
				out[strings.TrimPrefix(filepath.Join(dir, d.Name()), strings.TrimSuffix(e.path("/"), "/"))] = sum(b)
			}
		}
	}
	for _, top := range []string{"/etc", "/usr/local"} {
		e.scanTree(top, out)
	}
	return out
}

// usrLocalLimit: larger files under /usr/local (programs the admin put there) are not hashed.
const usrLocalLimit = 1 << 20

// dirMark is the scan value of a directory (recorded under /usr/local only).
const dirMark = "dir"

func (e *Engine) scanTree(top string, out map[string]string) {
	base := e.path(top)
	limit := int64(etcScanLimit)
	if top != "/etc" {
		limit = usrLocalLimit
	}
	_ = filepath.WalkDir(base, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		rel := top + strings.TrimPrefix(p, base)
		if d.IsDir() {
			if top != "/etc" && rel != top {
				out[rel] = dirMark
			}
			return nil
		}
		if d.Type()&fs.ModeSymlink != 0 {
			if t, err := os.Readlink(p); err == nil {
				out[rel] = "->" + t
			}
			return nil
		}
		if !d.Type().IsRegular() || skipEtc(rel) {
			return nil
		}
		if info, err := d.Info(); err != nil || info.Size() > limit {
			return nil
		}
		if b, err := os.ReadFile(p); err == nil {
			out[rel] = sum(b)
		}
		return nil
	})
}

// skipEtc leaves out files the system rewrites constantly or that are managed elsewhere.
func skipEtc(p string) bool {
	switch p {
	case "/etc/mtab", "/etc/resolv.conf", "/etc/adjtime", "/etc/ld.so.cache", "/etc/.updated", "/etc/machine-id",
		"/etc/passwd", "/etc/group", "/etc/shadow", "/etc/gshadow", "/etc/subuid", "/etc/subgid", "/etc/.pwd.lock":
		// Accounts are tracked by name (pkgData.Users/Groups); package managers' own
		// databases below are theirs.
		return true
	}
	// booleans.local is tracked per boolean (sebool.go).
	return isBooleansLocal(p) || strings.HasSuffix(p, "-") || strings.HasPrefix(p, "/etc/apt/") || strings.HasPrefix(p, "/etc/pacman.d/gnupg") ||
		strings.HasPrefix(p, "/etc/ssl/certs/") || strings.HasPrefix(p, "/etc/ca-certificates/") || strings.HasPrefix(p, "/etc/pki/ca-trust/extracted/")
}

// etcDiff records what changed between two scans; backups of the old content are kept.
func (e *Engine) etcDiff(before, after map[string]string, oldContent map[string][]byte) []etcChange {
	var out []etcChange
	for p, h := range after {
		b, existed := before[p]
		if existed && b == h {
			continue
		}
		c := etcChange{Path: p, Existed: existed, After: h}
		if existed {
			if old, ok := oldContent[p]; ok {
				c.Backup = filepath.Join(e.Ledger.BackupDir(), sum(old)[:32])
				if atomicfile.Write(c.Backup, old, 0o600) != nil {
					continue
				}
			} else {
				continue // no copy of the old content: leave the file alone later
			}
		}
		out = append(out, c)
	}
	return out
}

// etcContents reads the files of a scan (for the backups of changed ones).
func (e *Engine) etcContents(scan map[string]string) map[string][]byte {
	out := map[string][]byte{}
	for p, h := range scan {
		if strings.HasPrefix(h, "->") || h == dirMark {
			continue
		}
		if b, err := os.ReadFile(e.path(p)); err == nil {
			out[p] = b
		}
	}
	return out
}

// etcRestore undoes script changes after the packages are gone. A file is only touched when
// it is still exactly as the install left it.
//
// preRemove, when given, is the scan taken right before the packages were removed: a file
// that was still as the install left it then, and that the removal scripts changed (openSUSE's
// nss-mdns creates /etc/nsswitch.conf when installed and edits it again when removed), is
// Haznedar's to put back as well.
//
// The one exception is SELinux's compiled policy: removing a package's policy module rebuilds
// it, and the rebuilt files differ byte for byte from the originals even though the module set
// is the same again. With policySame (the installed module set equals the one before the
// install), the compiled files are put back to their original bytes too: they are equivalent,
// and the system is then exactly as it was.
func (e *Engine) etcRestore(ctx context.Context, changes []etcChange, policySame bool, preRemove map[string]string) {
	now := e.etcScan()
	policy := false
	// Deepest first: a created directory is removed after the files that were put in it.
	changes = append([]etcChange(nil), changes...)
	sort.SliceStable(changes, func(i, j int) bool { return len(changes[i].Path) > len(changes[j].Path) })
	for _, c := range changes {
		cur, present := now[c.Path]
		if !c.Existed && preRemove != nil {
			// openSUSE's nss-mdns-config backs the file up as FILEbak (cp -a) before its removal
			// script edits it. A backup that the removal made of a file the install created is a
			// copy of Haznedar's: it goes too, if it is exactly that copy.
			bak := c.Path + "bak"
			if h, ok := now[bak]; ok && !strings.HasPrefix(h, "->") && h != dirMark {
				if _, before := preRemove[bak]; !before && (h == preRemove[c.Path] || h == c.After) {
					_ = os.Remove(e.path(bak))
				}
			}
		}
		if !c.Existed && !present {
			// rpm keeps a config file that was changed after it was installed (here: by the
			// scripts of other packages of the same install) as FILE.rpmsave when its package
			// is removed. It did not exist before the install, so the copy goes too, if it is
			// exactly what the install left.
			// The package's own removal scripts may edit it first (xml-common takes its
			// entries out of /etc/xml/catalog): as it was right before the removal counts.
			if h, ok := now[c.Path+".rpmsave"]; ok && (h == c.After || preRemove[c.Path] == c.After) {
				_ = os.Remove(e.path(c.Path + ".rpmsave"))
			}
			continue
		}
		if present && cur != c.After && preRemove[c.Path] != c.After && !(policySame && selinuxCompiled(c.Path)) {
			continue // changed again since: the admin's or another package's
		}
		real := e.path(c.Path)
		switch {
		case !c.Existed && present:
			_ = os.Remove(real) // a directory only when empty
		case c.Existed && c.Backup != "":
			if strings.HasPrefix(c.After, "->") {
				continue
			}
			old, err := os.ReadFile(c.Backup)
			if err != nil {
				continue
			}
			mode := fs.FileMode(0o644)
			if st, err := os.Stat(real); err == nil {
				mode = st.Mode().Perm()
			}
			_ = atomicfile.Write(real, old, mode)
		default:
			continue
		}
		if selinuxCompiled(c.Path) {
			policy = true
		}
	}
	if policy && e.Root == "" {
		// The binary policy on disk is the old one again; make the kernel use it.
		_, _ = sysrun.Run(ctx, e.Host.Runner, "load_policy")
	}
}

// selinuxCompiled reports whether p is part of the SELinux policy (binary policy, file contexts
// or the policy store), which only semodule and semanage write.
func selinuxCompiled(p string) bool {
	return strings.HasPrefix(p, "/etc/selinux/") || strings.HasPrefix(p, "/var/lib/selinux/")
}

// selinuxModules fingerprints the installed policy modules (name, priority, language), or ""
// when SELinux is not in use. Equal fingerprints mean equivalent policies.
func (e *Engine) selinuxModules(ctx context.Context) string {
	if !e.Host.SELinux || e.Root != "" || !e.Host.Runner.LookPath("semodule") {
		return ""
	}
	out, err := sysrun.Run(ctx, e.Host.Runner, "semodule", "--list-modules=full")
	if err != nil {
		return ""
	}
	lines := strings.Split(strings.TrimSpace(out), "\n")
	sort.Strings(lines)
	return sum([]byte(strings.Join(lines, "\n")))
}
