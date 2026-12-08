package services

import (
	"os"
	"testing"
)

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

func TestPamStackHas(t *testing.T) {
	files := map[string]string{
		// Arch
		"/etc/pam.d/sshd":                "#%PAM-1.0\nauth      include   system-remote-login\naccount   include   system-remote-login\n",
		"/etc/pam.d/system-remote-login": "auth      include   system-login\n",
		"/etc/pam.d/system-login":        "auth       required   pam_shells.so\nauth       requisite  pam_nologin.so\n",
		// Debian
		"/usr/lib/pam.d/deb-sshd": "@include common-auth\naccount    required     pam_nologin.so\n",
		"/etc/pam.d/common-auth":  "auth\t[success=1 default=ignore]\tpam_unix.so nullok\nauth\trequisite\t\t\tpam_deny.so\n",
	}
	read := func(p string) ([]byte, error) {
		if s, ok := files[p]; ok {
			return []byte(s), nil
		}
		return nil, os.ErrNotExist
	}
	if !pamStackHas(read, "sshd", "pam_shells", 0) {
		t.Error("Arch: pam_shells not found")
	}
	if pamStackHas(read, "deb-sshd", "pam_shells", 0) {
		t.Error("Debian: pam_shells found")
	}
	if pamStackHas(read, "../etc/passwd", "pam_shells", 0) {
		t.Error("path in a service name")
	}
}
