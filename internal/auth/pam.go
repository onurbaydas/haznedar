//go:build linux && cgo && pam

package auth

// libpam binding: github.com/msteinert/pam/v2 (BSD-2-Clause).

import (
	"context"
	"errors"

	"github.com/msteinert/pam/v2"
)

// PAMAvailable reports whether this binary was built with PAM (-tags pam).
const PAMAvailable = true

// PAM checks passwords through the PAM service /etc/pam.d/haznedar, which includes the
// system's own auth and account stacks: local users, SSSD/AD/LDAP users and lockout policies
// all work the way the admin configured them.
type PAM struct{ Service string }

func (p PAM) Authenticate(_ context.Context, user, password string) error {
	svc := p.Service
	if svc == "" {
		svc = "haznedar"
	}
	t, err := pam.StartFunc(svc, user, func(s pam.Style, _ string) (string, error) {
		switch s {
		case pam.PromptEchoOff, pam.PromptEchoOn:
			return password, nil
		case pam.ErrorMsg, pam.TextInfo:
			return "", nil
		}
		return "", errors.New("unsupported PAM conversation")
	})
	if err != nil {
		return err
	}
	defer func() { _ = t.End() }()
	if err := t.Authenticate(pam.DisallowNullAuthtok); err != nil {
		return ErrBadCredentials
	}
	if err := t.AcctMgmt(pam.DisallowNullAuthtok); err != nil {
		return ErrBadCredentials // expired or locked accounts stay out too
	}
	return nil
}
