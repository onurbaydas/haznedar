package engine

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/onurbaydas/haznedar/internal/atomicfile"
	"github.com/onurbaydas/haznedar/internal/platform"
	"github.com/onurbaydas/haznedar/internal/sysrun"
)

// Tx is a running transaction. Steps change the host only through its methods, so every
// change is recorded before it is made.
type Tx struct {
	e          *Engine
	id         string
	owner      string
	notes      *[]string
	aptUpdated bool
}

// Owner is the object this transaction's changes belong to.
func (t *Tx) Owner() string { return t.owner }

// Host is the system being changed.
func (t *Tx) Host() *platform.Host { return t.e.Host }

// Path maps an absolute host path into the engine's root (identity outside tests).
func (t *Tx) Path(p string) string { return t.e.path(p) }

func (e *Engine) path(p string) string {
	if e.Root == "" {
		return p
	}
	return filepath.Join(e.Root, p)
}

// Note adds a sentence the user should read after the plan finishes.
func (t *Tx) Note(format string, a ...any) { *t.notes = append(*t.notes, fmt.Sprintf(format, a...)) }

// As returns a view of the transaction that records changes under another owner (a share's
// SMB part is "share:x/smb"), so they can later be removed on their own.
func (t *Tx) As(owner string) *Tx {
	c := *t
	c.owner = owner
	return &c
}

func (t *Tx) record(r Record) (Record, error) {
	r.Tx = t.id
	if r.Owner == "" {
		r.Owner = t.owner
	}
	return t.e.Ledger.add(r)
}

func (t *Tx) done(r Record) error {
	r.Pending = false
	return t.e.Ledger.update(r)
}

// Run runs a command that changes nothing that needs undoing (a query, a verification, a
// reload). Its output is returned.
func (t *Tx) Run(ctx context.Context, argv ...string) (string, error) {
	return sysrun.Run(ctx, t.e.Host.Runner, argv...)
}

// RunCmd is Run with stdin (passwords are passed this way, never on the command line).
func (t *Tx) RunCmd(ctx context.Context, c sysrun.Cmd) (sysrun.Result, error) {
	return t.e.Host.Runner.Run(ctx, c)
}

func sum(b []byte) string {
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:])
}

type fileData struct {
	Path    string   `json:"path"`
	Existed bool     `json:"existed"`
	Backup  string   `json:"backup,omitempty"` // file in the ledger's backups/ with the old content
	Mode    uint32   `json:"mode,omitempty"`
	Hash    string   `json:"hash"`             // sha256 of what Haznedar wrote
	Reload  []string `json:"reload,omitempty"` // services to reload after undoing
	Owner   [2]int   `json:"owner,omitempty"`  // previous uid, gid
	Unit    bool     `json:"unit,omitempty"`
	// Generated: a file a program creates by itself as a side effect of what Haznedar runs
	// (zpool.cache, /etc/hostid). Undo removes it; its content was never Haznedar's.
	Generated bool `json:"generated,omitempty"`
	// Preserved: Haznedar did not write the file, it kept a copy before a tool changed it.
	Preserved bool `json:"preserved,omitempty"`
}

// FileOpts tune WriteFile.
type FileOpts struct {
	Mode fs.FileMode
	// Reload names services that read this file; they are reloaded when the change is undone.
	Reload []string
	// Keep marks a file that protects user data (an encryption key): uninstall leaves it.
	Keep bool
	// Unit marks a systemd unit file: the service manager reloads its configuration after
	// the file is written and after it is removed again.
	Unit bool
}

// WriteFile replaces path with data. The previous content (or the fact that there was no
// file) is recorded, so undo puts back exactly what was there. Writing identical content is a
// no-op and records nothing.
func (t *Tx) WriteFile(path string, data []byte, o FileOpts) error {
	return t.writeFile(path, data, o, "")
}

