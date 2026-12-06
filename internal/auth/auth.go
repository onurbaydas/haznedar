// Package auth signs people in: passwords through PAM, an optional second factor (TOTP),
// sessions in HttpOnly cookies, API tokens for scripts, and a rate limit on failed attempts.
package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"os/user"
	"path/filepath"
	"slices"
	"sync"
	"time"

	"github.com/onurbaydas/haznedar/internal/atomicfile"
)

// ErrBadCredentials is the only error a failed sign-in shows (no user enumeration).
var ErrBadCredentials = errors.New("wrong user name or password")

// ErrNotAdmin: the password was right but the account may not manage storage.
var ErrNotAdmin = errors.New("this account may not use Haznedar: it is not root and not in an administrators group")

// ErrLocked: too many failed attempts.
var ErrLocked = errors.New("too many failed attempts; wait a few minutes and try again")

// Authenticator checks a user name and password.
type Authenticator interface {
	Authenticate(ctx context.Context, user, password string) error
}

// Session is a signed-in browser.
type Session struct {
	Token   string    `json:"-"`
	User    string    `json:"user"`
	Created time.Time `json:"created"`
	Seen    time.Time `json:"seen"`
	CSRF    string    `json:"csrf"`
}

// Settings that change how sign-in works (persisted in auth.json).
type Settings struct {
	// AdminGroups: members may sign in. Defaults to the groups that already mean
	// "administrator" on each family.
	AdminGroups []string          `json:"adminGroups"`
	TOTP        map[string]string `json:"totp,omitempty"` // user -> base32 secret
	Tokens      []Token           `json:"tokens,omitempty"`
}

// Token is an API token; only its hash is stored.
type Token struct {
	ID      string    `json:"id"`
	Name    string    `json:"name"`
	User    string    `json:"user"`
	Hash    string    `json:"hash"`
	Created time.Time `json:"created"`
	Used    time.Time `json:"used,omitempty"`
}

// Manager holds sessions and settings.
type Manager struct {
	mu       sync.Mutex
	auth     Authenticator
	sessions map[string]*Session
	fails    map[string][]time.Time
	path     string
	set      Settings
	// IdleTimeout ends a session nobody used for this long.
	IdleTimeout time.Duration
	// MaxAge ends every session after this long, used or not.
	MaxAge time.Duration
}

// DefaultAdminGroups: wheel (RHEL, Fedora, Arch, SUSE, Alpine), sudo (Debian family), admin
// (older Ubuntu) and Haznedar's own group.
var DefaultAdminGroups = []string{"haznedar-admins", "wheel", "sudo", "admin"}

