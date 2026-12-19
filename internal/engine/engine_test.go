package engine

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/onurbaydas/haznedar/internal/platform"
	"github.com/onurbaydas/haznedar/internal/sysrun"
)

type fakePkgs struct {
	onInstall func()
	onRemove  func()
	set       map[string]bool
	deps      map[string][]string
	block     map[string]bool // CanRemove refuses these
}

func (f *fakePkgs) Name() string { return "fake" }
func (f *fakePkgs) InstalledSet(context.Context) (map[string]bool, error) {
	c := map[string]bool{}
	for k, v := range f.set {
		c[k] = v
	}
	return c, nil
}
func (f *fakePkgs) Install(_ context.Context, names []string) error {
	if f.onInstall != nil {
		f.onInstall()
	}
	for _, n := range names {
		f.set[n] = true
		for _, d := range f.deps[n] {
			f.set[d] = true
		}
	}
	return nil
}
func (f *fakePkgs) CanRemove(_ context.Context, names []string) error {
	for _, n := range names {
		if f.block[n] {
			return errors.New("needed by user-app")
		}
	}
	return nil
}
func (f *fakePkgs) Remove(_ context.Context, names []string) error {
	if f.onRemove != nil {
		f.onRemove()
	}
	for _, n := range names {
		delete(f.set, n)
	}
	return nil
}

type fakeSvcs struct {
	st map[string]platform.ServiceState
}

func (f *fakeSvcs) Name() string { return "fake" }
func (f *fakeSvcs) State(_ context.Context, n string) (platform.ServiceState, error) {
	return f.st[n], nil
}
func (f *fakeSvcs) Enable(_ context.Context, n string, start bool) error {
	s := f.st[n]
	s.Enabled, s.Active = true, s.Active || start
	f.st[n] = s
	return nil
}
func (f *fakeSvcs) Disable(_ context.Context, n string, stop bool) error {
	s := f.st[n]
	s.Enabled = false
	if stop {
		s.Active = false
	}
	f.st[n] = s
	return nil
}
func (f *fakeSvcs) Restart(context.Context, string) error { return nil }
func (f *fakeSvcs) Reload(context.Context, string) error  { return nil }
func (f *fakeSvcs) Stop(_ context.Context, n string) error {
	s := f.st[n]
	s.Active = false
	f.st[n] = s
	return nil
}
func (f *fakeSvcs) Start(_ context.Context, n string) error {
	s := f.st[n]
	s.Active = true
	f.st[n] = s
	return nil
}
func (f *fakeSvcs) DaemonReload(context.Context) error { return nil }
func (f *fakeSvcs) StopOrphans(context.Context) error  { return nil }
func (f *fakeSvcs) Active(context.Context) (map[string]bool, error) {
	m := map[string]bool{}
	for k, v := range f.st {
		if v.Active {
			m[k] = true
		}
	}
	return m, nil
}

type fakeFW struct{ open map[platform.Port]bool }

func (f *fakeFW) Name() string                                            { return "fakefw" }
func (f *fakeFW) IsOpen(_ context.Context, p platform.Port) (bool, error) { return f.open[p], nil }
func (f *fakeFW) Open(_ context.Context, p platform.Port) error           { f.open[p] = true; return nil }
func (f *fakeFW) Close(_ context.Context, p platform.Port) error          { delete(f.open, p); return nil }

type world struct {
	e    *Engine
	root string
	pkgs *fakePkgs
	svcs *fakeSvcs
	fw   *fakeFW
	run  *sysrun.Fake
}

func newWorld(t *testing.T) *world {
	t.Helper()
	root := t.TempDir()
	w := &world{
		root: root,
		pkgs: &fakePkgs{set: map[string]bool{"bash": true}, deps: map[string][]string{"samba": {"samba-libs", "tdb-tools"}}, block: map[string]bool{}},
		svcs: &fakeSvcs{st: map[string]platform.ServiceState{}},
		fw:   &fakeFW{open: map[platform.Port]bool{}},
		run:  sysrun.NewFake(),
	}
	h := &platform.Host{OS: platform.OSRelease{ID: "debian", Family: platform.Debian, Pretty: "Debian"}, Runner: w.run, Pkgs: w.pkgs, Services: w.svcs, FW: w.fw}
	e, err := New(h, filepath.Join(root, "state"))
	if err != nil {
		t.Fatal(err)
	}
	e.Root = filepath.Join(root, "fs")
	w.e = e
	w.write(t, "/etc/samba/smb.conf", "[global]\n   workgroup = WORKGROUP\n")
	return w
}

