// Package webdav serves shares over WebDAV (HTTPS) as the signed-in user: every file
// operation runs with that user's file-system identity (setfsuid, setfsgid and the
// supplementary groups, on a locked thread), so the kernel applies the share's permissions
// and ACLs exactly as for SMB and NFS, and new files belong to the user who wrote them.
package webdav

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"log/slog"
	"net/http"
	"os"
	"os/user"
	"path"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
	"unsafe"

	xdav "golang.org/x/net/webdav"
)

// Config is what the WebDAV service serves (written by Haznedar's daemon).
type Config struct {
	Listen string  `json:"listen"` // :8422
	Shares []Share `json:"shares"`
}

// Share is one share with who may read and write it.
type Share struct {
	Name   string            `json:"name"`
	Path   string            `json:"path"`
	Users  map[string]string `json:"users,omitempty"`  // user -> rw|ro
	Groups map[string]string `json:"groups,omitempty"` // group -> rw|ro
}

// ConfigFile is the configuration's place in Haznedar's state directory.
func ConfigFile(stateDir string) string { return filepath.Join(stateDir, "webdav.json") }

// Authenticator checks passwords (PAM).
type Authenticator interface {
	Authenticate(ctx context.Context, user, password string) error
}

// Server is the WebDAV service.
type Server struct {
	Config Config
	Auth   Authenticator
	Log    *slog.Logger

	mu       sync.Mutex
	cache    map[string]time.Time // sha256(user, password) -> valid until
	failures map[string][]time.Time
	locks    map[string]xdav.LockSystem
}

type cred struct {
	uid, gid uint32
	groups   []uint32
	name     string
}

// access returns "rw", "ro" or "" for a user on a share.
func access(s Share, c cred, groupNames map[string]bool) string {
	best := ""
	pick := func(a string) {
		if a == "rw" || (a == "ro" && best == "") {
			best = a
		}
	}
	pick(s.Users[c.name])
	for g, a := range s.Groups {
		if groupNames[g] {
			pick(a)
		}
	}
	return best
}

func lookup(name string) (cred, map[string]bool, error) {
	u, err := user.Lookup(name)
	if err != nil {
		return cred{}, nil, err
	}
	uid, _ := strconv.ParseUint(u.Uid, 10, 32)
	gid, _ := strconv.ParseUint(u.Gid, 10, 32)
	if uid == 0 {
		return cred{}, nil, errors.New("root may not use WebDAV")
	}
	c := cred{uid: uint32(uid), gid: uint32(gid), name: name}
	names := map[string]bool{}
	ids, _ := u.GroupIds()
	for _, id := range ids {
		n, _ := strconv.ParseUint(id, 10, 32)
		c.groups = append(c.groups, uint32(n))
		if g, err := user.LookupGroupId(id); err == nil {
			names[g.Name] = true
		}
	}
	return c, names, nil
}

// asUser runs f on a locked OS thread with the user's file-system identity. Linux keeps these
// per thread; Go starts new threads from a clean template thread while one is locked, so no
// other goroutine ever runs with them. If the identity cannot be put back, the thread is left
// locked and Go ends it with the goroutine.
func asUser(c cred, f func() error) error {
	runtime.LockOSThread()
	if err := setCred(c); err != nil {
		if resetCred() == nil {
			runtime.UnlockOSThread()
		}
		return err
	}
	err := f()
	if resetCred() == nil {
		runtime.UnlockOSThread()
	}
	return err
}

func setgroups(gids []uint32) error {
	var p unsafe.Pointer
	if len(gids) > 0 {
		p = unsafe.Pointer(&gids[0])
	}
	// The raw system call changes only this thread (syscall.Setgroups changes all threads).
	if _, _, e := syscall.RawSyscall(syscall.SYS_SETGROUPS, uintptr(len(gids)), uintptr(p), 0); e != 0 {
		return e
	}
	return nil
}

