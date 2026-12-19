package main

import (
	"bytes"
	"os"
	"os/exec"
	"regexp"
	"strings"
	"testing"
)

// Every command main.go and cli.go handle is offered for completion.
func TestCompletionKnowsEveryCommand(t *testing.T) {
	re := regexp.MustCompile(`(?m)^\s*case ("[a-z-]+"(?:, "[a-z-]+")*):`)
	for _, f := range []string{"main.go", "cli.go"} {
		src, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range re.FindAllStringSubmatch(string(src), -1) {
			for _, n := range strings.Split(m[1], ", ") {
				n = strings.Trim(n, `"`)
				if _, ok := builtins[n]; !ok && !strings.HasPrefix(n, "-") {
					if _, api := apiCmds[n]; !api && n != "" {
						t.Errorf("%s: command %q is not in builtins", f, n)
					}
				}
			}
		}
	}
}

// The scripts parse in their shells (each shell that is installed here).
func TestCompletionScriptsParse(t *testing.T) {
	for shell, check := range map[string][]string{"bash": {"bash", "-n"}, "zsh": {"zsh", "-n"}, "fish": {"fish", "--no-execute"}} {
		var b bytes.Buffer
		if err := completion(&b, shell); err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(b.String(), "pool-mount-degraded") || !strings.Contains(b.String(), "uninstall") {
			t.Fatalf("%s: commands missing", shell)
		}
		if _, err := exec.LookPath(check[0]); err != nil {
			continue
		}
		cmd := exec.Command(check[0], check[1:]...)
		cmd.Stdin = &b
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Errorf("%s: %v\n%s", shell, err, out)
		}
	}
	if completion(&bytes.Buffer{}, "tcsh") == nil {
		t.Fatal("unknown shell accepted")
	}
}