func (w *world) write(t *testing.T, p, s string) {
	t.Helper()
	full := filepath.Join(w.root, "fs", p)
	os.MkdirAll(filepath.Dir(full), 0o755)
	if err := os.WriteFile(full, []byte(s), 0o644); err != nil {
		t.Fatal(err)
	}
}

func (w *world) read(p string) (string, bool) {
	b, err := os.ReadFile(filepath.Join(w.root, "fs", p))
	return string(b), err == nil
}

// snapshot captures every file under the fake root plus package/service/firewall state.
func (w *world) snapshot() string {
	var out []string
	filepath.Walk(filepath.Join(w.root, "fs"), func(p string, info os.FileInfo, err error) error {
		if err == nil {
			rel, _ := filepath.Rel(w.root, p)
			if info.IsDir() {
				out = append(out, "d "+rel)
			} else {
				b, _ := os.ReadFile(p)
				out = append(out, "f "+rel+" "+string(b))
			}
		}
		return nil
	})
	for k := range w.pkgs.set {
		out = append(out, "pkg "+k)
	}
	for k, v := range w.svcs.st {
		if v.Enabled || v.Active {
			out = append(out, "svc "+k)
		}
	}
	for k := range w.fw.open {
		out = append(out, "port "+string(k))
	}
	sort.Strings(out)
	return strings.Join(out, "\n")
}

func sharePlan(name string, fail bool) Plan {
	steps := []Step{
		{Title: "packages", Do: func(ctx context.Context, tx *Tx) error { return tx.NeedPackages(ctx, platform.PkgSamba) }},
		{Title: "include", Do: func(ctx context.Context, tx *Tx) error {
			return tx.EnsureLine("/etc/samba/smb.conf", "include = /etc/samba/haznedar.conf", "[global]")
		}},
		{Title: "folder", Do: func(ctx context.Context, tx *Tx) error { return tx.Mkdir("/srv/haznedar/"+name, 0o770) }},
		{Title: "config", Do: func(ctx context.Context, tx *Tx) error {
			return tx.WriteFile("/etc/samba/haznedar.d/"+name+".conf", []byte("["+name+"]\n"), FileOpts{Reload: []string{"smbd"}})
		}},
		{Title: "service", Do: func(ctx context.Context, tx *Tx) error { return tx.NeedService(ctx, "smbd") }},
		{Title: "firewall", Do: func(ctx context.Context, tx *Tx) error { return tx.NeedPorts(ctx, "445/tcp") }},
	}
	if fail {
		steps = append(steps, Step{Title: "verify", Do: func(context.Context, *Tx) error { return errors.New("testparm said no") }})
	}
	return Plan{Title: "share " + name, Owner: "share:" + name, Steps: steps}
}

func TestFailedPlanLeavesNoTrace(t *testing.T) {
	w := newWorld(t)
	w.svcs.st["smbd"] = platform.ServiceState{Exists: true}
	before := w.snapshot()
	var events []Event
	res := w.e.Apply(context.Background(), sharePlan("media", true), func(e Event) { events = append(events, e) })
	if res.OK || res.FailedStep != "verify" {
		t.Fatalf("result %+v", res)
	}
	if len(res.RollbackErrors) != 0 {
		t.Fatalf("rollback errors %v", res.RollbackErrors)
	}
	if after := w.snapshot(); after != before {
		t.Fatalf("system changed after a failed plan:\nbefore:\n%s\nafter:\n%s", before, after)
	}
	if n := len(w.e.Ledger.Records(nil)); n != 0 {
		t.Fatalf("%d records left", n)
	}
	if events[len(events)-1].Status != PlanFailed {
		t.Fatalf("last event %+v", events[len(events)-1])
	}
}

