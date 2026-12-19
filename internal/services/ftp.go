package services

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/onurbaydas/haznedar/internal/engine"
	"github.com/onurbaydas/haznedar/internal/platform"
	"github.com/onurbaydas/haznedar/internal/storage"
)

// FTP serves the pools over FTP (vsftpd) to chosen users, who see /srv/haznedar as their root
// and reach what the shares' permissions allow them.
type FTP struct {
	Users []string `json:"users"`
	// TLS: "required" (FTPS only, the default), "optional" or "off" (plain FTP sends passwords
	// in clear text: only for trusted networks).
	TLS string `json:"tls"`
	// Passive ports for data connections.
	PassiveFrom int `json:"passiveFrom,omitempty"`
	PassiveTo   int `json:"passiveTo,omitempty"`
}

// SFTP gives chosen users file access over SSH without a shell: they are locked into
// /srv/haznedar (chroot) and can only transfer files.
type SFTP struct {
	Users []string `json:"users"`
}

var unixNameRE = regexp.MustCompile(`^[a-z_][a-z0-9_.-]{0,31}$`)

func checkUsers(users []string) error {
	if len(users) == 0 {
		return fmt.Errorf("choose who may use it")
	}
	for _, u := range users {
		if !unixNameRE.MatchString(u) || u == "root" {
			return fmt.Errorf("%q cannot be given access", u)
		}
	}
	return nil
}

func init() {
	register(Def{ID: "ftp", Title: "FTP", Pkgs: []platform.Pkg{platform.PkgVsftpd},
		Default: func() any { return &FTP{Users: []string{}, TLS: "required", PassiveFrom: 40000, PassiveTo: 40100} },
		Check: func(env Env, s any) error {
			f := s.(*FTP)
			if f.TLS == "" {
				f.TLS = "required"
			}
			if f.TLS != "required" && f.TLS != "optional" && f.TLS != "off" {
				return fmt.Errorf("TLS: required, optional or off")
			}
			if f.PassiveFrom == 0 {
				f.PassiveFrom, f.PassiveTo = 40000, 40100
			}
			if f.PassiveFrom < 1024 || f.PassiveTo > 65535 || f.PassiveTo < f.PassiveFrom || f.PassiveTo-f.PassiveFrom > 1000 {
				return fmt.Errorf("passive ports: a range of up to 1000 ports above 1023")
			}
			return checkUsers(f.Users)
		},
		Plan: ftpPlan,
	})
	register(Def{ID: "sftp", Title: "SFTP", Pkgs: []platform.Pkg{platform.PkgOpenSSH},
		Default: func() any { return &SFTP{Users: []string{}} },
		Check:   func(env Env, s any) error { return checkUsers(s.(*SFTP).Users) },
		Plan:    sftpPlan,
		Off: func(ctx context.Context, tx *engine.Tx, env Env) error {
			return reloadSSHD(ctx, tx, env.Host.OS.Family)
		},
	})
}

func vsftpdConf(f platform.Family) string {
	if f == platform.RHEL || f == platform.Fedora || f == platform.Alpine {
		return "/etc/vsftpd/vsftpd.conf"
	}
	return "/etc/vsftpd.conf"
}

const ftpUserList = "/etc/vsftpd.haznedar-users"
const ftpPAM = "/etc/pam.d/vsftpd-haznedar"