func fsid(nr uintptr, id uint32) error {
	syscall.RawSyscall(nr, uintptr(id), 0, 0)
	// setfsuid/setfsgid return the previous value and no error: ask again with an invalid id,
	// which changes nothing and returns the current one.
	cur, _, _ := syscall.RawSyscall(nr, ^uintptr(0), 0, 0)
	if uint32(cur) != id {
		return fmt.Errorf("could not switch to id %d", id)
	}
	return nil
}

func setCred(c cred) error {
	if err := setgroups(c.groups); err != nil {
		return err
	}
	if err := fsid(syscall.SYS_SETFSGID, c.gid); err != nil {
		return err
	}
	return fsid(syscall.SYS_SETFSUID, c.uid)
}

func resetCred() error {
	if err := fsid(syscall.SYS_SETFSUID, 0); err != nil {
		return err
	}
	if err := fsid(syscall.SYS_SETFSGID, 0); err != nil {
		return err
	}
	return setgroups(nil)
}

// userFS is a share's folder seen as one user.
type userFS struct {
	root string
	c    cred
}

func (fs userFS) resolve(name string) (string, error) {
	if strings.ContainsRune(name, 0) {
		return "", os.ErrInvalid
	}
	clean := path.Clean("/" + name)
	if clean == "/.zfs" || strings.HasPrefix(clean, "/.zfs/") {
		return "", os.ErrPermission // snapshots are reached through the Snapshots page
	}
	return filepath.Join(fs.root, filepath.FromSlash(clean)), nil
}

func (fs userFS) Mkdir(ctx context.Context, name string, perm os.FileMode) error {
	p, err := fs.resolve(name)
	if err != nil {
		return err
	}
	return asUser(fs.c, func() error { return os.Mkdir(p, perm) })
}

func (fs userFS) OpenFile(ctx context.Context, name string, flag int, perm os.FileMode) (xdav.File, error) {
	p, err := fs.resolve(name)
	if err != nil {
		return nil, err
	}
	var f *os.File
	err = asUser(fs.c, func() error {
		var e error
		f, e = os.OpenFile(p, flag, perm)
		return e
	})
	if err != nil {
		return nil, err
	}
	return f, nil
}

func (fs userFS) RemoveAll(ctx context.Context, name string) error {
	p, err := fs.resolve(name)
	if err != nil {
		return err
	}
	if p == fs.root {
		return os.ErrPermission
	}
	return asUser(fs.c, func() error { return os.RemoveAll(p) })
}

func (fs userFS) Rename(ctx context.Context, oldName, newName string) error {
	a, err := fs.resolve(oldName)
	if err != nil {
		return err
	}
	b, err := fs.resolve(newName)
	if err != nil {
		return err
	}
	if a == fs.root || b == fs.root {
		return os.ErrPermission
	}
	return asUser(fs.c, func() error { return os.Rename(a, b) })
}

func (fs userFS) Stat(ctx context.Context, name string) (os.FileInfo, error) {
	p, err := fs.resolve(name)
	if err != nil {
		return nil, err
	}
	var fi os.FileInfo
	err = asUser(fs.c, func() error {
		var e error
		fi, e = os.Stat(p)
		return e
	})
	return fi, err
}

var writeMethods = map[string]bool{"PUT": true, "DELETE": true, "MKCOL": true, "COPY": true, "MOVE": true, "PROPPATCH": true, "LOCK": true, "UNLOCK": true}

func (s *Server) checkPassword(ctx context.Context, u, pw string) bool {
	key := fmt.Sprintf("%x", sha256.Sum256([]byte(u+"\x00"+pw)))
	now := time.Now()
	s.mu.Lock()
	if s.cache == nil {
		s.cache, s.failures, s.locks = map[string]time.Time{}, map[string][]time.Time{}, map[string]xdav.LockSystem{}
	}
	for k, until := range s.cache {
		if now.After(until) {
			delete(s.cache, k)
		}
	}
	if until, ok := s.cache[key]; ok && now.Before(until) {
		s.mu.Unlock()
		return true
	}
	var recent []time.Time
	for _, t := range s.failures[u] {
		if now.Sub(t) < 15*time.Minute {
			recent = append(recent, t)
		}
	}
	s.failures[u] = recent
	locked := len(recent) >= 10
	s.mu.Unlock()
	if locked {
		return false
	}
	ok := s.Auth.Authenticate(ctx, u, pw) == nil
	s.mu.Lock()
	if ok {
		s.cache[key] = now.Add(5 * time.Minute)
	} else {
		s.failures[u] = append(s.failures[u], now)
	}
	s.mu.Unlock()
	return ok
}