func TestSharedResourcesAreReferenceCounted(t *testing.T) {
	w := newWorld(t)
	w.svcs.st["smbd"] = platform.ServiceState{Exists: true}
	before := w.snapshot()
	ctx := context.Background()
	for _, n := range []string{"media", "docs"} {
		if res := w.e.Apply(ctx, sharePlan(n, false), nil); !res.OK {
			t.Fatalf("%s: %+v", n, res)
		}
	}
	if !w.pkgs.set["samba"] || !w.pkgs.set["tdb-tools"] || !w.svcs.st["smbd"].Active || !w.fw.open["445/tcp"] {
		t.Fatal("share plan did not install, start and open")
	}
	conf, _ := w.read("/etc/samba/smb.conf")
	if strings.Count(conf, "include = /etc/samba/haznedar.conf") != 1 || !strings.HasPrefix(conf, "[global]\ninclude") {
		t.Fatalf("smb.conf: %q", conf)
	}
	if errs := w.e.RemoveOwner(ctx, "share:media"); len(errs) != 0 {
		t.Fatal(errs)
	}
	if !w.pkgs.set["samba"] || !w.svcs.st["smbd"].Active || !w.fw.open["445/tcp"] {
		t.Fatal("removing one share took away what the other still needs")
	}
	if _, ok := w.read("/etc/samba/haznedar.d/media.conf"); ok {
		t.Fatal("media.conf left behind")
	}
	if errs := w.e.RemoveOwner(ctx, "share:docs"); len(errs) != 0 {
		t.Fatal(errs)
	}
	if after := w.snapshot(); after != before {
		t.Fatalf("not clean after removing both shares:\nbefore:\n%s\nafter:\n%s", before, after)
	}
}

func TestUninstallKeepsUserDataAndAdminChanges(t *testing.T) {
	w := newWorld(t)
	w.svcs.st["smbd"] = platform.ServiceState{Exists: true}
	w.pkgs.set["samba"] = true // the admin had Samba before Haznedar
	ctx := context.Background()
	if res := w.e.Apply(ctx, sharePlan("media", false), nil); !res.OK {
		t.Fatal(res)
	}
	w.write(t, "/srv/haznedar/media/holiday.jpg", "precious")
	w.write(t, "/etc/samba/haznedar.d/media.conf", "[media]\n# tuned by the admin\n")
	pool := Plan{Title: "pool", Owner: "pool:tank", Steps: []Step{{Title: "create", Do: func(ctx context.Context, tx *Tx) error {
		return tx.Exec(ctx, "create pool tank", []string{"zpool", "create", "tank", "sdb"}, []string{"zpool", "destroy", "tank"}, true)
	}}}}
	if res := w.e.Apply(ctx, pool, nil); !res.OK {
		t.Fatal(res)
	}
	errs := w.e.Uninstall(ctx)
	if len(errs) != 0 {
		t.Fatal(errs)
	}
	if w.run.Called("zpool destroy tank") {
		t.Fatal("uninstall destroyed a pool")
	}
	if !w.pkgs.set["samba"] {
		t.Fatal("uninstall removed a package the admin had installed")
	}
	if s, _ := w.read("/srv/haznedar/media/holiday.jpg"); s != "precious" {
		t.Fatal("user file touched")
	}
	if s, ok := w.read("/etc/samba/haznedar.d/media.conf.haznedar-save"); !ok || !strings.Contains(s, "tuned") {
		t.Fatal("admin's edit of a Haznedar file was not saved")
	}
	if conf, _ := w.read("/etc/samba/smb.conf"); strings.Contains(conf, "haznedar") {
		t.Fatalf("include line left: %q", conf)
	}
	if w.fw.open["445/tcp"] || w.svcs.st["smbd"].Enabled {
		t.Fatal("port or service left")
	}
}