// VsftpdConfig renders vsftpd.conf.
func VsftpdConfig(f *FTP, certDir string) string {
	var b strings.Builder
	fmt.Fprintf(&b, `# Written by Haznedar; the previous file comes back when FTP is turned off.
listen=YES
listen_ipv6=NO
anonymous_enable=NO
local_enable=YES
write_enable=YES
local_umask=002
file_open_mode=0666
chroot_local_user=YES
local_root=%s
allow_writeable_chroot=NO
userlist_enable=YES
userlist_deny=NO
userlist_file=%s
pam_service_name=vsftpd-haznedar
pasv_enable=YES
pasv_min_port=%d
pasv_max_port=%d
seccomp_sandbox=NO
xferlog_enable=YES
dirmessage_enable=NO
use_localtime=YES
hide_ids=NO
secure_chroot_dir=/var/run/vsftpd/empty
`, storage.MountRoot, ftpUserList, f.PassiveFrom, f.PassiveTo)
	if f.TLS != "off" {
		force := "YES"
		if f.TLS == "optional" {
			force = "NO"
		}
		fmt.Fprintf(&b, `ssl_enable=YES
rsa_cert_file=%s
rsa_private_key_file=%s
force_local_logins_ssl=%s
force_local_data_ssl=%s
ssl_tlsv1=NO
ssl_sslv2=NO
ssl_sslv3=NO
require_ssl_reuse=NO
ssl_ciphers=HIGH
`, filepath.Join(certDir, "tls.crt"), filepath.Join(certDir, "tls.key"), force, force)
	}
	return b.String()
}

// pamStack is the system's own auth/account stack without pam_shells (share users have no
// login shell) and without pam_ftp's anonymous handling.
func pamStack(path func(string) string) string {
	exists := func(f string) bool { _, err := os.Stat(path("/etc/pam.d/" + f)); return err == nil }
	head := "# Written by Haznedar for FTP sign-in; removed when FTP is turned off.\n"
	switch {
	case exists("common-auth") && exists("common-account"):
		return head + "auth     include common-auth\naccount  include common-account\nsession  include common-session\n"
	case exists("password-auth"):
		return head + "auth     include password-auth\naccount  include password-auth\nsession  include password-auth\n"
	case exists("system-auth"):
		return head + "auth     include system-auth\naccount  include system-auth\nsession  include system-auth\n"
	}
	// No shared stack to include (Alpine, where PAM comes only as a dependency of vsftpd):
	// the passwords in /etc/shadow, as the system's own login checks them.
	return head + "auth     required pam_unix.so\naccount  required pam_unix.so\nsession  required pam_unix.so\n"
}

func ftpPlan(env Env, s any) engine.Plan {
	f := s.(*FTP)
	fam := env.Host.OS.Family
	svc := platform.ServiceName(platform.SvcVsftpd, fam)
	p := newPlan("Set up FTP", Owner("ftp"))
	p.add("Install vsftpd", "vsftpd", func(ctx context.Context, tx *engine.Tx) error {
		return tx.NeedPackages(ctx, platform.PkgVsftpd)
	})
	p.add("Write the FTP configuration", vsftpdConf(fam)+", "+ftpUserList+", "+ftpPAM, func(ctx context.Context, tx *engine.Tx) error {
		if err := tx.Mkdir(storage.MountRoot, 0o755); err != nil {
			return err
		}
		if err := tx.WriteFile(ftpPAM, []byte(pamStack(tx.Path)), engine.FileOpts{}); err != nil {
			return err
		}
		if err := tx.WriteFile(ftpUserList, []byte(strings.Join(f.Users, "\n")+"\n"), engine.FileOpts{Mode: 0o600}); err != nil {
			return err
		}
		if err := tx.Mkdir("/var/run/vsftpd/empty", 0o755); err != nil {
			return err
		}
		return tx.WriteFile(vsftpdConf(fam), []byte(VsftpdConfig(f, env.StateDir)), engine.FileOpts{Mode: 0o600, Reload: []string{svc}})
	})
	p.add("Give the FTP users a starting folder", "vsftpd needs each user's home folder to exist; accounts without one get "+storage.MountRoot, func(ctx context.Context, tx *engine.Tx) error {
		return ftpHomes(ctx, tx, env, f.Users)
	})
	if env.Host.SELinux {
		p.add("Let FTP write to the pools (SELinux)", "setsebool -P ftpd_full_access on", func(ctx context.Context, tx *engine.Tx) error {
			out, _ := tx.Run(ctx, "getsebool", "ftpd_full_access")
			if strings.Contains(out, "--> on") {
				return nil
			}
			return tx.SetBool(ctx, "ftpd_full_access", true)
		})
	}
	p.add("Start the FTP server", svc+"; ports 21/tcp and the passive range", func(ctx context.Context, tx *engine.Tx) error {
		if err := tx.NeedService(ctx, svc); err != nil {
			return err
		}
		if err := tx.Host().Services.Restart(ctx, svc); err != nil {
			return fmt.Errorf("vsftpd does not start with the configuration: %w", err)
		}
		return tx.NeedPorts(ctx, "21/tcp", platform.Port(fmt.Sprintf("%d-%d/tcp", f.PassiveFrom, f.PassiveTo)))
	})
	return p.Plan
}

