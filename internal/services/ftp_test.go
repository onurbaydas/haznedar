package services

import "testing"

func TestIncludesDropIns(t *testing.T) {
	for conf, want := range map[string]bool{
		"Include /etc/ssh/sshd_config.d/*.conf\nPort 22\n":                                   true,
		"# Include /etc/ssh/sshd_config.d/*.conf\n":                                          false,
		"Include /usr/etc/ssh/sshd_config.d/*.conf\n":                                        false,
		"Include /etc/ssh/sshd_config.d/*.conf\nInclude /usr/etc/ssh/sshd_config.d/*.conf\n": true,
		"include /etc/crypto-policies/back-ends/opensshserver.config\nPort 22\n":             false,
	} {
		if got := includesDropIns(conf); got != want {
			t.Errorf("%q: %v", conf, got)
		}
	}
}

func TestSSHDValue(t *testing.T) {
	if v := sshdValue("port 22\nchrootdirectory /srv/haznedar\n", "chrootdirectory"); v != "/srv/haznedar" {
		t.Error(v)
	}
	if v := sshdValue("Port 22\nChrootDirectory /srv/haznedar\n", "chrootdirectory"); v != "/srv/haznedar" {
		t.Error(v)
	}
	if v := sshdValue("port 22\n", "chrootdirectory"); v != "none" {
		t.Error(v)
	}
}