func TestPackageNeededByUserLaterIsKept(t *testing.T) {
	w := newWorld(t)
	w.svcs.st["smbd"] = platform.ServiceState{Exists: true}
	ctx := context.Background()
	w.e.Apply(ctx, sharePlan("media", false), nil)
	w.pkgs.block["samba"] = true
	if errs := w.e.Uninstall(ctx); len(errs) != 0 {
		t.Fatal(errs)
	}
	if !w.pkgs.set["samba"] {
		t.Fatal("package removed although something depends on it")
	}
	if n := len(w.e.Ledger.Records(nil)); n != 0 {
		t.Fatalf("%d records left after uninstall", n)
	}
}

func TestRecoverRollsBackInterruptedTransaction(t *testing.T) {
	w := newWorld(t)
	before := w.snapshot()
	// Simulate a crash: a transaction starts, changes a file, and never ends.
	id, _ := w.e.Ledger.beginTx("crashy", "share:x")
	tx := &Tx{e: w.e, id: id, owner: "share:x", notes: new([]string)}
	if err := tx.WriteFile("/etc/samba/smb.conf", []byte("broken"), FileOpts{}); err != nil {
		t.Fatal(err)
	}
	if err := tx.Mkdir("/srv/x/y", 0o755); err != nil {
		t.Fatal(err)
	}
	// A new engine (the daemon restarting) loads the ledger and recovers.
	e2, err := New(w.e.Host, filepath.Join(w.root, "state"))
	if err != nil {
		t.Fatal(err)
	}
	e2.Root = w.e.Root
	if errs := e2.Recover(context.Background()); len(errs) != 0 {
		t.Fatal(errs)
	}
	if after := w.snapshot(); after != before {
		t.Fatalf("crash not rolled back:\n%s\n---\n%s", before, after)
	}
}

func TestPanicInStepIsRolledBack(t *testing.T) {
	w := newWorld(t)
	before := w.snapshot()
	p := Plan{Title: "p", Owner: "o", Steps: []Step{
		{Title: "a", Do: func(ctx context.Context, tx *Tx) error { return tx.WriteFile("/etc/x.conf", []byte("x"), FileOpts{}) }},
		{Title: "b", Do: func(context.Context, *Tx) error { var m map[string]int; m["boom"]++; return nil }},
	}}
	res := w.e.Apply(context.Background(), p, nil)
	if res.OK || !strings.Contains(res.Error, "internal error") {
		t.Fatalf("%+v", res)
	}
	if w.snapshot() != before {
		t.Fatal("panic left changes")
	}
}

func TestDamagedLedgerIsNotReplaced(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "ledger.json"), []byte("{not json"), 0o600)
	if _, err := OpenLedger(dir); err == nil {
		t.Fatal("damaged ledger accepted")
	}
	b, _ := os.ReadFile(filepath.Join(dir, "ledger.json"))
	if string(b) != "{not json" {
		t.Fatal("damaged ledger overwritten")
	}
}

func TestSnapshotOnlyRestoredOnRollback(t *testing.T) {
	w := newWorld(t)
	w.write(t, "/var/lib/tool/counter", "1")
	bump := func(fail bool) Plan {
		return Plan{Title: "bump", Owner: "o", Steps: []Step{{Title: "bump", Do: func(ctx context.Context, tx *Tx) error {
			if err := tx.Snapshot("/var/lib/tool/counter"); err != nil {
				return err
			}
			w.write(t, "/var/lib/tool/counter", "2")
			if fail {
				return errors.New("no")
			}
			return nil
		}}}}
	}
	w.e.Apply(context.Background(), bump(true), nil)
	if s, _ := w.read("/var/lib/tool/counter"); s != "1" {
		t.Fatalf("rollback did not restore: %q", s)
	}
	if res := w.e.Apply(context.Background(), bump(false), nil); !res.OK {
		t.Fatal(res)
	}
	if n := len(w.e.Ledger.Records(nil)); n != 0 {
		t.Fatalf("snapshot kept after commit: %d records", n)
	}
	w.e.Uninstall(context.Background())
	if s, _ := w.read("/var/lib/tool/counter"); s != "2" {
		t.Fatalf("uninstall restored a committed snapshot: %q", s)
	}
}

