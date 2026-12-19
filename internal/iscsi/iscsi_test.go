package iscsi

import (
	"strings"
	"testing"
)

func TestParseSessions(t *testing.T) {
	out := "alias: hz-ubu24\tsid: 1 type: Normal session-state: LOGGED_IN\n" +
		"    name: iqn.2004-10.com.ubuntu:01:be886677934 (NOT AUTHENTICATED)\n" +
		"    mapped-lun: 0 backstore: block/vol1 mode: rw\n" +
		"    address: 127.0.0.1 (TCP)  cid: 0 connection-state: LOGGED_IN\n" +
		"alias: other\tsid: 2 type: Normal session-state: LOGGED_IN\n" +
		"    name: iqn.1998-01.com.vmware:esx (AUTHENTICATED)\n" +
		"    mapped-lun: 0 backstore: fileio/vol2 mode: rw\n" +
		"    address: 10.0.0.5 (TCP)  cid: 0 connection-state: LOGGED_IN\n"
	ss := parseSessions(out, "iqn.2003-01.org.linux-iscsi.hz:vol1")
	if len(ss) != 1 || ss[0].Initiator != "iqn.2004-10.com.ubuntu:01:be886677934" || ss[0].Address != "127.0.0.1" {
		t.Fatalf("%+v", ss)
	}
	if ss := parseSessions(out, "iqn.2003-01.org.linux-iscsi.hz:vol2"); len(ss) != 1 || ss[0].Address != "10.0.0.5" {
		t.Fatalf("%+v", ss)
	}
}

func TestZvolLinkScript(t *testing.T) {
	s := zvolLinkScript("data/iscsi-vol1")
	for _, want := range []string{"\tneed zfs-import\n\tbefore targetcli\n", `= 'data/iscsi-vol1' ]`, `ln -sfn "$z" '/dev/zvol/data/iscsi-vol1'`, "mkdir -p '/dev/zvol/data'", "rm -f '/dev/zvol/data/iscsi-vol1'"} {
		if !strings.Contains(s, want) {
			t.Errorf("missing %q in:\n%s", want, s)
		}
	}
}
