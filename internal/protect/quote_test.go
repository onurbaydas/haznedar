package protect

import (
	"os/exec"
	"strings"
	"testing"
	"unicode/utf8"
)

// What Quote makes of a word must reach the program as exactly that word through a real POSIX
// shell: ssh hands the remote command line to the remote user's shell.
func roundTrip(t *testing.T, s string) {
	t.Helper()
	out, err := exec.Command("sh", "-c", "printf %s "+Quote(s)).Output()
	if err != nil {
		t.Fatalf("%q: %v", s, err)
	}
	if string(out) != s {
		t.Fatalf("%q came out as %q", s, out)
	}
}

var quoteSeeds = []string{"", "plain", "a b", "it's", `"double"`, "$(id)", "`id`", "a;b", "a|b", "a&&b",
	"${HOME}", "*", "~root", "-oProxyCommand=sh", "line\nbreak", "tab\there", `back\slash`, "'", "''", "!x", "#c"}

func TestQuoteSurvivesTheShell(t *testing.T) {
	for _, s := range quoteSeeds {
		roundTrip(t, s)
	}
}

func FuzzQuote(f *testing.F) {
	for _, s := range quoteSeeds {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) {
		// A shell word cannot hold a NUL byte, and printf would read a leading % or \ as a format.
		if strings.ContainsAny(s, "\x00%\\") || !utf8.ValidString(s) {
			t.Skip()
		}
		roundTrip(t, s)
	})
}

// The remote command is a single argument after "--", and a target that looks like an option
// never reaches ssh.
func TestCommandKeepsTargetAndArguments(t *testing.T) {
	s := SSH{Dir: "/var/lib/haznedar/ssh"}
	argv := s.Command(Remote{Host: "nas2", User: "backup"}, "zfs", "list", "a b")
	if argv[0] != "ssh" || argv[len(argv)-3] != "backup@nas2" || argv[len(argv)-2] != "--" || argv[len(argv)-1] != "zfs list 'a b'" {
		t.Fatalf("%q", argv)
	}
	if got := s.Command(Remote{Host: "-oProxyCommand=id"}, "true"); got[0] != "false" {
		t.Fatalf("an option-like host reached ssh: %q", got)
	}
	if err := (Remote{Host: "-oProxyCommand=id"}).Validate(); err == nil {
		t.Fatal("Validate accepted an option-like host")
	}
}
