package engine

import (
	"context"
	"os"
	"sort"
	"strings"

	"github.com/onurbaydas/haznedar/internal/atomicfile"
	"github.com/onurbaydas/haznedar/internal/sysrun"
)

// SELinux booleans are switched by Haznedar (FTP needs ftpd_full_access) and by the scripts of
// packages and services it starts (openSUSE's smb.service turns on samba_enable_home_dirs).
// A persistent switch (setsebool -P) writes a "name=value" line into the policy store's
// booleans.local, which other switches rewrite too, so it is tracked per boolean, not per file:
// undo switches the boolean back with -P (which also rebuilds the policy) and then removes the
// line again when there was none before, and the file when it did not exist.

// boolChange is one SELinux boolean that was switched.
type boolChange struct {
	Name   string `json:"name"`
	Before string `json:"before"` // on, off
	After  string `json:"after"`
	// Persistent: booleans.local changed for it; Line is its value there before ("" none),
	// FileExisted whether booleans.local existed.
	Persistent  bool   `json:"persistent,omitempty"`
	Line        string `json:"line,omitempty"`
	FileExisted bool   `json:"fileExisted,omitempty"`
}

// seState is every boolean's running value and the booleans.local lines.
type seState struct {
	vals   map[string]string
	lines  map[string]string
	exists bool
}

func (e *Engine) seBoolsOn() bool {
	return e.Host.SELinux && e.Root == "" && e.Host.Runner.LookPath("getsebool")
}

// seBools reads every SELinux boolean (getsebool -a), or nothing without SELinux.
func (e *Engine) seBools(ctx context.Context) seState {
	if !e.seBoolsOn() {
		return seState{}
	}
	out, err := sysrun.Run(ctx, e.Host.Runner, "getsebool", "-a")
	if err != nil {
		return seState{}
	}
	st := seState{vals: parseBools(out)}
	if f := e.booleansLocal(); f != "" {
		if b, err := os.ReadFile(f); err == nil {
			st.exists, st.lines = true, parseBoolLines(string(b))
		}
	}
	return st
}

// booleansLocal is the policy store's booleans.local: /var/lib/selinux/TYPE/active on Fedora
// and RHEL, /etc/selinux/TYPE/active on openSUSE; "" when there is no store.
func (e *Engine) booleansLocal() string {
	typ := "targeted"
	if b, err := os.ReadFile(e.path("/etc/selinux/config")); err == nil {
		for _, l := range strings.Split(string(b), "\n") {
			if v, ok := strings.CutPrefix(strings.TrimSpace(l), "SELINUXTYPE="); ok && strings.TrimSpace(v) != "" {
				typ = strings.TrimSpace(v)
			}
		}
	}
	for _, dir := range []string{"/var/lib/selinux/" + typ + "/active", "/etc/selinux/" + typ + "/active"} {
		if st, err := os.Stat(e.path(dir)); err == nil && st.IsDir() {
			return e.path(dir + "/booleans.local")
		}
	}
	return ""
}

func isBooleansLocal(p string) bool { return strings.HasSuffix(p, "/active/booleans.local") }

// parseBools reads "name --> on" lines.
func parseBools(out string) map[string]string {
	m := map[string]string{}
	for _, l := range strings.Split(out, "\n") {
		if n, v, ok := strings.Cut(l, " --> "); ok {
			m[strings.TrimSpace(n)] = strings.TrimSpace(v)
		}
	}
	return m
}

// parseBoolLines reads booleans.local ("name=1").
func parseBoolLines(s string) map[string]string {
	m := map[string]string{}
	for _, l := range strings.Split(s, "\n") {
		l = strings.TrimSpace(l)
		if l == "" || strings.HasPrefix(l, "#") {
			continue
		}
		if n, v, ok := strings.Cut(l, "="); ok {
			m[strings.TrimSpace(n)] = strings.TrimSpace(v)
		}
	}
	return m
}

func boolDiff(before, after seState) []boolChange {
	var out []boolChange
	for n, a := range after.vals {
		b, ok := before.vals[n]
		persistent := after.lines[n] != before.lines[n]
		if !ok || (b == a && !persistent) {
			continue
		}
		out = append(out, boolChange{Name: n, Before: b, After: a, Persistent: persistent, Line: before.lines[n], FileExisted: before.exists})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

// boolRestore switches booleans back that are still as they were left.
func (e *Engine) boolRestore(ctx context.Context, changes []boolChange) {
	if len(changes) == 0 || !e.seBoolsOn() {
		return
	}
	now := e.seBools(ctx)
	f := e.booleansLocal()
	var dropLines []string
	removeFile := false
	for _, c := range changes {
		if now.vals[c.Name] != c.After {
			continue // switched again since: someone else's
		}
		if !c.Persistent {
			if c.Before != c.After {
				_, _ = sysrun.Run(ctx, e.Host.Runner, "setsebool", c.Name, c.Before)
			}
			continue
		}
		if _, err := sysrun.Run(ctx, e.Host.Runner, "setsebool", "-P", c.Name, c.Before); err != nil {
			continue
		}
		if c.Line == "" {
			dropLines = append(dropLines, c.Name)
		}
		if !c.FileExisted {
			removeFile = true
		}
	}
	if f == "" || (len(dropLines) == 0 && !removeFile) {
		return
	}
	b, err := os.ReadFile(f)
	if err != nil {
		return
	}
	drop := map[string]bool{}
	for _, n := range dropLines {
		drop[n] = true
	}
	var keep []string
	entries := 0
	for _, l := range strings.Split(strings.TrimRight(string(b), "\n"), "\n") {
		t := strings.TrimSpace(l)
		if n, _, ok := strings.Cut(t, "="); ok && !strings.HasPrefix(t, "#") {
			if drop[strings.TrimSpace(n)] {
				continue
			}
			entries++
		}
		keep = append(keep, l)
	}
	if entries == 0 && removeFile {
		_ = os.Remove(f)
		return
	}
	st, err := os.Stat(f)
	if err != nil {
		return
	}
	_ = atomicfile.Write(f, []byte(strings.Join(keep, "\n")+"\n"), st.Mode().Perm())
}

type boolData struct {
	Changes []boolChange `json:"changes"`
}

// SetBool switches an SELinux boolean persistently (setsebool -P); undo switches it back and
// takes out the booleans.local line the switch added.
func (t *Tx) SetBool(ctx context.Context, name string, on bool) error {
	v := "off"
	if on {
		v = "on"
	}
	before := t.e.seBools(ctx)
	if before.vals[name] == v {
		return nil
	}
	rec, err := t.record(Record{Kind: KindBool, Title: "SELinux: " + name + " " + v, Data: encode(boolData{Changes: []boolChange{{
		Name: name, Before: before.vals[name], After: v, Persistent: true, Line: before.lines[name], FileExisted: before.exists}}}), Pending: true})
	if err != nil {
		return err
	}
	if _, err := sysrun.Run(ctx, t.e.Host.Runner, "setsebool", "-P", name, v); err != nil {
		return err
	}
	return t.done(rec)
}