// SSHDDropIn is Haznedar's sshd configuration file.
const SSHDDropIn = "/etc/ssh/sshd_config.d/50-haznedar-sftp.conf"

// SSHDConfig renders the drop-in: the users are locked into /srv/haznedar and can only use
// SFTP. A Match block in an included file ends with that file (sshd_config(5)), and the plan
// checks the result with sshd -T for a chosen user and for root.
func SSHDConfig(users []string) string {
	return fmt.Sprintf(`# Written by Haznedar; removed when SFTP is turned off.
Match User %s
	ChrootDirectory %s
	ForceCommand internal-sftp -u 0002
	AllowTcpForwarding no
	AllowAgentForwarding no
	PermitTunnel no
	X11Forwarding no
	PasswordAuthentication yes
`, strings.Join(users, ","), storage.MountRoot)
}

func reloadSSHD(ctx context.Context, tx *engine.Tx, fam platform.Family) error {
	svc := platform.ServiceName(platform.SvcSSH, fam)
	if st, _ := tx.Host().Services.State(ctx, svc); st.Active {
		return tx.Host().Services.Reload(ctx, svc)
	}
	return nil
}

// sshdValue reads one keyword from sshd -T output. Older OpenSSH prints keywords in lower case,
// OpenSSH 10.6 as they are written in sshd_config ("ChrootDirectory").
func sshdValue(out, key string) string {
	for _, l := range strings.Split(out, "\n") {
		if k, v, ok := strings.Cut(strings.TrimSpace(l), " "); ok && strings.EqualFold(k, key) {
			return strings.TrimSpace(v)
		}
	}
	return "none"
}

// includesDropIns says whether an sshd_config reads /etc/ssh/sshd_config.d/*.conf.
func includesDropIns(conf string) bool {
	for _, l := range strings.Split(conf, "\n") {
		f := strings.Fields(l)
		if len(f) >= 2 && strings.EqualFold(f[0], "Include") {
			for _, x := range f[1:] {
				if strings.HasPrefix(x, "/etc/ssh/sshd_config.d/") {
					return true
				}
			}
		}
	}
	return false
}

