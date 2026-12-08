package fsacl

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestTree(t *testing.T) {
	got := strings.Join(Tree("/srv/x", "-m", "u:a:rX,d:u:a:rX"), " ")
	want := "find /srv/x ( -path /srv/x/.snapshots -o -path /srv/x/.zfs ) -prune -o -type d -exec setfacl -m u:a:rX,d:u:a:rX {} + -o -type f -exec setfacl -m u:a:rX {} +"
	if got != want {
		t.Fatalf("got  %s\nwant %s", got, want)
	}
	if got := strings.Join(Tree("/s", "-x", "d:u:a"), " "); strings.Contains(got, "-type f") {
		t.Errorf("only default entries: no file pass expected: %s", got)
	}
}

// TestTreeSkips runs the find part (with echo instead of setfacl) on a real folder.
func TestTreeSkips(t *testing.T) {
	d := t.TempDir()
	for _, p := range []string{"a/b", ".snapshots/s1", ".zfs/snapshot"} {
		if err := os.MkdirAll(filepath.Join(d, p), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(d, "a/f"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("/etc/passwd", filepath.Join(d, "link")); err != nil {
		t.Fatal(err)
	}
	cmd := Tree(d, "-m", "u:a:rX,d:u:a:rX")
	for i, a := range cmd {
		if a == "setfacl" {
			cmd[i] = "echo"
		}
	}
	out, err := exec.Command(cmd[0], cmd[1:]...).Output()
	if err != nil {
		t.Fatal(err)
	}
	s := string(out)
	for _, no := range []string{".snapshots", ".zfs", "link"} {
		if strings.Contains(s, no) {
			t.Errorf("%s reached: %s", no, s)
		}
	}
	if !strings.Contains(s, "-m u:a:rX "+d+"/a/f") {
		t.Errorf("file got the default entries: %s", s)
	}
	for _, yes := range []string{"/a/b", "/a/f"} {
		if !strings.Contains(s, yes) {
			t.Errorf("%s missed: %s", yes, s)
		}
	}
}
