package auth

import (
	"context"
	"errors"
	"testing"
	"time"
)

type pw map[string]string

func (p pw) Authenticate(_ context.Context, u, pass string) error {
	if p[u] == pass && pass != "" {
		return nil
	}
	return ErrBadCredentials
}

func TestLoginLockoutAndSession(t *testing.T) {
	m, err := NewManager(pw{"root": "s3cret"}, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	s, err := m.Login(ctx, "root", "s3cret", "", "1.2.3.4")
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := m.Session(s.Token); !ok {
		t.Fatal("session missing")
	}
	m.Logout(s.Token)
	if _, ok := m.Session(s.Token); ok {
		t.Fatal("session survived logout")
	}
	for i := 0; i < maxFails; i++ {
		m.Login(ctx, "root", "nope", "", "5.6.7.8")
	}
	if _, err := m.Login(ctx, "root", "s3cret", "", "5.6.7.8"); !errors.Is(err, ErrLocked) {
		t.Fatalf("expected lockout, got %v", err)
	}
}

func TestTOTP(t *testing.T) {
	// RFC 6238 appendix B, SHA-1 secret "12345678901234567890" at T=59 → 94287082 (8 digits);
	// the 6-digit code is the last six digits.
	secret := "GEZDGNBVGY3TQOJQGEZDGNBVGY3TQOJQ"
	if !VerifyTOTP(secret, "287082", time.Unix(59, 0)) {
		t.Fatal("RFC vector rejected")
	}
	if VerifyTOTP(secret, "287083", time.Unix(59, 0)) {
		t.Fatal("wrong code accepted")
	}
}

func TestTokens(t *testing.T) {
	m, _ := NewManager(pw{}, t.TempDir())
	tok, secret, err := m.NewToken("root", "backup script")
	if err != nil {
		t.Fatal(err)
	}
	if u, ok := m.CheckToken(secret); !ok || u != "root" {
		t.Fatal("token rejected")
	}
	m.DeleteToken(tok.ID)
	if _, ok := m.CheckToken(secret); ok {
		t.Fatal("revoked token accepted")
	}
}