// WriteSharedFile is WriteFile for a file several owners rely on (a repository definition):
// it stays until the last of them is gone.
func (t *Tx) WriteSharedFile(key, path string, data []byte, o FileOpts) error {
	return t.need(key, func() error { return t.writeFile(path, data, o, key) })
}

// badPath refuses a path that is relative or has ".." in it. Callers build paths from names
// they have validated; this is the second line of defence, so that a missing check elsewhere
// can never make Haznedar write outside the folder it meant.
func badPath(p string) error {
	return fmt.Errorf("internal: refusing the path %q (not absolute, or it contains \"..\")", p)
}

func (t *Tx) writeFile(path string, data []byte, o FileOpts, key string) error {
	if !filepath.IsAbs(path) || strings.Contains(path, "..") {
		return badPath(path)
	}
	if o.Mode == 0 {
		o.Mode = 0o644
	}
	real := t.Path(path)
	d := fileData{Path: path, Hash: sum(data), Reload: o.Reload, Unit: o.Unit}
	old, err := os.ReadFile(real)
	switch {
	case err == nil:
		if bytes.Equal(old, data) {
			return nil
		}
		st, _ := os.Stat(real)
		d.Existed, d.Mode = true, uint32(st.Mode().Perm())
		d.Owner = ownerOf(st)
		d.Backup = filepath.Join(t.e.Ledger.BackupDir(), sum(old)[:32])
		if err := atomicfile.Write(d.Backup, old, 0o600); err != nil {
			return fmt.Errorf("could not keep a copy of %s: %w", path, err)
		}
	case errors.Is(err, os.ErrNotExist):
	default:
		return err
	}
	r := Record{Kind: KindFile, Title: "write " + path, Data: encode(d), Pending: true, Keep: o.Keep}
	if key != "" {
		r.Owner, r.Key = "shared:"+key, key
	}
	if err := t.mkdirParents(filepath.Dir(path)); err != nil {
		return err
	}
	rec, err := t.record(r)
	if err != nil {
		return err
	}
	if err := atomicfile.Write(real, data, o.Mode); err != nil {
		return err
	}
	if d.Existed {
		chownLike(real, d.Owner)
	}
	if o.Unit {
		if err := t.e.Host.Services.DaemonReload(context.Background()); err != nil {
			return err
		}
	}
	return t.done(rec)
}

// Preserve keeps the current content of a file another program is about to rewrite (the
// SELinux tools regenerate file_contexts.local), shared under key, so it is put back exactly
// when the last owner that needed the change is gone.
func (t *Tx) Preserve(key, path string) error {
	if !filepath.IsAbs(path) || strings.Contains(path, "..") {
		return badPath(path)
	}
	return t.need(key, func() error {
		d := fileData{Path: path, Preserved: true}
		old, err := os.ReadFile(t.Path(path))
		switch {
		case err == nil:
			d.Existed = true
			st, _ := os.Stat(t.Path(path))
			d.Mode, d.Owner = uint32(st.Mode().Perm()), ownerOf(st)
			d.Backup = filepath.Join(t.e.Ledger.BackupDir(), sum(old)[:32])
			if err := atomicfile.Write(d.Backup, old, 0o600); err != nil {
				return err
			}
		case !errors.Is(err, os.ErrNotExist):
			return err
		}
		_, err = t.record(Record{Kind: KindFile, Owner: "shared:" + key, Key: key, Title: "keep a copy of " + path, Data: encode(d)})
		return err
	})
}

// Snapshot keeps the current content of path (or its absence) and puts it back only if this
// transaction fails. Use it for state a tool rewrites that only the latest change may restore.
func (t *Tx) Snapshot(path string) error {
	if !filepath.IsAbs(path) || strings.Contains(path, "..") {
		return badPath(path)
	}
	d := fileData{Path: path, Preserved: true}
	old, err := os.ReadFile(t.Path(path))
	switch {
	case err == nil:
		d.Existed = true
		st, _ := os.Stat(t.Path(path))
		d.Mode, d.Owner = uint32(st.Mode().Perm()), ownerOf(st)
		d.Backup = filepath.Join(t.e.Ledger.BackupDir(), sum(old)[:32])
		if err := atomicfile.Write(d.Backup, old, 0o600); err != nil {
			return err
		}
	case !errors.Is(err, os.ErrNotExist):
		return err
	}
	_, err = t.record(Record{Kind: KindFile, Title: "snapshot of " + path, Data: encode(d), RollbackOnly: true})
	return err
}