func TestPackageScriptChangesAreUndone(t *testing.T) {
	w := newWorld(t)
	w.write(t, "/etc/sysconfig/network/dhcp", "DHCLIENT_MODIFY_SMB_CONF=no\n")
	w.write(t, "/etc/admin.conf", "mine\n")
	before := w.snapshot()
	// The fake package manager runs "install scripts" that edit and create files in /etc.
	w.pkgs.deps["samba"] = nil
	scripts := func() {
		w.write(t, "/etc/sysconfig/network/dhcp", "DHCLIENT_MODIFY_SMB_CONF=yes\n")
		w.write(t, "/etc/samba/selinux-shares", "x\n")
	}
	p := Plan{Title: "p", Owner: "o", Steps: []Step{{Title: "pkg", Do: func(ctx context.Context, tx *Tx) error {
		err := tx.NeedPackages(ctx, platform.PkgSamba)
		return err
	}}}}
	w.pkgs.onInstall = scripts
	if res := w.e.Apply(context.Background(), p, nil); !res.OK {
		t.Fatal(res)
	}
	w.write(t, "/etc/admin.conf", "mine, edited later\n")
	before = strings.Replace(before, "mine\n", "mine, edited later\n", 1)
	w.e.Uninstall(context.Background())
	if after := w.snapshot(); after != before {
		t.Fatalf("script changes not undone:\n%s\n---\n%s", before, after)
	}
}

func TestZFSRepoKmod(t *testing.T) {
	in := "[zfs]\nname=OpenZFS for EL10 - dkms\nenabled=1\ngpgcheck=1\n\n[zfs-kmod]\nname=OpenZFS for EL10 - kmod\nenabled = 0\n\n[zfs-testing]\nenabled=0\n"
	out, ok := ZFSRepoKmod(in)
	want := "[zfs]\nname=OpenZFS for EL10 - dkms\nenabled=0\ngpgcheck=1\n\n[zfs-kmod]\nname=OpenZFS for EL10 - kmod\nenabled=1\n\n[zfs-testing]\nenabled=0\n"
	if !ok || out != want {
		t.Fatalf("got %q, %v", out, ok)
	}
	if _, ok := ZFSRepoKmod("[zfs]\nenabled=1\n"); ok {
		t.Fatal("a file without zfs-kmod must be refused")
	}
}

// An OnFailure command (mount again what a step unmounted for a moment) runs if its own
// transaction fails, and is gone once the transaction succeeds: removing the owner later must
// not run it (it once tried to mount a pool that was being destroyed).
func TestOnFailureOnlyForItsOwnTransaction(t *testing.T) {
	plan := func(fail bool) Plan {
		return Plan{Title: "quotas", Owner: "pool:data", Steps: []Step{{Title: "remount", Do: func(ctx context.Context, tx *Tx) error {
			if err := tx.OnFailure("mount pool data again", []string{"systemctl", "start", "srv-data.mount"}); err != nil {
				return err
			}
			if fail {
				return errors.New("no")
			}
			return nil
		}}}}
	}
	w := newWorld(t)
	w.e.Apply(context.Background(), plan(true), nil)
	if !w.run.Called("systemctl start srv-data.mount") {
		t.Fatal("not run on failure")
	}
	w = newWorld(t)
	if res := w.e.Apply(context.Background(), plan(false), nil); !res.OK {
		t.Fatal(res)
	}
	if n := len(w.e.Ledger.Records(nil)); n != 0 {
		t.Fatalf("%d records kept after success", n)
	}
	w.e.Uninstall(context.Background())
	if w.run.Called("systemctl start srv-data.mount") {
		t.Fatal("run after a successful transaction")
	}
}

