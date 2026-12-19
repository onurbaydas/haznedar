package sysrun

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"
)

func TestHostRunsAndCapturesOutput(t *testing.T) {
	var logged []string
	h := &Host{Log: func(l string) { logged = append(logged, l) }}
	res, err := h.Run(context.Background(), Cmd{Argv: []string{"sh", "-c", `cat; echo "$LC_ALL" >&2`}, Stdin: []byte("hello\n")})
	if err != nil {
		t.Fatal(err)
	}
	if res.Stdout != "hello\n" || res.Stderr != "C.UTF-8\n" || res.Code != 0 {
		t.Fatalf("got %+v", res)
	}
	if len(logged) != 1 || !strings.HasPrefix(logged[0], "sh -c ") || strings.Contains(logged[0], "hello") {
		t.Fatalf("log line %q: one line per command, never stdin", logged)
	}
}

func TestHostExitError(t *testing.T) {
	h := &Host{}
	res, err := h.Run(context.Background(), Cmd{Argv: []string{"sh", "-c", "echo out; echo broken >&2; exit 3"}})
	var ee *ExitError
	if !errors.As(err, &ee) {
		t.Fatalf("want *ExitError, got %T %v", err, err)
	}
	if ee.Code != 3 || res.Code != 3 || !strings.Contains(ee.Stderr, "broken") || !strings.Contains(ee.Stderr, "out") {
		t.Fatalf("got %+v / %+v", ee, res)
	}
	if !strings.HasPrefix(ee.Error(), "sh -c echo out; echo broken >&2; exit 3 exited with 3: broken") {
		t.Fatalf("message %q", ee.Error())
	}
}

func TestExitErrorMessage(t *testing.T) {
	if got := (&ExitError{Argv: []string{"x"}, Code: 1}).Error(); got != "x exited with 1: no output" {
		t.Fatal(got)
	}
	long := (&ExitError{Argv: []string{"x"}, Code: 1, Stderr: strings.Repeat("a", 1000)}).Error()
	if !strings.HasSuffix(long, "…") || len(long) > 650 {
		t.Fatalf("not shortened: %d bytes", len(long))
	}
}

func TestHostMissingProgramAndEmpty(t *testing.T) {
	h := &Host{}
	if _, err := h.Run(context.Background(), Cmd{Argv: []string{"haznedar-no-such-program"}}); err == nil || errors.As(err, new(*ExitError)) {
		t.Fatalf("missing program: %v", err)
	}
	if _, err := h.Run(context.Background(), Cmd{}); err == nil {
		t.Fatal("empty command ran")
	}
}

func TestHostTimeout(t *testing.T) {
	h := &Host{Timeout: 100 * time.Millisecond}
	start := time.Now()
	if _, err := h.Run(context.Background(), Cmd{Argv: []string{"sleep", "5"}}); err == nil {
		t.Fatal("no error after the timeout")
	}
	if time.Since(start) > 3*time.Second {
		t.Fatal("the timeout did not stop the command")
	}
}

func TestHostLookPath(t *testing.T) {
	h := &Host{}
	if !h.LookPath("sh") || !h.LookPath("/bin/sh") {
		t.Fatal("sh not found")
	}
	if h.LookPath("haznedar-no-such-program") || h.LookPath("/nonexistent/sh") {
		t.Fatal("found a program that is not there")
	}
}

func TestRunReturnsStdout(t *testing.T) {
	f := NewFake()
	f.Responses["zpool list"] = Result{Stdout: "tank\n"}
	out, err := Run(context.Background(), f, "zpool", "list")
	if err != nil || out != "tank\n" {
		t.Fatalf("%q %v", out, err)
	}
}

func TestFakeMatching(t *testing.T) {
	f := NewFake()
	boom := errors.New("boom")
	f.Responses["mdadm --detail /dev/md0"] = Result{Stdout: "exact"}
	f.Responses["mdadm --detail *"] = Result{Stdout: "prefix"}
	f.Fail["zpool destroy *"] = boom
	f.Fail["zfs get x"] = boom
	f.Programs["zfs"] = true
	ctx := context.Background()
	run := func(line string) (string, error) {
		r, err := f.Run(ctx, Cmd{Argv: strings.Fields(line)})
		return r.Stdout, err
	}
	if out, _ := run("mdadm --detail /dev/md0"); out != "exact" {
		t.Errorf("exact match lost to the prefix: %q", out)
	}
	if out, _ := run("mdadm --detail /dev/md1"); out != "prefix" {
		t.Errorf("prefix: %q", out)
	}
	if _, err := run("zpool destroy tank"); err != boom {
		t.Errorf("prefix failure: %v", err)
	}
	if _, err := run("zfs get x"); err != boom {
		t.Errorf("exact failure: %v", err)
	}
	if out, err := run("lsblk"); out != "" || err != nil {
		t.Errorf("unknown command: %q %v", out, err)
	}
	if !f.Called("zpool destroy tank") || f.Called("zpool destroy") {
		t.Error("Called must match the whole line")
	}
	if len(f.Calls) != 5 {
		t.Errorf("calls: %q", f.Calls)
	}
	if !f.LookPath("zfs") || f.LookPath("btrfs") {
		t.Error("LookPath")
	}
}

// A failure wins over a response for the same line: tests set both to break one call.
func TestFakeFailureWins(t *testing.T) {
	f := NewFake()
	f.Responses["a b"] = Result{Stdout: "ok"}
	f.Fail["a b"] = errors.New("no")
	if r, err := f.Run(context.Background(), Cmd{Argv: []string{"a", "b"}}); err == nil || r.Code != 1 {
		t.Fatalf("%+v %v", r, err)
	}
}