// WillCreate records that path does not exist yet and that a command about to run may
// create it. Undo removes it again. Nothing is recorded when the file already exists.
func (t *Tx) WillCreate(path string) error {
	if !filepath.IsAbs(path) || strings.Contains(path, "..") {
		return badPath(path)
	}
	if _, err := os.Stat(t.Path(path)); err == nil {
		return nil
	}
	_, err := t.record(Record{Kind: KindFile, Title: "file created by a tool: " + path, Data: encode(fileData{Path: path, Generated: true})})
	return err
}

type lineData struct {
	Path    string `json:"path"`
	Line    string `json:"line"`
	Created bool   `json:"created"` // the file did not exist before
}

// EnsureLine makes sure path (a file Haznedar does not own, like /etc/samba/smb.conf) contains
// line. The line is a shared resource: it stays while any owner needs it. If after is non-empty
// the line is inserted right after the first line equal to after (e.g. "[global]").
func (t *Tx) EnsureLine(path, line, after string) error {
	if !filepath.IsAbs(path) || strings.Contains(path, "..") {
		return badPath(path)
	}
	key := "line:" + path + ":" + line
	return t.need(key, func() error {
		real := t.Path(path)
		old, err := os.ReadFile(real)
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
		for _, l := range strings.Split(string(old), "\n") {
			if strings.TrimSpace(l) == line {
				return nil // the admin already has it: not ours to remove later
			}
		}
		d := lineData{Path: path, Line: line, Created: errors.Is(err, os.ErrNotExist)}
		rec, err := t.record(Record{Kind: KindLine, Owner: "shared:" + key, Key: key, Title: fmt.Sprintf("add %q to %s", line, path), Data: encode(d), Pending: true})
		if err != nil {
			return err
		}
		if err := atomicfile.Write(real, insertLine(old, line, after), fileMode(real, 0o644)); err != nil {
			return err
		}
		return t.done(rec)
	})
}

func insertLine(old []byte, line, after string) []byte {
	s := string(old)
	if after != "" {
		ls := strings.Split(s, "\n")
		for i, l := range ls {
			if strings.TrimSpace(l) == after {
				out := append([]string{}, ls[:i+1]...)
				out = append(out, line)
				out = append(out, ls[i+1:]...)
				return []byte(strings.Join(out, "\n"))
			}
		}
	}
	if s != "" && !strings.HasSuffix(s, "\n") {
		s += "\n"
	}
	return []byte(s + line + "\n")
}

func fileMode(p string, def fs.FileMode) fs.FileMode {
	if st, err := os.Stat(p); err == nil {
		return st.Mode().Perm()
	}
	return def
}

type dirData struct {
	Path string `json:"path"`
}

// Mkdir creates path with mode. Missing parent directories are shared resources: they stay
// while any owner has something below them. Undo removes a directory only when it is empty:
// files users put there are never deleted.
func (t *Tx) Mkdir(path string, mode fs.FileMode) error {
	if !filepath.IsAbs(path) || strings.Contains(path, "..") {
		return badPath(path)
	}
	path = filepath.Clean(path)
	if err := t.mkdirParents(filepath.Dir(path)); err != nil {
		return err
	}
	if _, err := os.Stat(t.Path(path)); err == nil {
		return nil
	}
	return t.mkdirOne(path, mode, "")
}

