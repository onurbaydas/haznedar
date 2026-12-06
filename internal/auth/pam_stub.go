//go:build !(linux && cgo && pam)

package auth

import (
	"context"
	"errors"
)

// PAMAvailable reports whether this binary was built with PAM (-tags pam).
const PAMAvailable = false

// PAM is unavailable in this build; release builds always have it.
type PAM struct{ Service string }

func (PAM) Authenticate(context.Context, string, string) error {
	return errors.New("this build has no PAM support; build with -tags pam")
}
