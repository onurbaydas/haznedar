package users

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/onurbaydas/haznedar/internal/engine"
	"github.com/onurbaydas/haznedar/internal/platform"
	"github.com/onurbaydas/haznedar/internal/sysrun"
)

const passwd = `root:x:0:0:root:/root:/bin/bash
# a comment
daemon:x:1:1:daemon:/usr/sbin:/usr/sbin/nologin

alice:x:1000:1000:Alice Smith,,,:/home/alice:/bin/bash
bob:x:1001:1001::/nonexistent:/usr/sbin/nologin
nobody:x:65534:65534:nobody:/nonexistent:/usr/sbin/nologin
broken:x
`

const group = `root:x:0:
sudo:x:27:alice
alice:x:1000:
media:x:1002:alice,bob
nogroup:x:65534:
backup-ops:x:998:bob
`

func useDB(t *testing.T) {
	t.Helper()
	dir := t.TempDir()
	p, g := filepath.Join(dir, "passwd"), filepath.Join(dir, "group")
	if err := os.WriteFile(p, []byte(passwd), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(g, []byte(group), 0o644); err != nil {
		t.Fatal(err)
	}
	oldP, oldG := passwdPath, groupPath
	passwdPath, groupPath = p, g
	t.Cleanup(func() { passwdPath, groupPath = oldP, oldG })
}

func TestValidName(t *testing.T) {
	for _, n := range []string{"alice", "_svc", "a", "web-team", "user_1", strings.Repeat("a", 32)} {
		if err := ValidName(n); err != nil {
			t.Errorf("%q refused: %v", n, err)
		}
	}
	for _, n := range []string{"", "Alice", "1abc", "-x", "a b", "a:b", "a/b", "../x", "é", strings.Repeat("a", 33), "a\n"} {
		if ValidName(n) == nil {
			t.Errorf("%q accepted", n)
		}
	}
}

func TestReadDBSkipsCommentsAndBlankLines(t *testing.T) {
	useDB(t)
	rows := readDB(passwdPath)
	if len(rows) != 6 || rows[0][0] != "root" || rows[2][0] != "alice" {
		t.Fatalf("%q", rows)
	}
	if readDB("/nonexistent/passwd") != nil {
		t.Fatal("a missing file gave rows")
	}
}

func TestList(t *testing.T) {
	useDB(t)
	r := sysrun.NewFake()
	r.Responses["pdbedit -L"] = sysrun.Result{Stdout: "alice:1000:Alice Smith\n"}
	us, gs := List(context.Background(), r, map[string]bool{"user:bob": true, "group:backup-ops": true})
	var names []string
	for _, u := range us {
		names = append(names, u.Name)
	}
	// Ordinary users and root; daemon (system) and nobody (65534) are left out, as is the broken line.
	if strings.Join(names, ",") != "alice,bob,root" {
		t.Fatalf("users %v", names)
	}
	alice, bob, root := us[0], us[1], us[2]
	if alice.FullName != "Alice Smith" || !alice.SMB || alice.Managed || strings.Join(alice.Groups, ",") != "sudo,media" {
		t.Errorf("alice %+v", alice)
	}
	if !bob.Managed || bob.SMB || bob.Shell != "/usr/sbin/nologin" {
		t.Errorf("bob %+v", bob)
	}
	if !root.System {
		t.Errorf("root %+v", root)
	}
	var gnames []string
	for _, g := range gs {
		gnames = append(gnames, g.Name)
	}
	// Ordinary groups and managed ones (backup-ops has a system GID but Haznedar made it).
	if strings.Join(gnames, ",") != "alice,backup-ops,media" {
		t.Fatalf("groups %v", gnames)
	}
	if strings.Join(gs[2].Members, ",") != "alice,bob" || !gs[1].Managed {
		t.Errorf("groups %+v", gs)
	}
}

func TestExists(t *testing.T) {
	useDB(t)
	if !Exists("alice") || Exists("carol") || !GroupExists("media") || GroupExists("alice2") {
		t.Fatal("Exists")
	}
}

type pkgs struct{ set map[string]bool }

func (p *pkgs) Name() string { return "fake" }
func (p *pkgs) InstalledSet(context.Context) (map[string]bool, error) {
	c := map[string]bool{}
	for k, v := range p.set {
		c[k] = v
	}
	return c, nil
}
func (p *pkgs) Install(_ context.Context, n []string) error {
	for _, x := range n {
		p.set[x] = true
	}
	return nil
}
func (p *pkgs) CanRemove(context.Context, []string) error { return nil }
func (p *pkgs) Remove(_ context.Context, n []string) error {
	for _, x := range n {
		delete(p.set, x)
	}
	return nil
}

type svcs struct{}

func (svcs) Name() string { return "fake" }
func (svcs) State(context.Context, string) (platform.ServiceState, error) {
	return platform.ServiceState{}, nil
}
func (svcs) Enable(context.Context, string, bool) error      { return nil }
func (svcs) Disable(context.Context, string, bool) error     { return nil }
func (svcs) Restart(context.Context, string) error           { return nil }
func (svcs) Reload(context.Context, string) error            { return nil }
func (svcs) Stop(context.Context, string) error              { return nil }
func (svcs) Start(context.Context, string) error             { return nil }
func (svcs) DaemonReload(context.Context) error              { return nil }
func (svcs) StopOrphans(context.Context) error               { return nil }
func (svcs) Active(context.Context) (map[string]bool, error) { return map[string]bool{}, nil }

func newEngine(t *testing.T) (*engine.Engine, *sysrun.Fake) {
	t.Helper()
	dir := t.TempDir()
	r := sysrun.NewFake()
	h := &platform.Host{OS: platform.OSRelease{ID: "debian", Family: platform.Debian}, Runner: r, Pkgs: &pkgs{set: map[string]bool{}}, Services: svcs{}}
	e, err := engine.New(h, filepath.Join(dir, "state"))
	if err != nil {
		t.Fatal(err)
	}
	e.Root = filepath.Join(dir, "fs")
	if err := os.MkdirAll(filepath.Join(e.Root, "etc"), 0o755); err != nil {
		t.Fatal(err)
	}
	return e, r
}

func TestCreatePlanAndUndo(t *testing.T) {
	useDB(t)
	e, r := newEngine(t)
	ctx := context.Background()
	res := e.Apply(ctx, CreatePlan(Request{Name: "carol", FullName: "Carol: Ops", Password: "s3cret", Groups: []string{"media"}}), nil)
	if !res.OK {
		t.Fatalf("%+v", res)
	}
	for _, want := range []string{"useradd -M -s /bin/false -c Carol  Ops -G media carol", "chpasswd", "smbpasswd -s -a carol"} {
		if !r.Called(want) {
			t.Errorf("did not run %q; ran %q", want, r.Calls)
		}
	}
	for _, c := range r.Calls {
		if strings.Contains(c, "s3cret") {
			t.Fatalf("the password is in a command line: %q", c)
		}
	}
	r.Calls = nil
	if errs := e.RemoveOwner(ctx, Owner("carol")); len(errs) > 0 {
		t.Fatal(errs)
	}
	joined := strings.Join(r.Calls, "\n")
	if !strings.Contains(joined, "smbpasswd -x carol") || !strings.Contains(joined, "userdel") {
		t.Fatalf("undo ran %q", r.Calls)
	}
	if strings.Index(joined, "smbpasswd -x carol") > strings.Index(joined, "userdel") {
		t.Fatal("the account went before its Samba entry")
	}
}

func TestCreatePlanRefusesExistingUser(t *testing.T) {
	useDB(t)
	e, r := newEngine(t)
	if res := e.Apply(context.Background(), CreatePlan(Request{Name: "alice", Password: "x"}), nil); res.OK {
		t.Fatal("created a user that exists")
	}
	for _, c := range r.Calls {
		if strings.HasPrefix(c, "useradd") || strings.HasPrefix(c, "chpasswd") {
			t.Fatalf("ran %q", c)
		}
	}
}

// A user Haznedar did not create gets a Samba password recorded for undo only the first time,
// and its account is never deleted.
func TestPasswordPlanOfForeignUser(t *testing.T) {
	useDB(t)
	e, r := newEngine(t)
	ctx := context.Background()
	if res := e.Apply(ctx, PasswordPlan("alice", "pw"), nil); !res.OK {
		t.Fatalf("%+v", res)
	}
	r.Calls = nil
	_ = e.RemoveOwner(ctx, Owner("alice"))
	joined := strings.Join(r.Calls, "\n")
	if !strings.Contains(joined, "smbpasswd -x alice") || strings.Contains(joined, "userdel") {
		t.Fatalf("undo ran %q", r.Calls)
	}

	e2, r2 := newEngine(t)
	r2.Responses["pdbedit -L"] = sysrun.Result{Stdout: "alice:1000:\n"}
	if res := e2.Apply(ctx, PasswordPlan("alice", "pw"), nil); !res.OK {
		t.Fatalf("%+v", res)
	}
	r2.Calls = nil
	_ = e2.RemoveOwner(ctx, Owner("alice"))
	if strings.Contains(strings.Join(r2.Calls, "\n"), "smbpasswd -x") {
		t.Fatalf("removed a Samba entry that was there before: %q", r2.Calls)
	}
}

func TestGroupPlans(t *testing.T) {
	useDB(t)
	e, r := newEngine(t)
	ctx := context.Background()
	if res := e.Apply(ctx, CreateGroupPlan("ops", []string{"alice", "bob"}), nil); !res.OK {
		t.Fatalf("%+v", res)
	}
	if !r.Called("groupadd ops") || !r.Called("gpasswd -M alice,bob ops") {
		t.Fatalf("ran %q", r.Calls)
	}
	if res := e.Apply(ctx, CreateGroupPlan("media", nil), nil); res.OK {
		t.Fatal("created a group that exists")
	}
	if res := e.Apply(ctx, MembersPlan("ops", []string{"bob"}), nil); !res.OK || !r.Called("gpasswd -M bob ops") {
		t.Fatalf("%+v %q", res, r.Calls)
	}
	if res := e.Apply(ctx, GroupsPlan("bob", []string{"media", "ops"}), nil); !res.OK || !r.Called("usermod -G media,ops bob") {
		t.Fatalf("%+v %q", res, r.Calls)
	}
	r.Calls = nil
	_ = e.RemoveOwner(ctx, GroupOwner("ops"))
	if !r.Called("groupdel ops") {
		t.Fatalf("undo ran %q", r.Calls)
	}
}

// The undo script removes the account and only an empty mailbox of its own.
func TestUserUndoScript(t *testing.T) {
	argv := userUndo("carol")
	if argv[0] != "sh" || argv[len(argv)-1] != "carol" || strings.Contains(argv[2], "carol") {
		t.Fatalf("the name must be an argument, not part of the script: %q", argv)
	}
	if !strings.Contains(argv[2], `[ ! -s "$f" ]`) || !strings.Contains(argv[2], "|| exit 0") {
		t.Fatal("script lost its guards")
	}
}