func sftpPlan(env Env, s any) engine.Plan {
	sf := s.(*SFTP)
	fam := env.Host.OS.Family
	p := newPlan("Set up SFTP", Owner("sftp"))
	p.add("Install the SSH server", "openssh-server", func(ctx context.Context, tx *engine.Tx) error {
		return tx.NeedPackages(ctx, platform.PkgOpenSSH)
	})
	p.add("Lock the SFTP users into the pools", SSHDDropIn, func(ctx context.Context, tx *engine.Tx) error {
		// openSUSE keeps the vendor file in /usr/etc/ssh and sshd reads it when /etc/ssh has none.
		main, err := os.ReadFile(tx.Path("/etc/ssh/sshd_config"))
		if errors.Is(err, fs.ErrNotExist) {
			main, err = os.ReadFile(tx.Path("/usr/etc/ssh/sshd_config"))
		}
		if err != nil {
			return err
		}
		if err := sftpShell(ctx, tx, sf.Users); err != nil {
			return err
		}
		if !includesDropIns(string(main)) {
			return fmt.Errorf("this system's sshd_config does not include /etc/ssh/sshd_config.d (OpenSSH before 8.2 or an edited file); add \"Include /etc/ssh/sshd_config.d/*.conf\" at its top first")
		}
		// ChrootDirectory must be owned by root and writable by nobody else.
		if err := tx.Mkdir(storage.MountRoot, 0o755); err != nil {
			return err
		}
		if st, err := os.Stat(tx.Path(storage.MountRoot)); err == nil && st.Mode().Perm()&0o022 != 0 {
			return fmt.Errorf("%s is writable by others; sshd refuses it as a chroot", storage.MountRoot)
		}
		if err := tx.Mkdir("/etc/ssh/sshd_config.d", 0o755); err != nil {
			return err
		}
		return tx.WriteFile(SSHDDropIn, []byte(SSHDConfig(sf.Users)), engine.FileOpts{Mode: 0o600, Reload: []string{platform.ServiceName(platform.SvcSSH, fam)}})
	})
	p.add("Check the SSH configuration", "sshd -t; sshd -T for an SFTP user and for root", func(ctx context.Context, tx *engine.Tx) error {
		if out, err := tx.Run(ctx, "sshd", "-t"); err != nil {
			return fmt.Errorf("sshd rejects the configuration: %v %s", err, out)
		}
		probe := func(user string) string {
			out, _ := tx.Run(ctx, "sshd", "-T", "-C", "user="+user+",host=probe,addr=192.0.2.1")
			return sshdValue(out, "chrootdirectory")
		}
		if got := probe(sf.Users[0]); got != storage.MountRoot {
			return fmt.Errorf("sshd does not apply the SFTP lock to %s (chroot %q): the drop-in is not read where expected", sf.Users[0], got)
		}
		if got := probe("root"); got != "none" {
			return fmt.Errorf("the SFTP lock would apply to other users too (root: %q); not applied", got)
		}
		return nil
	})
	p.add("Start or reload the SSH server", "port 22/tcp", func(ctx context.Context, tx *engine.Tx) error {
		svc := platform.ServiceName(platform.SvcSSH, fam)
		// Ubuntu 22.10 and later start sshd through ssh.socket; enabling ssh.service on top
		// would change how the admin's SSH starts.
		if st, _ := tx.Host().Services.State(ctx, "ssh.socket"); !st.Active {
			if err := tx.NeedService(ctx, svc); err != nil {
				return err
			}
		}
		if err := reloadSSHD(ctx, tx, fam); err != nil {
			return err
		}
		return tx.NeedPorts(ctx, platform.PortsSSH...)
	})
	return p.Plan
}

// ftpHomes makes the missing home folders of FTP users (share users are created without one):
// vsftpd refuses a sign-in whose home it cannot enter, even though it then locks the user into
// local_root. The folder is empty and owned by root; it is recorded per user and removed (when
// still empty) once the user leaves the FTP list or FTP is turned off. The account itself is
// not changed (usermod refuses while the user is connected). Directory (AD/LDAP) accounts are
// left alone.
func ftpHomes(ctx context.Context, tx *engine.Tx, env Env, users []string) error {
	want := map[string]bool{}
	for _, u := range users {
		want[Owner("ftp")+"/home:"+u] = true
	}
	for _, part := range env.Parts {
		if strings.HasPrefix(part, Owner("ftp")+"/home:") && !want[part] {
			if err := tx.RemoveOwner(ctx, part); err != nil {
				return err
			}
		}
	}
	passwd, err := os.ReadFile(tx.Path("/etc/passwd"))
	if err != nil {
		return err
	}
	for _, u := range users {
		owner := Owner("ftp") + "/home:" + u
		if hasPart(env, owner) {
			continue
		}
		home := ""
		for _, l := range strings.Split(string(passwd), "\n") {
			f := strings.Split(l, ":")
			if len(f) >= 7 && f[0] == u {
				home = f[5]
			}
		}
		if home == "" || !filepath.IsAbs(home) || home == "/" {
			continue // not a local account
		}
		if _, err := os.Stat(tx.Path(home)); err == nil {
			continue
		}
		if err := tx.As(owner).Mkdir(home, 0o755); err != nil {
			return err
		}
	}
	return nil
}