func (s *Server) lockSystem(share string) xdav.LockSystem {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.locks == nil {
		s.locks = map[string]xdav.LockSystem{}
	}
	l, ok := s.locks[share]
	if !ok {
		l = xdav.NewMemLS()
		s.locks[share] = l
	}
	return l
}

// ServeHTTP authenticates, finds the share, checks access and hands the request to the
// WebDAV handler running as the user.
func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	u, pw, ok := r.BasicAuth()
	if !ok || u == "" || !s.checkPassword(r.Context(), u, pw) {
		if ok {
			time.Sleep(time.Second)
			s.Log.Warn("webdav sign-in refused", "user", u, "from", r.RemoteAddr)
		}
		w.Header().Set("WWW-Authenticate", `Basic realm="Haznedar", charset="UTF-8"`)
		http.Error(w, "sign in with your user name and password", http.StatusUnauthorized)
		return
	}
	c, groups, err := lookup(u)
	if err != nil {
		http.Error(w, "this account cannot use WebDAV", http.StatusForbidden)
		return
	}
	first := strings.SplitN(strings.TrimPrefix(r.URL.Path, "/"), "/", 2)[0]
	if first == "" {
		s.index(w, r, c, groups)
		return
	}
	var sh *Share
	for i := range s.Config.Shares {
		if s.Config.Shares[i].Name == first {
			sh = &s.Config.Shares[i]
		}
	}
	if sh == nil {
		http.NotFound(w, r)
		return
	}
	acc := access(*sh, c, groups)
	if acc == "" {
		http.Error(w, "you have no access to this share", http.StatusForbidden)
		return
	}
	if acc == "ro" && writeMethods[r.Method] {
		http.Error(w, "this share is read-only for you", http.StatusForbidden)
		return
	}
	h := &xdav.Handler{Prefix: "/" + sh.Name, FileSystem: userFS{root: sh.Path, c: c}, LockSystem: s.lockSystem(sh.Name),
		Logger: func(r *http.Request, err error) {
			if err != nil && !errors.Is(err, os.ErrNotExist) {
				s.Log.Debug("webdav", "method", r.Method, "path", r.URL.Path, "error", err)
			}
		}}
	h.ServeHTTP(w, r)
}

// index lists the shares the user may open (a browser's view of the root).
func (s *Server) index(w http.ResponseWriter, r *http.Request, c cred, groups map[string]bool) {
	if r.Method == "PROPFIND" || r.Method == "OPTIONS" {
		// The root is not a folder clients can mount: they use /<share>/.
		w.Header().Set("DAV", "1, 2")
		if r.Method == "OPTIONS" {
			w.Header().Set("Allow", "OPTIONS, GET")
			return
		}
		http.Error(w, "connect to /<share>/", http.StatusNotFound)
		return
	}
	var names []string
	for _, sh := range s.Config.Shares {
		if access(sh, c, groups) != "" {
			names = append(names, sh.Name)
		}
	}
	sort.Strings(names)
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	fmt.Fprint(w, "<!doctype html><meta charset=utf-8><title>Haznedar WebDAV</title><h1>Shares</h1><ul>")
	for _, n := range names {
		fmt.Fprintf(w, `<li><a href="/%s/">%s</a></li>`, html.EscapeString(n), html.EscapeString(n))
	}
	fmt.Fprint(w, "</ul><p>Connect a WebDAV client to https://"+html.EscapeString(r.Host)+"/&lt;share&gt;/</p>")
}

// LoadConfig reads the configuration file.
func LoadConfig(stateDir string) (Config, error) {
	var c Config
	b, err := os.ReadFile(ConfigFile(stateDir))
	if err != nil {
		return c, err
	}
	return c, json.Unmarshal(b, &c)
}
