//go:build !(linux && cgo && shadow)

package auth

import (
	"context"
	"errors"
)

// ShadowAvailable reports whether this binary was built with the /etc/shadow check
// (-tags shadow).
const ShadowAvailable = false

// Shadow is unavailable in this build; the musl release build has it.
type Shadow struct{ Path string }

func (Shadow) Authenticate(context.Context, string, string) error {
	return errors.New("this build has no /etc/shadow support; build with -tags shadow")
}