// rpm turns a config file changed by other packages' scripts into FILE.rpmsave when its
// package goes; when the file did not exist before the install, the copy goes too.
func TestRpmsaveOfInstalledFileIsRemoved(t *testing.T) {
	w := newWorld(t)
	w.pkgs.deps["samba"] = nil
	w.pkgs.onInstall = func() { w.write(t, "/etc/xml/catalog", "catalog with entries\n") }
	p := Plan{Title: "p", Owner: "o", Steps: []Step{{Title: "pkg", Do: func(ctx context.Context, tx *Tx) error {
		return tx.NeedPackages(ctx, platform.PkgSamba)
	}}}}
	if res := w.e.Apply(context.Background(), p, nil); !res.OK {
		t.Fatal(res)
	}
	removed := false
	w.pkgs.onRemove = func() {
		// The removal script takes its entries out first; rpm then keeps the file.
		w.write(t, "/etc/xml/catalog", "catalog\n")
		removed = os.Rename(filepath.Join(w.root, "fs/etc/xml/catalog"), filepath.Join(w.root, "fs/etc/xml/catalog.rpmsave")) == nil
	}
	w.e.Uninstall(context.Background())
	if _, err := os.Stat(filepath.Join(w.root, "fs/etc/xml/catalog.rpmsave")); err == nil {
		t.Fatal("catalog.rpmsave left behind")
	}
	if !removed {
		t.Fatal("the package was not removed")
	}
}

// openSUSE's nss-mdns creates /etc/nsswitch.conf when installed and edits it again when
// removed: the file is still Haznedar's to remove.
func TestFileChangedByRemovalScriptsIsRemoved(t *testing.T) {
	w := newWorld(t)
	before := w.snapshot()
	w.pkgs.deps["samba"] = nil
	w.pkgs.onInstall = func() { w.write(t, "/etc/nsswitch.conf", "hosts: files mdns_minimal dns\n") }
	p := Plan{Title: "p", Owner: "o", Steps: []Step{{Title: "pkg", Do: func(ctx context.Context, tx *Tx) error {
		return tx.NeedPackages(ctx, platform.PkgSamba)
	}}}}
	if res := w.e.Apply(context.Background(), p, nil); !res.OK {
		t.Fatal(res)
	}
	w.pkgs.onRemove = func() {
		// nss-mdns-config --disable: cp -a nsswitch.conf nsswitch.confbak, then edit.
		w.write(t, "/etc/nsswitch.confbak", "hosts: files mdns_minimal dns\n")
		w.write(t, "/etc/nsswitch.conf", "hosts: files dns\n")
	}
	w.e.Uninstall(context.Background())
	if after := w.snapshot(); after != before {
		t.Fatalf("not as before:\n%s\n---\n%s", before, after)
	}
}

// A FILEbak that was there before the install is the admin's, even with the same content.
func TestAdminsBakStays(t *testing.T) {
	w := newWorld(t)
	w.write(t, "/etc/nsswitch.confbak", "hosts: files mdns_minimal dns\n")
	w.pkgs.deps["samba"] = nil
	w.pkgs.onInstall = func() { w.write(t, "/etc/nsswitch.conf", "hosts: files mdns_minimal dns\n") }
	p := Plan{Title: "p", Owner: "o", Steps: []Step{{Title: "pkg", Do: func(ctx context.Context, tx *Tx) error {
		return tx.NeedPackages(ctx, platform.PkgSamba)
	}}}}
	if res := w.e.Apply(context.Background(), p, nil); !res.OK {
		t.Fatal(res)
	}
	w.pkgs.onRemove = func() { w.write(t, "/etc/nsswitch.conf", "hosts: files dns\n") }
	w.e.Uninstall(context.Background())
	if s, _ := w.read("/etc/nsswitch.confbak"); s != "hosts: files mdns_minimal dns\n" {
		t.Fatalf("admin's backup touched: %q", s)
	}
}

// A file the admin changed after the install is left alone, removal scripts or not.
func TestAdminEditedFileStays(t *testing.T) {
	w := newWorld(t)
	w.pkgs.deps["samba"] = nil
	w.pkgs.onInstall = func() { w.write(t, "/etc/nsswitch.conf", "hosts: files mdns_minimal dns\n") }
	p := Plan{Title: "p", Owner: "o", Steps: []Step{{Title: "pkg", Do: func(ctx context.Context, tx *Tx) error {
		return tx.NeedPackages(ctx, platform.PkgSamba)
	}}}}
	if res := w.e.Apply(context.Background(), p, nil); !res.OK {
		t.Fatal(res)
	}
	w.write(t, "/etc/nsswitch.conf", "hosts: files mdns_minimal dns wins\n")
	w.pkgs.onRemove = func() { w.write(t, "/etc/nsswitch.conf", "hosts: files dns wins\n") }
	w.e.Uninstall(context.Background())
	if s, _ := w.read("/etc/nsswitch.conf"); s != "hosts: files dns wins\n" {
		t.Fatalf("admin's file touched: %q", s)
	}
}

