package auth

import (
	"bufio"
	"errors"
	"os"
	"strconv"
	"strings"
	"time"
)

// shadowEntry is one line of /etc/shadow (shadow(5)).
type shadowEntry struct {
	Name     string
	Hash     string
	LastChg  int // days since 1970-01-01; 0: must change at next login; -1: empty
	Max      int // -1: empty (no maximum)
	Inactive int // -1: empty
	Expire   int // -1: empty (never)
}

func shadowDays(s string) int {
	if s == "" {
		return -1
	}
	n, err := strconv.Atoi(s)
	if err != nil {
		return -1
	}
	return n
}

// lookupShadow finds user's entry in the shadow file at path.
func lookupShadow(path, user string) (shadowEntry, error) {
	f, err := os.Open(path)
	if err != nil {
		return shadowEntry{}, err
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		p := strings.Split(sc.Text(), ":")
		if len(p) < 8 || p[0] != user {
			continue
		}
		return shadowEntry{Name: p[0], Hash: p[1], LastChg: shadowDays(p[2]), Max: shadowDays(p[4]),
			Inactive: shadowDays(p[6]), Expire: shadowDays(p[7])}, nil
	}
	if err := sc.Err(); err != nil {
		return shadowEntry{}, err
	}
	return shadowEntry{}, errors.New("no such account")
}

// usable reports whether the account may sign in with a password on day today (days since
// 1970-01-01), the way shadow's own login does: no locked or empty password, not expired, and
// no password change pending (Haznedar cannot ask for a new one).
func (e shadowEntry) usable(today int) bool {
	h := e.Hash
	if h == "" || strings.HasPrefix(h, "!") || strings.HasPrefix(h, "*") || !strings.HasPrefix(h, "$") {
		return false // empty, locked, no password, or the old DES format
	}
	if e.Expire >= 0 && today >= e.Expire {
		return false // the account expired
	}
	if e.LastChg == 0 {
		return false // the password must be changed first
	}
	if e.LastChg > 0 && e.Max >= 0 && e.Max < 99999 && today >= e.LastChg+e.Max {
		return false // the password expired (a change at a console is needed)
	}
	return true
}

func daysSinceEpoch(t time.Time) int { return int(t.Unix() / 86400) }