func (t *Tx) mkdirOne(p string, mode fs.FileMode, key string) error {
	r := Record{Kind: KindDir, Title: "create folder " + p, Data: encode(dirData{Path: p}), Pending: true}
	if key != "" {
		r.Owner, r.Key = "shared:"+key, key
	}
	rec, err := t.record(r)
	if err != nil {
		return err
	}
	if err := os.Mkdir(t.Path(p), mode); err != nil && !errors.Is(err, os.ErrExist) {
		return err
	}
	_ = os.Chmod(t.Path(p), mode)
	return t.done(rec)
}

// mkdirParents makes sure dir and its parents exist, as shared directories.
func (t *Tx) mkdirParents(dir string) error {
	var chain []string
	for p := filepath.Clean(dir); p != "/" && p != "."; p = filepath.Dir(p) {
		chain = append([]string{p}, chain...)
	}
	for _, p := range chain {
		key := "dir:" + p
		if _, held := t.e.Ledger.sharedRecord(key); held {
			if err := t.need(key, nil); err != nil {
				return err
			}
			continue
		}
		if _, err := os.Stat(t.Path(p)); err == nil {
			continue // the admin's directory
		}
		if err := t.need(key, func() error { return t.mkdirOne(p, 0o755, key) }); err != nil {
			return err
		}
	}
	return nil
}

type pkgData struct {
	Logical string `json:"logical"`
	// System accounts the packages' install scripts created (Debian policy keeps them on
	// purge; Haznedar removes them with the packages so the system is as it was).
	Users  []string `json:"users,omitempty"`
	Groups []string `json:"groups,omitempty"`
	// Etc lists what the install scripts changed in /etc (etcwatch.go).
	Etc []etcChange `json:"etc,omitempty"`
	// SEModules fingerprints the SELinux policy modules before the install (etcRestore).
	SEModules string `json:"seModules,omitempty"`
	// Bools: SELinux booleans the install scripts switched (sebool.go).
	Bools  []boolChange `json:"bools,omitempty"`
	Names  []string     `json:"names"`            // every package the install added, dependencies included
	Before []string     `json:"before,omitempty"` // while pending: the requested names, for crash recovery
}

// NeedPackages makes sure the logical packages are installed. A package that was already
// installed is never recorded (it is the admin's); one Haznedar installs is shared by every
// owner that needs it and removed, with exactly the dependencies it brought, after the last.
func (t *Tx) NeedPackages(ctx context.Context, pkgs ...platform.Pkg) error {
	h := t.e.Host
	if h.Pkgs == nil {
		return fmt.Errorf("this system has no supported package manager (%s)", h.OS.Pretty)
	}
	for _, p := range pkgs {
		spec, ok := h.SpecFor(p)
		if !ok {
			msg := fmt.Sprintf("%s is not available on %s", p, h.OS.Pretty)
			if spec.Note != "" {
				msg += ": " + spec.Note
			}
			return errors.New(msg)
		}
		if spec.Repo != "" {
			if err := t.needRepo(ctx, spec.Repo); err != nil {
				return err
			}
		}
		key := "pkg:" + string(p)
		if err := t.need(key, func() error { return t.installPkg(ctx, key, string(p), spec.Names) }); err != nil {
			return err
		}
	}
	return nil
}

// NeedBaseTool installs a tool most systems have in their base system (useradd, util-linux's
// lsblk) where this one does not and packages it (Alpine: busybox has smaller versions).
// Elsewhere it does nothing.
func (t *Tx) NeedBaseTool(ctx context.Context, p platform.Pkg) error {
	if _, ok := t.e.Host.SpecFor(p); !ok || t.e.Host.Pkgs == nil {
		return nil
	}
	return t.NeedPackages(ctx, p)
}

// NeedPackageNames installs packages whose names are only known on this host (the headers of
// the running kernel), shared under the logical name like NeedPackages. repo, when set, is
// enabled first (see needRepo).
func (t *Tx) NeedPackageNames(ctx context.Context, logical, repo string, names ...string) error {
	if t.e.Host.Pkgs == nil {
		return fmt.Errorf("this system has no supported package manager (%s)", t.e.Host.OS.Pretty)
	}
	if repo != "" {
		if err := t.needRepo(ctx, repo); err != nil {
			return err
		}
	}
	key := "pkg:" + logical
	return t.need(key, func() error { return t.installPkg(ctx, key, logical, names) })
}

