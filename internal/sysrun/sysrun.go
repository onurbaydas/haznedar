// Package sysrun runs host commands. Every command Haznedar runs on the host goes through a
// Runner, so tests can replace the host with a script of expected calls (see Fake) and the
// daemon can log each command it ran for the expert view.
package sysrun

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"sync"
	"time"
)

// Cmd is one command to run. Argv[0] is looked up in PATH.
type Cmd struct {
	Argv  []string
	Stdin []byte
	Env   []string // extra KEY=VALUE pairs on top of a fixed, locale-neutral environment
	// Secret hides Stdin from logs and errors (passwords piped to smbpasswd, chpasswd …).
	Secret bool
}

// Result is what a finished command printed.
type Result struct {
	Stdout string
	Stderr string
	Code   int
}

// Runner runs commands on the host.
type Runner interface {
	Run(ctx context.Context, c Cmd) (Result, error)
	// LookPath reports whether a program is installed.
	LookPath(name string) bool
}

// ExitError is a command that ran and failed.
type ExitError struct {
	Argv   []string
	Code   int
	Stderr string
}

func (e *ExitError) Error() string {
	msg := strings.TrimSpace(e.Stderr)
	if len(msg) > 600 {
		msg = msg[:600] + "…"
	}
	if msg == "" {
		msg = "no output"
	}
	return fmt.Sprintf("%s exited with %d: %s", strings.Join(e.Argv, " "), e.Code, msg)
}

// Run is a shorthand for running argv and returning stdout.
func Run(ctx context.Context, r Runner, argv ...string) (string, error) {
	res, err := r.Run(ctx, Cmd{Argv: argv})
	return res.Stdout, err
}

// Host runs commands on the local machine.
type Host struct {
	// Log, when set, receives one line per command (never stdin).
	Log func(line string)
	// Timeout bounds every command that has no deadline of its own. Zero means 30 minutes:
	// package installs and pool creation can be slow, but nothing may hang forever.
	Timeout time.Duration
}

var baseEnv = []string{
	"PATH=/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin",
	"LC_ALL=C.UTF-8", "LANG=C.UTF-8",
	"DEBIAN_FRONTEND=noninteractive", "NEEDRESTART_MODE=a",
	"SYSTEMD_PAGER=", "PAGER=cat",
}

func (h *Host) Run(ctx context.Context, c Cmd) (Result, error) {
	if len(c.Argv) == 0 {
		return Result{}, errors.New("sysrun: empty command")
	}
	if _, ok := ctx.Deadline(); !ok {
		t := h.Timeout
		if t == 0 {
			t = 30 * time.Minute
		}
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, t)
		defer cancel()
	}
	cmd := exec.CommandContext(ctx, c.Argv[0], c.Argv[1:]...)
	cmd.Env = append(append([]string{}, baseEnv...), c.Env...)
	if home := os.Getenv("HOME"); home != "" {
		cmd.Env = append(cmd.Env, "HOME="+home)
	}
	var out, errb bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errb
	if c.Stdin != nil {
		cmd.Stdin = bytes.NewReader(c.Stdin)
	}
	start := time.Now()
	err := cmd.Run()
	res := Result{Stdout: out.String(), Stderr: errb.String()}
	if h.Log != nil {
		h.Log(fmt.Sprintf("%s (%s)", strings.Join(c.Argv, " "), time.Since(start).Round(time.Millisecond)))
	}
	if err != nil {
		var ee *exec.ExitError
		if errors.As(err, &ee) {
			res.Code = ee.ExitCode()
			return res, &ExitError{Argv: c.Argv, Code: res.Code, Stderr: res.Stderr + res.Stdout}
		}
		return res, fmt.Errorf("%s: %w", c.Argv[0], err)
	}
	return res, nil
}

func (h *Host) LookPath(name string) bool {
	if strings.Contains(name, "/") {
		_, err := os.Stat(name)
		return err == nil
	}
	for _, d := range []string{"/usr/local/sbin", "/usr/local/bin", "/usr/sbin", "/usr/bin", "/sbin", "/bin"} {
		if st, err := os.Stat(d + "/" + name); err == nil && !st.IsDir() {
			return true
		}
	}
	return false
}

// Fake is a Runner for tests. Responses are matched by the joined argv; a "*" suffix in a key
// matches any argv with that prefix. Every call is recorded.
type Fake struct {
	mu        sync.Mutex
	Responses map[string]Result
	Fail      map[string]error
	Programs  map[string]bool
	Calls     []string
}

func NewFake() *Fake {
	return &Fake{Responses: map[string]Result{}, Fail: map[string]error{}, Programs: map[string]bool{}}
}

func (f *Fake) match(line string) (Result, error, bool) {
	if err, ok := f.Fail[line]; ok {
		return Result{Code: 1}, err, true
	}
	if r, ok := f.Responses[line]; ok {
		return r, nil, true
	}
	for k, err := range f.Fail {
		if strings.HasSuffix(k, "*") && strings.HasPrefix(line, strings.TrimSuffix(k, "*")) {
			return Result{Code: 1}, err, true
		}
	}
	for k, r := range f.Responses {
		if strings.HasSuffix(k, "*") && strings.HasPrefix(line, strings.TrimSuffix(k, "*")) {
			return r, nil, true
		}
	}
	return Result{}, nil, false
}

func (f *Fake) Run(_ context.Context, c Cmd) (Result, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	line := strings.Join(c.Argv, " ")
	f.Calls = append(f.Calls, line)
	r, err, _ := f.match(line)
	return r, err
}

func (f *Fake) LookPath(name string) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.Programs[name]
}

// Called reports whether a command with this exact joined argv ran.
func (f *Fake) Called(line string) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, c := range f.Calls {
		if c == line {
			return true
		}
	}
	return false
}