// A shared resource's own later edit (zfs.repo switched to the kmod repository after
// zfs-release is installed) is undone with it when nothing needs it any more, before the
// package goes; otherwise rpm keeps the edited file as .rpmsave.
func TestSharedOwnersLaterChangesGoWithIt(t *testing.T) {
	w := newWorld(t)
	before := w.snapshot()
	w.pkgs.deps["samba"] = nil
	w.pkgs.onInstall = func() { w.write(t, "/etc/yum.repos.d/zfs.repo", "[zfs]\nenabled=1\n") }
	p := Plan{Title: "pool", Owner: "pool:data", Steps: []Step{{Title: "repo", Do: func(ctx context.Context, tx *Tx) error {
		if err := tx.NeedPackages(ctx, platform.PkgSamba); err != nil {
			return err
		}
		return tx.As("shared:pkg:samba").WriteFile("/etc/yum.repos.d/zfs.repo", []byte("[zfs]\nenabled=0\n"), FileOpts{})
	}}}}
	if res := w.e.Apply(context.Background(), p, nil); !res.OK {
		t.Fatal(res)
	}
	var atRemoval string
	w.pkgs.onRemove = func() { atRemoval, _ = w.read("/etc/yum.repos.d/zfs.repo") }
	w.e.RemoveOwner(context.Background(), "pool:data")
	if atRemoval != "[zfs]\nenabled=1\n" {
		t.Fatalf("package removed while the file was still edited: %q", atRemoval)
	}
	if n := len(w.e.Ledger.Records(nil)); n != 0 {
		t.Fatalf("%d records left", n)
	}
	_ = before
}

// A package takes over the program from install.sh: the copy in /usr/local/bin goes, the
// other files of the same owner stay recorded.
func TestUndoFileUndoesOnlyThatFile(t *testing.T) {
	w := newWorld(t)
	before := w.snapshot()
	ctx := context.Background()
	write := func(p string) Step {
		return Step{Title: p, Do: func(ctx context.Context, tx *Tx) error { return tx.WriteFile(p, []byte("x"), FileOpts{}) }}
	}
	if res := w.e.Apply(ctx, Plan{Title: "install", Owner: "core", Steps: []Step{write("/usr/local/bin/haznedar"), write("/etc/pam.d/haznedar")}}, nil); !res.OK {
		t.Fatal(res)
	}
	res := w.e.Apply(ctx, Plan{Title: "packaged", Owner: "core", Steps: []Step{{Title: "drop", Do: func(ctx context.Context, tx *Tx) error {
		return tx.UndoFile(ctx, "/usr/local/bin/haznedar")
	}}}}, nil)
	if !res.OK {
		t.Fatal(res)
	}
	if _, ok := w.read("/usr/local/bin/haznedar"); ok {
		t.Fatal("the copy is still there")
	}
	if _, ok := w.read("/etc/pam.d/haznedar"); !ok {
		t.Fatal("another file of the owner was undone")
	}
	if errs := w.e.Uninstall(ctx); len(errs) != 0 {
		t.Fatal(errs)
	}
	if after := w.snapshot(); after != before {
		t.Fatalf("not clean:\n%s\n---\n%s", before, after)
	}
}