// SFTPShell is the login shell of SFTP users where sshd's PAM stack admits only shells listed
// in /etc/shells (pam_shells, as on Arch Linux), which nologin is not. It refuses every
// session like nologin does; sshd never runs it, as ForceCommand internal-sftp runs inside sshd.
// Only this shell is added to /etc/shells: nologin stays unlisted, so other accounts with it
// are refused as before.
const SFTPShell = "/usr/local/libexec/haznedar/sftp-only"

const sftpShellScript = `#!/bin/sh
# Written by Haznedar: the login shell of accounts that may only use SFTP.
echo "This account is for SFTP only." >&2
exit 1
`

// sftpShell gives the chosen users SFTPShell when pam_shells would refuse their shell; their
// own shell comes back when SFTP is turned off.
func sftpShell(ctx context.Context, tx *engine.Tx, users []string) error {
	read := func(p string) ([]byte, error) { return os.ReadFile(tx.Path(p)) }
	if !pamStackHas(read, "sshd", "pam_shells", 0) {
		return nil
	}
	blocked := shellBlocked(tx, users)
	if len(blocked) == 0 {
		return nil
	}
	for _, d := range []string{"/usr/local/libexec", "/usr/local/libexec/haznedar"} {
		if err := tx.Mkdir(d, 0o755); err != nil {
			return err
		}
	}
	if err := tx.WriteFile(SFTPShell, []byte(sftpShellScript), engine.FileOpts{Mode: 0o755}); err != nil {
		return err
	}
	if err := tx.EnsureLine("/etc/shells", SFTPShell, ""); err != nil {
		return err
	}
	for _, u := range blocked {
		// The undo puts the old shell back, unless the account is gone by then.
		undo := []string{"sh", "-c", `id -u "$1" >/dev/null 2>&1 || exit 0; usermod -s "$2" "$1"`, "sh", u[0], u[1]}
		if err := tx.NeedBaseTool(ctx, platform.PkgShadow); err != nil {
			return err
		}
		if err := tx.Exec(ctx, "SFTP shell for "+u[0], []string{"usermod", "-s", SFTPShell, u[0]}, undo, false); err != nil {
			return err
		}
	}
	return nil
}

// shellBlocked lists the chosen users (name, shell) whose shell is not in /etc/shells.
func shellBlocked(tx *engine.Tx, users []string) [][2]string {
	shells, _ := os.ReadFile(tx.Path("/etc/shells"))
	listed := map[string]bool{}
	for _, l := range strings.Split(string(shells), "\n") {
		listed[strings.TrimSpace(l)] = true
	}
	passwd, _ := os.ReadFile(tx.Path("/etc/passwd"))
	want := map[string]bool{}
	for _, u := range users {
		want[u] = true
	}
	var out [][2]string
	for _, l := range strings.Split(string(passwd), "\n") {
		f := strings.Split(l, ":")
		if len(f) == 7 && want[f[0]] && !listed[f[6]] {
			out = append(out, [2]string{f[0], f[6]})
		}
	}
	return out
}

// pamStackHas says whether the PAM service file (or a file it includes) uses module.
func pamStackHas(read func(string) ([]byte, error), service, module string, depth int) bool {
	if depth > 5 || strings.ContainsAny(service, "/.") {
		return false
	}
	b, err := read("/etc/pam.d/" + service)
	if err != nil {
		b, err = read("/usr/lib/pam.d/" + service)
		if err != nil {
			return false
		}
	}
	for _, l := range strings.Split(string(b), "\n") {
		f := strings.Fields(l)
		if len(f) == 0 || strings.HasPrefix(f[0], "#") {
			continue
		}
		if f[0] == "@include" && len(f) > 1 {
			if pamStackHas(read, f[1], module, depth+1) {
				return true
			}
			continue
		}
		if len(f) < 3 || !strings.HasPrefix(strings.TrimPrefix(f[0], "-"), "auth") {
			continue
		}
		if f[1] == "include" || f[1] == "substack" {
			if pamStackHas(read, f[2], module, depth+1) {
				return true
			}
			continue
		}
		for _, x := range f[1:] {
			if strings.TrimSuffix(filepath.Base(x), ".so") == module {
				return true
			}
		}
	}
	return false
}