func (t *Tx) installPkg(ctx context.Context, key, logical string, names []string) error {
	pm := t.e.Host.Pkgs
	before, err := pm.InstalledSet(ctx)
	if err != nil {
		return err
	}
	var missing []string
	for _, n := range names {
		if !before[n] {
			missing = append(missing, n)
		}
	}
	if len(missing) == 0 {
		return nil
	}
	usersBefore, groupsBefore := accountNames(t.Path("/etc/passwd")), accountNames(t.Path("/etc/group"))
	modules := t.e.selinuxModules(ctx)
	boolsBefore := t.e.seBools(ctx)
	etcBefore := t.e.etcScan()
	etcOld := t.e.etcContents(etcBefore)
	rec, err := t.record(Record{Kind: KindPkg, Owner: "shared:" + key, Key: key, Title: "install " + strings.Join(missing, " "),
		Data: encode(pkgData{Logical: logical, Before: missing}), Pending: true})
	if err != nil {
		return err
	}
	if err := pm.Install(ctx, missing); err != nil {
		return err
	}
	after, err := pm.InstalledSet(ctx)
	if err != nil {
		return err
	}
	added := platform.Diff(before, after)
	rec.Data = encode(pkgData{Logical: logical, Names: added,
		Users:  platform.Diff(usersBefore, accountNames(t.Path("/etc/passwd"))),
		Groups: platform.Diff(groupsBefore, accountNames(t.Path("/etc/group"))),
		Etc:    t.e.etcDiff(etcBefore, t.e.etcScan(), etcOld), SEModules: modules,
		Bools: boolDiff(boolsBefore, t.e.seBools(ctx))})
	rec.Title = "install " + strings.Join(missing, " ")
	if len(added) > len(missing) {
		rec.Title += fmt.Sprintf(" (+%d dependencies)", len(added)-len(missing))
	}
	return t.done(rec)
}

// accountNames reads the first column of /etc/passwd or /etc/group.
func accountNames(path string) map[string]bool {
	out := map[string]bool{}
	b, err := os.ReadFile(path)
	if err != nil {
		return out
	}
	for _, l := range strings.Split(string(b), "\n") {
		if n, _, ok := strings.Cut(l, ":"); ok && n != "" && !strings.HasPrefix(n, "#") {
			out[n] = true
		}
	}
	return out
}

type serviceData struct {
	Name   string                `json:"name"`
	Before platform.ServiceState `json:"before"`
	// Pulled lists units that became active because this one started (nfs-server starts
	// rpcbind, rpc-statd, nfsdcld); undo stops them too.
	Pulled []string `json:"pulled,omitempty"`
	// Etc: what the service's start-up scripts changed in /etc (openSUSE's smb.service sets
	// SELinux booleans and writes /etc/samba/selinux-shares when it starts).
	Etc []etcChange `json:"etc,omitempty"`
	// Bools: SELinux booleans its start-up scripts switched (openSUSE's smb.service turns on
	// samba_enable_home_dirs).
	Bools []boolChange `json:"bools,omitempty"`
}

