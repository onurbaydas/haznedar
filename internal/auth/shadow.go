//go:build linux && cgo && shadow

package auth

// Password check against /etc/shadow with the C library's crypt(3), for systems whose
// accounts are not managed through PAM (Alpine Linux: musl's crypt supports the $1$, $2b$,
// $5$ and $6$ formats).

/*
#cgo LDFLAGS: -lcrypt
#include <crypt.h>
#include <stdlib.h>
*/
import "C"

import (
	"context"
	"crypto/subtle"
	"sync"
	"time"
	"unsafe"
)

// ShadowAvailable reports whether this binary was built with the /etc/shadow check
// (-tags shadow).
const ShadowAvailable = true

var cryptMu sync.Mutex // crypt(3) returns a static buffer

// Shadow checks passwords against /etc/shadow.
type Shadow struct{ Path string }

func (s Shadow) Authenticate(_ context.Context, user, password string) error {
	path := s.Path
	if path == "" {
		path = "/etc/shadow"
	}
	e, err := lookupShadow(path, user)
	if err != nil || !e.usable(daysSinceEpoch(time.Now())) || password == "" {
		return ErrBadCredentials
	}
	cpw, chash := C.CString(password), C.CString(e.Hash)
	defer C.free(unsafe.Pointer(cpw))
	defer C.free(unsafe.Pointer(chash))
	cryptMu.Lock()
	out := C.crypt(cpw, chash)
	var got string
	if out != nil {
		got = C.GoString(out)
	}
	cryptMu.Unlock()
	if got == "" || subtle.ConstantTimeCompare([]byte(got), []byte(e.Hash)) != 1 {
		return ErrBadCredentials
	}
	return nil
}
