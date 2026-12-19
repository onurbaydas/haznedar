package iscsi

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/onurbaydas/haznedar/internal/sysrun"
)

// A volume behind CHAP only has dynamic ACLs: targetcli says "(no open sessions)" and the
// kernel's dynamic_sessions names the initiator (Debian 12, dev/lab/e2e-iscsi.sh).
func TestDynamicSessions(t *testing.T) {
	iqn := "iqn.2003-01.org.linux-iscsi.hz-deb12:vol1"
	root := t.TempDir()
	dir := filepath.Join(root, "iscsi", iqn, "tpgt_1")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "dynamic_sessions"), []byte("iqn.1993-08.org.debian:01:c46ce7dcdd73\n\x00\x00"), 0o644); err != nil {
		t.Fatal(err)
	}
	old := configfs
	configfs = root
	t.Cleanup(func() { configfs = old })
	r := sysrun.NewFake()
	r.Responses["targetcli sessions detail"] = sysrun.Result{Stdout: "(no open sessions)\n"}
	r.Responses["*"] = sysrun.Result{Stdout: "(no open sessions)\n"}
	ss := Sessions(context.Background(), r, t.TempDir(), iqn)
	if len(ss) != 1 || ss[0].Initiator != "iqn.1993-08.org.debian:01:c46ce7dcdd73" {
		t.Fatalf("%+v", ss)
	}
	if ss := Sessions(context.Background(), r, t.TempDir(), "iqn.x:../../etc"); len(ss) != 0 {
		t.Fatalf("followed a path out of configfs: %+v", ss)
	}
}
