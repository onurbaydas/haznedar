package protect

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
)

// SSH is Haznedar's own SSH identity: a key pair and the host keys it trusts, all in its state
// directory (nothing in root's ~/.ssh is read or changed).
type SSH struct {
	Dir string // e.g. /var/lib/haznedar/ssh
}

func (s SSH) key() string        { return filepath.Join(s.Dir, "id_ed25519") }
func (s SSH) knownHosts() string { return filepath.Join(s.Dir, "known_hosts") }

// PublicKey returns the public key, creating the pair on first use.
func (s SSH) PublicKey(ctx context.Context) (string, error) {
	if _, err := os.Stat(s.key()); errors.Is(err, os.ErrNotExist) {
		if err := os.MkdirAll(s.Dir, 0o700); err != nil {
			return "", err
		}
		host, _ := os.Hostname()
		out, err := exec.CommandContext(ctx, "ssh-keygen", "-q", "-t", "ed25519", "-N", "", "-C", "haznedar@"+host, "-f", s.key()).CombinedOutput()
		if err != nil {
			return "", fmt.Errorf("ssh-keygen: %v %s", err, out)
		}
	}
	b, err := os.ReadFile(s.key() + ".pub")
	return strings.TrimSpace(string(b)), err
}

// Scan reads a server's host keys (ssh-keyscan) and their fingerprints, to show before they
// are trusted.
func (s SSH) Scan(ctx context.Context, r Remote) (keys string, fingerprints []string, err error) {
	port := r.Port
	if port == 0 {
		port = 22
	}
	out, err := exec.CommandContext(ctx, "ssh-keyscan", "-T", "10", "-p", strconv.Itoa(port), "-t", "ed25519,ecdsa,rsa", r.Host).Output()
	if err != nil || len(bytes.TrimSpace(out)) == 0 {
		return "", nil, fmt.Errorf("could not reach %s on port %d for its SSH keys", r.Host, port)
	}
	f, err := os.CreateTemp("", "hz-keys")
	if err != nil {
		return "", nil, err
	}
	defer os.Remove(f.Name())
	_, _ = f.Write(out)
	f.Close()
	fp, err := exec.CommandContext(ctx, "ssh-keygen", "-l", "-f", f.Name()).Output()
	if err != nil {
		return "", nil, err
	}
	for _, l := range strings.Split(strings.TrimSpace(string(fp)), "\n") {
		if l != "" {
			fingerprints = append(fingerprints, l)
		}
	}
	return string(out), fingerprints, nil
}

// Trust adds a server's scanned host keys to Haznedar's known hosts (replacing older ones for it).
func (s SSH) Trust(r Remote, keys string) error {
	if err := os.MkdirAll(s.Dir, 0o700); err != nil {
		return err
	}
	old, _ := os.ReadFile(s.knownHosts())
	name := r.Host
	if r.Port != 0 && r.Port != 22 {
		name = "[" + r.Host + "]:" + strconv.Itoa(r.Port)
	}
	var out []string
	for _, l := range strings.Split(string(old), "\n") {
		if f := strings.Fields(l); len(f) > 0 && f[0] != name {
			out = append(out, l)
		}
	}
	for _, l := range strings.Split(keys, "\n") {
		f := strings.Fields(l)
		if len(f) >= 3 && !strings.HasPrefix(l, "#") {
			f[0] = name
			out = append(out, strings.Join(f, " "))
		}
	}
	return os.WriteFile(s.knownHosts(), []byte(strings.Join(out, "\n")+"\n"), 0o600)
}

// Trusted reports whether a server's host key is known.
func (s SSH) Trusted(r Remote) bool {
	b, _ := os.ReadFile(s.knownHosts())
	name := r.Host
	if r.Port != 0 && r.Port != 22 {
		name = "[" + r.Host + "]:" + strconv.Itoa(r.Port)
	}
	for _, l := range strings.Split(string(b), "\n") {
		if f := strings.Fields(l); len(f) > 0 && f[0] == name {
			return true
		}
	}
	return false
}

