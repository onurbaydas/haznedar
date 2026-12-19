// SPDX-License-Identifier: AGPL-3.0-or-later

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

func realmdWorld(t *testing.T, family platform.Family) (string, *sysrun.Fake, *engine.Engine) {
	t.Helper()
	root := t.TempDir()
	r := sysrun.NewFake()
	r.Responses["dpkg -L libnss-winbind"] = sysrun.Result{Stdout: "/.\n/lib/x86_64-linux-gnu/libnss_winbind.so.2\n"}
	r.Responses["dpkg -L libpam-winbind"] = sysrun.Result{Stdout: "/lib/x86_64-linux-gnu/security/pam_winbind.so\n/usr/share/man\n"}
	e, err := engine.New(&platform.Host{OS: platform.OSRelease{ID: "debian", Family: family}, Runner: r}, filepath.Join(root, "state"))
	if err != nil {
		t.Fatal(err)
	}
	e.Root = root
	return root, r, e
}

func applyRealmd(t *testing.T, e *engine.Engine) {
	t.Helper()
	res := e.Apply(context.Background(), engine.Plan{Title: "join", Owner: "service:directory", Steps: []engine.Step{{Title: "realmd", Do: realmdPaths}}}, nil)
	if !res.OK {
		t.Fatalf("%+v", res)
	}
}

// Without PackageKit, realmd on Debian is told which files show the winbind modules are there;
// the file goes when the server leaves the domain.
func TestRealmdPathsWithoutPackageKit(t *testing.T) {
	root, _, e := realmdWorld(t, platform.Debian)
	applyRealmd(t, e)
	got, err := os.ReadFile(root + "/etc/realmd.conf")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"[winbind-packages]", "libnss-winbind = /lib/x86_64-linux-gnu/libnss_winbind.so.2", "libpam-winbind = /lib/x86_64-linux-gnu/security/pam_winbind.so"} {
		if !strings.Contains(string(got), want) {
			t.Fatalf("missing %q in\n%s", want, got)
		}
	}
	if errs := e.RemoveOwner(context.Background(), "service:directory"); len(errs) > 0 {
		t.Fatal(errs)
	}
	if _, err := os.Stat(root + "/etc/realmd.conf"); err == nil {
		t.Fatal("/etc/realmd.conf stayed")
	}
}

// With PackageKit, with the admin's own realmd.conf, or on another family, nothing is written.
func TestRealmdPathsLeftAlone(t *testing.T) {
	root, _, e := realmdWorld(t, platform.Debian)
	if err := os.MkdirAll(filepath.Dir(root+packageKitService), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(root+packageKitService, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	applyRealmd(t, e)
	if _, err := os.Stat(root + "/etc/realmd.conf"); err == nil {
		t.Fatal("written although PackageKit is there")
	}

	root, _, e = realmdWorld(t, platform.Debian)
	if err := os.MkdirAll(root+"/etc", 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(root+"/etc/realmd.conf", []byte("[active-directory]\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	applyRealmd(t, e)
	if got, _ := os.ReadFile(root + "/etc/realmd.conf"); string(got) != "[active-directory]\n" {
		t.Fatalf("the admin's file changed: %q", got)
	}

	root, _, e = realmdWorld(t, platform.RHEL)
	applyRealmd(t, e)
	if _, err := os.Stat(root + "/etc/realmd.conf"); err == nil {
		t.Fatal("written on RHEL")
	}
}

// sssd.conf names the system's CA bundle, so the admin's CA in the system trust is used.
func TestSSSDConfigNamesTheCABundle(t *testing.T) {
	root := t.TempDir()
	if got := systemCABundle(root); got != "" {
		t.Fatalf("found %q in an empty root", got)
	}
	if err := os.MkdirAll(root+"/etc/pki/tls/certs", 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(root+"/etc/pki/tls/certs/ca-bundle.crt", nil, 0o644); err != nil {
		t.Fatal(err)
	}
	ca := systemCABundle(root)
	if ca != "/etc/pki/tls/certs/ca-bundle.crt" {
		t.Fatalf("bundle %q", ca)
	}
	conf := SSSDConfig(&Directory{Kind: "ldap", URI: "ldaps://dc", BaseDN: "dc=lab,dc=test"}, ca)
	if !strings.Contains(conf, "ldap_tls_cacert = /etc/pki/tls/certs/ca-bundle.crt\n") {
		t.Fatalf("sssd.conf:\n%s", conf)
	}
	if strings.Contains(SSSDConfig(&Directory{Kind: "ldap"}, ""), "ldap_tls_cacert") {
		t.Fatal("cacert without a bundle")
	}
}