// NeedService makes sure service name is enabled and running. Its state before is recorded
// and restored after the last owner that needs it is gone.
func (t *Tx) NeedService(ctx context.Context, name string) error {
	if name == "" {
		return errors.New("internal: empty service name")
	}
	key := "svc:" + name
	err := t.need(key, func() error {
		sm := t.e.Host.Services
		st, err := sm.State(ctx, name)
		if err != nil {
			return err
		}
		if !st.Exists {
			return fmt.Errorf("service %s is not installed", name)
		}
		if st.Enabled && st.Active {
			return nil
		}
		rec, err := t.record(Record{Kind: KindService, Owner: "shared:" + key, Key: key, Title: "enable and start " + name, Data: encode(serviceData{Name: name, Before: st}), Pending: true})
		if err != nil {
			return err
		}
		before, _ := sm.Active(ctx)
		boolsBefore := t.e.seBools(ctx)
		etcBefore := t.e.etcScan()
		etcOld := t.e.etcContents(etcBefore)
		if err := sm.Enable(ctx, name, true); err != nil {
			return err
		}
		if !st.Active {
			after, _ := sm.Active(ctx)
			d := serviceData{Name: name, Before: st, Etc: t.e.etcDiff(etcBefore, t.e.etcScan(), etcOld), Bools: boolDiff(boolsBefore, t.e.seBools(ctx))}
			for u := range after {
				if !before[u] && u != name && u != name+".service" {
					d.Pulled = append(d.Pulled, u)
				}
			}
			sort.Strings(d.Pulled)
			rec.Data = encode(d)
		}
		return t.done(rec)
	})
	if err != nil {
		return err
	}
	// Shared and already recorded: still make sure it runs now.
	st, _ := t.e.Host.Services.State(ctx, name)
	if !st.Active {
		return t.e.Host.Services.Start(ctx, name)
	}
	return nil
}

// EnableUnit enables and starts a unit that one of this owner's own files defines (a mount
// unit, a timer). Unlike NeedService it is not shared: it belongs to the owner and, being
// recorded after the unit file, is stopped before the file is removed.
func (t *Tx) EnableUnit(ctx context.Context, name string) error {
	return t.EnableService(ctx, name, true)
}

// EnableService enables a unit this owner created, starting it now when start is set. Haznedar's
// own service is enabled without starting: it starts after the install transaction has released
// the state lock that the daemon needs.
func (t *Tx) EnableService(ctx context.Context, name string, start bool) error {
	sm := t.e.Host.Services
	st, err := sm.State(ctx, name)
	if err != nil {
		return err
	}
	title := "enable and start " + name
	if !start {
		title = "enable " + name
	}
	rec, err := t.record(Record{Kind: KindService, Title: title, Data: encode(serviceData{Name: name, Before: st}), Pending: true})
	if err != nil {
		return err
	}
	if err := sm.Enable(ctx, name, start); err != nil {
		return err
	}
	return t.done(rec)
}

// Reload reloads (or restarts) a running service after a configuration change. Nothing is
// recorded: undoing the file change reloads it again (FileOpts.Reload).
func (t *Tx) Reload(ctx context.Context, name string) error {
	return t.e.Host.Services.Reload(ctx, name)
}

type portData struct {
	Port     platform.Port `json:"port"`
	Firewall string        `json:"firewall"`
}

// NeedPorts opens firewall ports (shared, reference counted). With no active firewall nothing
// is recorded.
func (t *Tx) NeedPorts(ctx context.Context, ports ...platform.Port) error {
	fw := t.e.Host.FW
	if fw == nil || fw.Name() == "none" {
		return nil
	}
	for _, p := range ports {
		if err := p.Validate(); err != nil {
			return err
		}
		key := "port:" + string(p)
		err := t.need(key, func() error {
			open, err := fw.IsOpen(ctx, p)
			if err != nil {
				return err
			}
			if open {
				return nil
			}
			rec, err := t.record(Record{Kind: KindPort, Owner: "shared:" + key, Key: key, Title: "open port " + string(p) + " in " + fw.Name(), Data: encode(portData{Port: p, Firewall: fw.Name()}), Pending: true})
			if err != nil {
				return err
			}
			if err := fw.Open(ctx, p); err != nil {
				return err
			}
			return t.done(rec)
		})
		if err != nil {
			return err
		}
	}
	return nil
}