// A path with ".." or a relative path is refused before anything is written or recorded.
func TestTraversalIsRefused(t *testing.T) {
	w := newWorld(t)
	before := w.snapshot()
	ctx := context.Background()
	for _, p := range []string{"/srv/pool/../../etc/passwd", "etc/x", "/srv/a/..", "../x"} {
		for name, do := range map[string]func(*Tx) error{
			"write":    func(tx *Tx) error { return tx.WriteFile(p, []byte("x"), FileOpts{}) },
			"mkdir":    func(tx *Tx) error { return tx.Mkdir(p, 0o755) },
			"line":     func(tx *Tx) error { return tx.EnsureLine(p, "x", "") },
			"snapshot": func(tx *Tx) error { return tx.Snapshot(p) },
			"create":   func(tx *Tx) error { return tx.WillCreate(p) },
			"preserve": func(tx *Tx) error { return tx.Preserve("k", p) },
		} {
			res := w.e.Apply(ctx, Plan{Title: name, Owner: "o", Steps: []Step{{Title: name, Do: func(ctx context.Context, tx *Tx) error { return do(tx) }}}}, nil)
			if res.OK || !strings.Contains(res.Error, "refusing the path") {
				t.Fatalf("%s %q: %+v", name, p, res)
			}
		}
	}
	if after := w.snapshot(); after != before {
		t.Fatalf("something was written:\n%s\n---\n%s", before, after)
	}
}

// A change that cannot be undone stops the uninstall before Haznedar's own installation is
// undone: the program stays, to run the uninstall again once the problem is fixed (found in the
// lab, where a failed domain join left a "realm leave" that could not run).
func TestUninstallKeepsTheProgramWhenSomethingCannotBeUndone(t *testing.T) {
	w := newWorld(t)
	w.e.Last = "core"
	ctx := context.Background()
	core := Plan{Title: "install", Owner: "core", Steps: []Step{{Title: "program", Do: func(ctx context.Context, tx *Tx) error {
		return tx.WriteFile("/usr/local/bin/haznedar", []byte("binary"), FileOpts{Mode: 0o755})
	}}}}
	if res := w.e.Apply(ctx, core, nil); !res.OK {
		t.Fatal(res)
	}
	join := Plan{Title: "join", Owner: "service:directory", Steps: []Step{{Title: "join", Do: func(ctx context.Context, tx *Tx) error {
		return tx.Exec(ctx, "leave the domain", []string{"realm", "join", "lab.test"}, []string{"realm", "leave", "lab.test"}, false)
	}}}}
	if res := w.e.Apply(ctx, join, nil); !res.OK {
		t.Fatal(res)
	}
	w.run.Fail["realm leave lab.test"] = errors.New("no such realm")
	if errs := w.e.Uninstall(ctx); len(errs) != 1 {
		t.Fatalf("errors %v", errs)
	}
	if _, ok := w.read("/usr/local/bin/haznedar"); !ok {
		t.Fatal("the program was removed although a change is still recorded")
	}
	delete(w.run.Fail, "realm leave lab.test")
	if errs := w.e.Uninstall(ctx); len(errs) != 0 {
		t.Fatal(errs)
	}
	if _, ok := w.read("/usr/local/bin/haznedar"); ok {
		t.Fatal("the program stayed after a clean uninstall")
	}
	if n := len(w.e.Ledger.Records(nil)); n != 0 {
		t.Fatalf("%d records left", n)
	}
}

// A package trigger that writes under /usr/local (fontconfig's .uuid, Ubuntu 22.04) is undone
// with the package, the directory it created included; the admin's own files there stay.
func TestUsrLocalChangesOfPackagesAreUndone(t *testing.T) {
	w := newWorld(t)
	w.write(t, "/usr/local/bin/admin-tool", "mine\n")
	w.pkgs.deps["samba"] = nil
	w.pkgs.onInstall = func() { w.write(t, "/usr/local/share/fonts/.uuid", "1234\n") }
	p := Plan{Title: "p", Owner: "o", Steps: []Step{{Title: "pkg", Do: func(ctx context.Context, tx *Tx) error {
		return tx.NeedPackages(ctx, platform.PkgSamba)
	}}}}
	if res := w.e.Apply(context.Background(), p, nil); !res.OK {
		t.Fatal(res)
	}
	w.e.Uninstall(context.Background())
	for _, gone := range []string{"/usr/local/share/fonts/.uuid", "/usr/local/share/fonts", "/usr/local/share"} {
		if _, err := os.Stat(filepath.Join(w.root, "fs", gone)); err == nil {
			t.Fatalf("%s left", gone)
		}
	}
	if s, ok := w.read("/usr/local/bin/admin-tool"); !ok || s != "mine\n" {
		t.Fatal("the admin's file was touched")
	}
}
