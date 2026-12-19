package services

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

func TestIncludesDropIns(t *testing.T) {
	for conf, want := range map[string]bool{
		"Include /etc/ssh/sshd_config.d/*.conf\nPort 22\n":                                   true,
		"# Include /etc/ssh/sshd_config.d/*.conf\n":                                          false,
		"Include /usr/etc/ssh/sshd_config.d/*.conf\n":                                        false,
		"Include /etc/ssh/sshd_config.d/*.conf\nInclude /usr/etc/ssh/sshd_config.d/*.conf\n": true,
		"include /etc/crypto-policies/back-ends/opensshserver.config\nPort 22\n":             false,
	} {
		if got := includesDropIns(conf); got != want {
			t.Errorf("%q: %v", conf, got)
		}
	}
}

func TestSSHDValue(t *testing.T) {
	if v := sshdValue("port 22\nchrootdirectory /srv/haznedar\n", "chrootdirectory"); v != "/srv/haznedar" {
		t.Error(v)
	}
	if v := sshdValue("Port 22\nChrootDirectory /srv/haznedar\n", "chrootdirectory"); v != "/srv/haznedar" {
		t.Error(v)
	}
	if v := sshdValue("port 22\n", "chrootdirectory"); v != "none" {
		t.Error(v)
	}
}

func TestPamStackHas(t *testing.T) {
	files := map[string]string{
		// Arch
		"/etc/pam.d/sshd":                "#%PAM-1.0\nauth      include   system-remote-login\naccount   include   system-remote-login\n",
		"/etc/pam.d/system-remote-login": "auth      include   system-login\n",
		"/etc/pam.d/system-login":        "auth       required   pam_shells.so\nauth       requisite  pam_nologin.so\n",
		// Debian
		"/usr/lib/pam.d/deb-sshd": "@include common-auth\naccount    required     pam_nologin.so\n",
		"/etc/pam.d/common-auth":  "auth\t[success=1 default=ignore]\tpam_unix.so nullok\nauth\trequisite\t\t\tpam_deny.so\n",
	}
	read := func(p string) ([]byte, error) {
		if s, ok := files[p]; ok {
			return []byte(s), nil
		}
		return nil, os.ErrNotExist
	}
	if !pamStackHas(read, "sshd", "pam_shells", 0) {
		t.Error("Arch: pam_shells not found")
	}
	if pamStackHas(read, "deb-sshd", "pam_shells", 0) {
		t.Error("Debian: pam_shells found")
	}
	if pamStackHas(read, "../etc/passwd", "pam_shells", 0) {
		t.Error("path in a service name")
	}
}

// On a system whose sshd checks /etc/shells (Arch), SFTP users get the SFTP-only shell, which
// alone is listed; turning SFTP off gives them their shell back and unlists it.
func TestSFTPShellUnderPamShells(t *testing.T) {
	root := t.TempDir()
	write := func(p, s string) {
		if err := os.MkdirAll(filepath.Dir(root+p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(root+p, []byte(s), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("/etc/pam.d/sshd", "auth include system-remote-login\n")
	write("/etc/pam.d/system-remote-login", "auth include system-login\n")
	write("/etc/pam.d/system-login", "auth required pam_shells.so\n")
	shells := "/bin/sh\n/bin/bash\n"
	write("/etc/shells", shells)
	write("/etc/passwd", "root:x:0:0::/root:/bin/bash\nann:x:1000:1000::/home/ann:/usr/bin/nologin\nben:x:1001:1001::/home/ben:/bin/bash\n")
	r := sysrun.NewFake()
	e, err := engine.New(&platform.Host{OS: platform.OSRelease{ID: "arch", Family: platform.Arch}, Runner: r}, filepath.Join(root, "state"))
	if err != nil {
		t.Fatal(err)
	}
	e.Root = root
	ctx := context.Background()
	res := e.Apply(ctx, engine.Plan{Title: "sftp", Owner: "service:sftp", Steps: []engine.Step{{Title: "shell", Do: func(ctx context.Context, tx *engine.Tx) error {
		return sftpShell(ctx, tx, []string{"ann", "ben"})
	}}}}, nil)
	if !res.OK {
		t.Fatalf("%+v", res)
	}
	if !r.Called("usermod -s "+SFTPShell+" ann") || r.Called("usermod -s "+SFTPShell+" ben") {
		t.Fatalf("ran %q", r.Calls)
	}
	got, _ := os.ReadFile(root + "/etc/shells")
	if string(got) != shells+SFTPShell+"\n" {
		t.Fatalf("/etc/shells:\n%s", got)
	}
	if st, err := os.Stat(root + SFTPShell); err != nil || st.Mode().Perm() != 0o755 {
		t.Fatalf("shell: %v %v", st, err)
	}
	r.Calls = nil
	if errs := e.RemoveOwner(ctx, "service:sftp"); len(errs) > 0 {
		t.Fatal(errs)
	}
	if !strings.Contains(strings.Join(r.Calls, "\n"), "/usr/bin/nologin") {
		t.Fatalf("old shell not restored: %q", r.Calls)
	}
	if got, _ := os.ReadFile(root + "/etc/shells"); string(got) != shells {
		t.Fatalf("/etc/shells after:\n%s", got)
	}
	if _, err := os.Stat(root + SFTPShell); err == nil {
		t.Fatal("the shell is still there")
	}
}

// Where sshd does not check /etc/shells, nothing changes.
func TestSFTPShellNotNeeded(t *testing.T) {
	root := t.TempDir()
	_ = os.MkdirAll(root+"/etc/pam.d", 0o755)
	_ = os.WriteFile(root+"/etc/pam.d/sshd", []byte("@include common-auth\n"), 0o644)
	_ = os.WriteFile(root+"/etc/passwd", []byte("ann:x:1000:1000::/home/ann:/usr/sbin/nologin\n"), 0o644)
	r := sysrun.NewFake()
	e, _ := engine.New(&platform.Host{OS: platform.OSRelease{ID: "debian", Family: platform.Debian}, Runner: r}, filepath.Join(root, "state"))
	e.Root = root
	res := e.Apply(context.Background(), engine.Plan{Title: "sftp", Owner: "service:sftp", Steps: []engine.Step{{Title: "shell", Do: func(ctx context.Context, tx *engine.Tx) error {
		return sftpShell(ctx, tx, []string{"ann"})
	}}}}, nil)
	if !res.OK || len(r.Calls) != 0 {
		t.Fatalf("%+v %q", res, r.Calls)
	}
}

func TestNSSWithSSS(t *testing.T) {
	in := "# comment\npasswd:         files systemd\ngroup:          files systemd\nshadow:         files\nhosts: files dns\n"
	want := "# comment\npasswd:         files systemd sss\ngroup:          files systemd sss\nshadow:         files\nhosts: files dns\n"
	if got := NSSWithSSS(in); got != want {
		t.Fatalf("%q", got)
	}
	if got := NSSWithSSS(want); got != want {
		t.Fatalf("added twice: %q", got)
	}
}