// Options are the ssh options every connection uses: Haznedar's key and known hosts only,
// never a password prompt, and a known host key is required.
func (s SSH) Options(r Remote) []string {
	o := []string{"-i", s.key(), "-o", "IdentitiesOnly=yes", "-o", "BatchMode=yes", "-o", "StrictHostKeyChecking=yes",
		"-o", "UserKnownHostsFile=" + s.knownHosts(), "-o", "GlobalKnownHostsFile=/dev/null", "-o", "ConnectTimeout=15",
		"-o", "ServerAliveInterval=30", "-o", "ServerAliveCountMax=4"}
	if r.Port != 0 {
		o = append(o, "-p", strconv.Itoa(r.Port))
	}
	return o
}

// Command wraps argv to run on r: over ssh, or as it is for this server.
func (s SSH) Command(r Remote, argv ...string) []string {
	if r.Local() {
		return argv
	}
	// Validate already refuses such hosts and users; a target that ssh would read as an
	// option (-oProxyCommand=…) must never reach it, whatever the caller checked.
	if strings.HasPrefix(r.Target(), "-") || strings.HasPrefix(r.Host, "-") {
		return []string{"false"}
	}
	q := make([]string, len(argv))
	for i, a := range argv {
		q[i] = Quote(a)
	}
	return append(append([]string{"ssh"}, s.Options(r)...), r.Target(), "--", strings.Join(q, " "))
}

// Quote quotes one word for a POSIX shell (ssh hands its command line to the remote shell).
func Quote(s string) string {
	if s != "" && strings.Trim(s, "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789@%_-+=:,./") == "" {
		return s
	}
	return "'" + strings.ReplaceAll(s, "'", `'"'"'`) + "'"
}

// Output runs argv and returns its standard output; the error carries standard error.
func Output(ctx context.Context, argv []string, env []string) (string, error) {
	c := exec.CommandContext(ctx, argv[0], argv[1:]...)
	c.Env = append(baseEnv(), env...)
	var out, errb bytes.Buffer
	c.Stdout, c.Stderr = &out, &errb
	if err := c.Run(); err != nil {
		msg := strings.TrimSpace(errb.String())
		if len(msg) > 800 {
			msg = msg[len(msg)-800:]
		}
		return out.String(), fmt.Errorf("%s: %v: %s", argv[0], err, msg)
	}
	return out.String(), nil
}

func baseEnv() []string {
	return []string{"PATH=/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin", "LC_ALL=C", "HOME=/root"}
}

// Pipe runs from | to (zfs send | ssh … zfs receive) and returns the bytes that went through.
// Both sides' standard error is kept for the run's log.
func Pipe(ctx context.Context, from, to []string, log *Log) (int64, error) {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	a := exec.CommandContext(ctx, from[0], from[1:]...)
	b := exec.CommandContext(ctx, to[0], to[1:]...)
	a.Env, b.Env = baseEnv(), baseEnv()
	a.Stderr, b.Stderr = log, log
	src, err := a.StdoutPipe()
	if err != nil {
		return 0, err
	}
	dst, err := b.StdinPipe()
	if err != nil {
		return 0, err
	}
	if err := b.Start(); err != nil {
		return 0, err
	}
	if err := a.Start(); err != nil {
		cancel()
		_ = b.Wait()
		return 0, err
	}
	n, cerr := io.Copy(dst, src)
	dst.Close()
	errA := a.Wait()
	errB := b.Wait()
	switch {
	case errA != nil:
		return n, fmt.Errorf("%s failed: %v", from[0], errA)
	case errB != nil:
		return n, fmt.Errorf("the receiving side (%s) failed: %v", lastWord(to), errB)
	case cerr != nil:
		return n, cerr
	}
	return n, nil
}

func lastWord(argv []string) string {
	s := argv[len(argv)-1]
	if f := strings.Fields(s); len(f) > 0 {
		return strings.Trim(f[0], "'")
	}
	return s
}

// Log keeps the last 32 KiB of what tools wrote, safe for concurrent writers.
type Log struct {
	mu  sync.Mutex
	buf []byte
}

func (l *Log) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.buf = append(l.buf, p...)
	if len(l.buf) > 32<<10 {
		l.buf = l.buf[len(l.buf)-32<<10:]
	}
	return len(p), nil
}

// Printf adds a line of Haznedar's own.
func (l *Log) Printf(format string, a ...any) { fmt.Fprintf(l, "haznedar: "+format+"\n", a...) }

func (l *Log) String() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return string(l.buf)
}