type execData struct {
	Do   []string   `json:"do"`
	Undo []string   `json:"undo"`
	Then [][]string `json:"then,omitempty"` // more undo commands, run in order after Undo
	// IgnoreUndoFailure: the undo is best effort (the object may already be gone).
	IgnoreUndoFailure bool `json:"ignoreUndoFailure,omitempty"`
}

// Exec runs do and records undo as its exact inverse. Keep marks user data: the undo then only
// runs when this very transaction is rolled back (an empty pool that was just created), never
// on uninstall or when the owner is removed.
func (t *Tx) Exec(ctx context.Context, title string, do, undo []string, keep bool) error {
	rec, err := t.record(Record{Kind: KindExec, Title: title, Data: encode(execData{Do: do, Undo: undo}), Pending: true, Keep: keep})
	if err != nil {
		return err
	}
	if _, err := sysrun.Run(ctx, t.e.Host.Runner, do...); err != nil {
		// The command failed: whether it changed anything is unknown, so the undo stays
		// recorded but must tolerate failure.
		rec.Data = encode(execData{Do: do, Undo: undo, IgnoreUndoFailure: true})
		_ = t.e.Ledger.update(rec)
		return err
	}
	return t.done(rec)
}

// ExecUndoMany is Exec with several undo commands, run in order (stop an array, then clear
// the RAID superblock on each member).
func (t *Tx) ExecUndoMany(ctx context.Context, title string, do []string, undo [][]string, keep bool) error {
	d := execData{Do: do}
	if len(undo) > 0 {
		d.Undo, d.Then = undo[0], undo[1:]
	}
	rec, err := t.record(Record{Kind: KindExec, Title: title, Data: encode(d), Pending: true, Keep: keep})
	if err != nil {
		return err
	}
	if _, err := sysrun.Run(ctx, t.e.Host.Runner, do...); err != nil {
		d.IgnoreUndoFailure = true
		rec.Data = encode(d)
		_ = t.e.Ledger.update(rec)
		return err
	}
	return t.done(rec)
}

// OnFailure records a command that runs only if this transaction fails and is rolled back,
// such as mounting again what a step unmounted for a moment; it is dropped when the
// transaction succeeds.
func (t *Tx) OnFailure(title string, undo []string) error {
	_, err := t.record(Record{Kind: KindExec, Title: title, Data: encode(execData{Undo: undo}), RollbackOnly: true})
	return err
}

// Undoable records an action that has an inverse without running anything now; use it when
// the change itself needs stdin or several commands (do runs before, via Run/RunCmd).
func (t *Tx) Undoable(title string, undo []string, keep bool) error {
	_, err := t.record(Record{Kind: KindExec, Title: title, Data: encode(execData{Undo: undo}), Keep: keep})
	return err
}

// need adds a reference from this transaction's owner to shared resource key, creating the
// resource with create when no record holds it yet.
func (t *Tx) need(key string, create func() error) error {
	if _, ok := t.e.Ledger.sharedRecord(key); !ok && create != nil {
		if err := create(); err != nil {
			return err
		}
	}
	// One reference per owner is enough.
	if len(t.e.Ledger.Records(func(r Record) bool { return r.Kind == KindNeed && r.Key == key && r.Owner == t.owner })) > 0 {
		return nil
	}
	_, err := t.record(Record{Kind: KindNeed, Key: key, Title: "needs " + key})
	return err
}

func (t *Tx) needRepo(ctx context.Context, repo string) error {
	h := t.e.Host
	switch repo {
	case "epel":
		if h.OS.Family != platform.RHEL {
			return nil
		}
		key := "repo:epel"
		return t.need(key, func() error { return t.installPkg(ctx, key, "epel-release", []string{"epel-release"}) })
	case "contrib":
		if h.OS.ID != "debian" {
			return nil // Ubuntu ships zfsutils-linux in main
		}
		key := "repo:contrib"
		return t.need(key, func() error { return t.debianContrib(ctx, key) })
	case "openzfs":
		return t.needOpenZFSRepo(ctx)
	}
	return fmt.Errorf("internal: unknown repository %q", repo)
}