// NewManager loads dir/auth.json.
func NewManager(a Authenticator, dir string) (*Manager, error) {
	m := &Manager{auth: a, sessions: map[string]*Session{}, fails: map[string][]time.Time{},
		path: filepath.Join(dir, "auth.json"), IdleTimeout: 2 * time.Hour, MaxAge: 24 * time.Hour,
		set: Settings{AdminGroups: DefaultAdminGroups}}
	b, err := os.ReadFile(m.path)
	if err == nil {
		if err := json.Unmarshal(b, &m.set); err != nil {
			return nil, err
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	return m, nil
}

func (m *Manager) saveLocked() error {
	b, _ := json.MarshalIndent(m.set, "", " ")
	return atomicfile.Write(m.path, b, 0o600)
}

func randToken(n int) string {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	return base64.RawURLEncoding.EncodeToString(b)
}

// IsAdmin reports whether user may manage the server.
func (m *Manager) IsAdmin(name string) bool {
	if name == "root" {
		return true
	}
	u, err := user.Lookup(name)
	if err != nil {
		return false
	}
	gids, err := u.GroupIds()
	if err != nil {
		return false
	}
	m.mu.Lock()
	groups := append([]string(nil), m.set.AdminGroups...)
	m.mu.Unlock()
	for _, gid := range gids {
		if g, err := user.LookupGroupId(gid); err == nil && slices.Contains(groups, g.Name) {
			return true
		}
	}
	return false
}

const (
	failWindow = 10 * time.Minute
	maxFails   = 5
)

func (m *Manager) lockedLocked(key string, now time.Time) bool {
	var recent []time.Time
	for _, t := range m.fails[key] {
		if now.Sub(t) < failWindow {
			recent = append(recent, t)
		}
	}
	m.fails[key] = recent
	return len(recent) >= maxFails
}

// Login checks credentials (and the TOTP code when the user has one) and opens a session.
// remote is the client address, rate-limited together with the user name.
func (m *Manager) Login(ctx context.Context, name, password, code, remote string) (*Session, error) {
	now := time.Now()
	m.mu.Lock()
	if m.lockedLocked("u:"+name, now) || m.lockedLocked("a:"+remote, now) {
		m.mu.Unlock()
		return nil, ErrLocked
	}
	m.mu.Unlock()
	fail := func(err error) (*Session, error) {
		m.mu.Lock()
		m.fails["u:"+name] = append(m.fails["u:"+name], now)
		m.fails["a:"+remote] = append(m.fails["a:"+remote], now)
		m.mu.Unlock()
		return nil, err
	}
	if name == "" || password == "" {
		return fail(ErrBadCredentials)
	}
	if err := m.auth.Authenticate(ctx, name, password); err != nil {
		if errors.Is(err, ErrBadCredentials) {
			return fail(ErrBadCredentials)
		}
		return nil, err
	}
	if !m.IsAdmin(name) {
		return fail(ErrNotAdmin)
	}
	m.mu.Lock()
	secret := m.set.TOTP[name]
	m.mu.Unlock()
	if secret != "" && !VerifyTOTP(secret, code, now) {
		return fail(ErrBadCredentials)
	}
	s := &Session{Token: randToken(32), User: name, Created: now, Seen: now, CSRF: randToken(18)}
	m.mu.Lock()
	m.sessions[s.Token] = s
	m.mu.Unlock()
	return s, nil
}

// NeedsTOTP reports whether name has a second factor (the sign-in page then asks for it).
func (m *Manager) NeedsTOTP(name string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.set.TOTP[name] != ""
}

// Session returns the live session for token.
func (m *Manager) Session(token string) (*Session, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	s, ok := m.sessions[token]
	if !ok {
		return nil, false
	}
	now := time.Now()
	if now.Sub(s.Seen) > m.IdleTimeout || now.Sub(s.Created) > m.MaxAge {
		delete(m.sessions, token)
		return nil, false
	}
	s.Seen = now
	c := *s
	return &c, true
}

// Logout ends a session.
func (m *Manager) Logout(token string) {
	m.mu.Lock()
	delete(m.sessions, token)
	m.mu.Unlock()
}

// CheckToken validates an API token ("hzt_<id>_<secret>") and returns its user.
func (m *Manager) CheckToken(tok string) (string, bool) {
	h := sha256.Sum256([]byte(tok))
	hs := hex.EncodeToString(h[:])
	m.mu.Lock()
	defer m.mu.Unlock()
	for i, t := range m.set.Tokens {
		if subtle.ConstantTimeCompare([]byte(t.Hash), []byte(hs)) == 1 {
			m.set.Tokens[i].Used = time.Now().UTC()
			return t.User, true
		}
	}
	return "", false
}

// NewToken creates an API token for user and returns its secret (shown once).
func (m *Manager) NewToken(user, name string) (Token, string, error) {
	id := randToken(6)
	secret := "hzt_" + id + "_" + randToken(24)
	h := sha256.Sum256([]byte(secret))
	t := Token{ID: id, Name: name, User: user, Hash: hex.EncodeToString(h[:]), Created: time.Now().UTC()}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.set.Tokens = append(m.set.Tokens, t)
	return t, secret, m.saveLocked()
}

// Tokens lists API tokens (without hashes).
func (m *Manager) Tokens() []Token {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]Token, 0, len(m.set.Tokens))
	for _, t := range m.set.Tokens {
		t.Hash = ""
		out = append(out, t)
	}
	return out
}

// DeleteToken revokes a token.
func (m *Manager) DeleteToken(id string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.set.Tokens = slices.DeleteFunc(m.set.Tokens, func(t Token) bool { return t.ID == id })
	return m.saveLocked()
}

// SetTOTP turns the second factor on (secret != "") or off for user.
func (m *Manager) SetTOTP(user, secret string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.set.TOTP == nil {
		m.set.TOTP = map[string]string{}
	}
	if secret == "" {
		delete(m.set.TOTP, user)
	} else {
		m.set.TOTP[user] = secret
	}
	return m.saveLocked()
}

// AdminGroups returns the groups whose members may sign in.
func (m *Manager) AdminGroups() []string {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]string(nil), m.set.AdminGroups...)
}

// SetAdminGroups changes them.
func (m *Manager) SetAdminGroups(g []string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.set.AdminGroups = g
	return m.saveLocked()
}

// NoAuth lets everyone in as root; only for development bound to localhost.
type NoAuth struct{}

func (NoAuth) Authenticate(context.Context, string, string) error { return nil }
