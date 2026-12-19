package auth

import (
	"os"
	"path/filepath"
	"testing"
)

func TestShadowLookup(t *testing.T) {
	p := filepath.Join(t.TempDir(), "shadow")
	_ = os.WriteFile(p, []byte("root:*:20000:0:::::\nalice:$6$salt$hash:20000:0:99999:7:::\n"), 0o600)
	e, err := lookupShadow(p, "alice")
	if err != nil || e.Hash != "$6$salt$hash" || e.LastChg != 20000 || e.Max != 99999 || e.Expire != -1 {
		t.Fatalf("%+v %v", e, err)
	}
	if _, err := lookupShadow(p, "bob"); err == nil {
		t.Fatal("bob found")
	}
}

func TestShadowUsable(t *testing.T) {
	today := 20500
	ok := shadowEntry{Hash: "$6$s$h", LastChg: 20000, Max: -1, Inactive: -1, Expire: -1}
	cases := []struct {
		name string
		e    shadowEntry
		want bool
	}{
		{"normal", ok, true},
		{"no maximum", func() shadowEntry { e := ok; e.Max = 99999; return e }(), true},
		{"locked", func() shadowEntry { e := ok; e.Hash = "!$6$s$h"; return e }(), false},
		{"no password", func() shadowEntry { e := ok; e.Hash = "*"; return e }(), false},
		{"empty password", func() shadowEntry { e := ok; e.Hash = ""; return e }(), false},
		{"DES", func() shadowEntry { e := ok; e.Hash = "abJnggxhB/yWI"; return e }(), false},
		{"account expired", func() shadowEntry { e := ok; e.Expire = today; return e }(), false},
		{"account expires later", func() shadowEntry { e := ok; e.Expire = today + 1; return e }(), true},
		{"change forced", func() shadowEntry { e := ok; e.LastChg = 0; return e }(), false},
		{"password expired", func() shadowEntry { e := ok; e.Max = 400; return e }(), false},
		{"password still valid", func() shadowEntry { e := ok; e.Max = 600; return e }(), true},
	}
	for _, c := range cases {
		if got := c.e.usable(today); got != c.want {
			t.Errorf("%s: %v, want %v", c.name, got, c.want)
		}
	}
}
