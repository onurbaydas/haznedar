package storage

import "testing"

func TestUnitName(t *testing.T) {
	cases := map[string]string{
		"/srv/haznedar/tank":    "srv-haznedar-tank.mount",
		"/srv/haznedar/my-pool": `srv-haznedar-my\x2dpool.mount`,
		"/mnt/a b":              `mnt-a\x20b.mount`,
		"/":                     "-.mount",
	}
	for in, want := range cases {
		if got := UnitName(in, "mount"); got != want {
			t.Errorf("%s: %s want %s", in, got, want)
		}
	}
}
