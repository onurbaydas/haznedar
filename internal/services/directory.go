package services

import (
	"context"
	"fmt"
	"os"
	"regexp"
	"strings"

	"github.com/onurbaydas/haznedar/internal/engine"
	"github.com/onurbaydas/haznedar/internal/platform"
	"github.com/onurbaydas/haznedar/internal/sysrun"
)

// Directory joins the server to Active Directory (realmd with Samba's winbind, so domain users
// and groups get SMB access with their own passwords and Kerberos), or reads users and groups
// from an LDAP server (SSSD: for NFS, SFTP, FTP and WebDAV; SMB with LDAP users needs Samba's
// LDAP password back end, which Haznedar does not set up).
type Directory struct {
	Kind string `json:"kind"` // ad or ldap
	// AD
	Domain       string `json:"domain,omitempty"`       // corp.example.com
	OU           string `json:"ou,omitempty"`           // where the computer account goes (optional)
	AdminUser    string `json:"adminUser,omitempty"`    // used once to join; not kept
	AdminPass    string `json:"adminPass,omitempty"`    // used once to join; not kept
	ComputerName string `json:"computerName,omitempty"` // default: the host name
	// LDAP
	URI          string `json:"uri,omitempty"`    // ldaps://ldap.example.com
	BaseDN       string `json:"baseDn,omitempty"` // dc=example,dc=com
	BindDN       string `json:"bindDn,omitempty"`
	BindPassword string `json:"bindPassword,omitempty"`
	StartTLS     bool   `json:"startTls,omitempty"`
}

var (
	domainRE = regexp.MustCompile(`^[A-Za-z0-9]([A-Za-z0-9-]*[A-Za-z0-9])?(\.[A-Za-z0-9]([A-Za-z0-9-]*[A-Za-z0-9])?)+$`)
	dnRE     = regexp.MustCompile(`^[^\n\r]{1,512}$`)
	ldapRE   = regexp.MustCompile(`^ldaps?://[A-Za-z0-9.:\[\]-]+/?$`)
)

// directoryFiles are the files joining a directory may change (realmd, authselect,
// pam-auth-update and the packages' own scripts): each is kept as it was and put back when the
// server leaves the directory.
var directoryFiles = []string{
	"/etc/samba/smb.conf", "/etc/krb5.conf", "/etc/nsswitch.conf", "/etc/sssd/sssd.conf",
	"/etc/pam.d/common-auth", "/etc/pam.d/common-account", "/etc/pam.d/common-session", "/etc/pam.d/common-password",
	"/etc/pam.d/system-auth", "/etc/pam.d/password-auth", "/etc/authselect/authselect.conf",
	"/etc/authselect/system-auth", "/etc/authselect/password-auth", "/etc/authselect/nsswitch.conf",
}

func init() {
	register(Def{ID: "directory", Title: "directory service", Pkgs: []platform.Pkg{platform.PkgSSSD},
		Default: func() any { return &Directory{Kind: "ad"} },
		Check: func(env Env, s any) error {
			d := s.(*Directory)
			switch d.Kind {
			case "ad":
				if _, ok := platform.Spec(platform.PkgRealmd, env.Host.OS.Family); !ok {
					return fmt.Errorf("joining a domain needs realmd, which this system does not package")
				}
				if !domainRE.MatchString(d.Domain) {
					return fmt.Errorf("give the domain's DNS name (corp.example.com)")
				}
				if d.OU != "" && !dnRE.MatchString(d.OU) {
					return fmt.Errorf("the OU is one line")
				}
				if d.ComputerName != "" && !regexp.MustCompile(`^[A-Za-z0-9-]{1,15}$`).MatchString(d.ComputerName) {
					return fmt.Errorf("a computer name has up to 15 letters, digits and -")
				}
			case "ldap":
				if !ldapRE.MatchString(d.URI) {
					return fmt.Errorf("give the LDAP server as ldaps://host or ldap://host")
				}
				if !dnRE.MatchString(d.BaseDN) || (d.BindDN != "" && !dnRE.MatchString(d.BindDN)) || strings.ContainsAny(d.BindPassword, "\n\r") {
					return fmt.Errorf("the base DN, bind DN and password are one line each")
				}
				if strings.HasPrefix(d.URI, "ldap://") && !d.StartTLS {
					return fmt.Errorf("use ldaps:// or StartTLS: passwords must not cross the network in clear text")
				}
			default:
				return fmt.Errorf("Active Directory (ad) or LDAP (ldap)")
			}
			return nil
		},
		Plan: directoryPlan,
		Off: func(ctx context.Context, tx *engine.Tx, env Env) error {
			// smb.conf came back as it was before the join; shares made since then still need
			// their include line.
			if _, err := os.Stat(tx.Path("/etc/samba/haznedar.conf")); err == nil {
				if b, err := os.ReadFile(tx.Path("/etc/samba/smb.conf")); err == nil && !strings.Contains(string(b), "include = /etc/samba/haznedar.conf") {
					s := string(b)
					if !strings.HasSuffix(s, "\n") {
						s += "\n"
					}
					_ = os.WriteFile(tx.Path("/etc/samba/smb.conf"), []byte(s+"include = /etc/samba/haznedar.conf\n"), 0o644)
				}
			}
			_, _ = tx.Run(ctx, "smbcontrol", "all", "reload-config")
			return nil
		},
		Status: func(ctx context.Context, env Env, s any) any {
			d := s.(*Directory)
			if d.Kind == "ad" {
				out, err := sysrun.Run(ctx, env.Host.Runner, "wbinfo", "-t")
				return map[string]any{"trust": err == nil, "detail": strings.TrimSpace(out)}
			}
			_, err := sysrun.Run(ctx, env.Host.Runner, "sssctl", "domain-status", "haznedar", "-o")
			return map[string]any{"online": err == nil}
		},
	})
}

// Public strips the secrets used only while joining.
func (d *Directory) Public() *Directory {
	c := *d
	c.AdminPass, c.BindPassword = "", ""
	return &c
}

func preserveDirectoryFiles(ctx context.Context, tx *engine.Tx) error {
	for _, f := range directoryFiles {
		if err := tx.Preserve("directory-file:"+f, f); err != nil {
			return err
		}
		if err := tx.Snapshot(f); err != nil {
			return err
		}
	}
	for _, f := range []string{"/etc/krb5.keytab", "/etc/sssd/sssd.conf"} {
		if err := tx.WillCreate(f); err != nil {
			return err
		}
	}
	return nil
}

func directoryPlan(env Env, s any) engine.Plan {
	d := s.(*Directory)
	if d.Kind == "ldap" {
		return ldapPlan(env, d)
	}
	p := newPlan("Join the domain "+d.Domain, Owner("directory"))
	p.add("Install the domain tools", "realmd, adcli, Kerberos, Samba winbind", func(ctx context.Context, tx *engine.Tx) error {
		return tx.NeedPackages(ctx, platform.PkgRealmd, platform.PkgADCli, platform.PkgKrb5, platform.PkgSamba, platform.PkgWinbind)
	})
	p.add("Find the domain", "realm discover "+d.Domain+" (the server's DNS must know the domain controllers)", func(ctx context.Context, tx *engine.Tx) error {
		out, err := tx.Run(ctx, "realm", "discover", d.Domain)
		if err != nil || !strings.Contains(out, "active-directory") {
			return fmt.Errorf("the domain %s cannot be found: set this server's DNS to the domain controllers and try again (%v)", d.Domain, err)
		}
		return nil
	})
	p.add("Keep the system's configuration as it is", "smb.conf, krb5.conf, nsswitch.conf, PAM: put back when the server leaves the domain", func(ctx context.Context, tx *engine.Tx) error {
		return preserveDirectoryFiles(ctx, tx)
	})
	p.add("Join the domain", "realm join --membership-software=samba --client-software=winbind", func(ctx context.Context, tx *engine.Tx) error {
		if d.AdminUser == "" || d.AdminPass == "" {
			return fmt.Errorf("give a domain account that may join computers, with its password (used once, not kept)")
		}
		argv := []string{"realm", "join", "--membership-software=samba", "--client-software=winbind", "--user=" + d.AdminUser}
		if d.OU != "" {
			argv = append(argv, "--computer-ou="+d.OU)
		}
		if d.ComputerName != "" {
			argv = append(argv, "--computer-name="+d.ComputerName)
		}
		argv = append(argv, d.Domain)
		if err := tx.Undoable("leave the domain "+d.Domain, []string{"realm", "leave", d.Domain}, false); err != nil {
			return err
		}
		if _, err := tx.RunCmd(ctx, sysrun.Cmd{Argv: argv, Stdin: []byte(d.AdminPass + "\n"), Secret: true}); err != nil {
			return fmt.Errorf("joining failed: %w", err)
		}
		return nil
	})
	p.add("Check the trust", "wbinfo -t; domain users are visible", func(ctx context.Context, tx *engine.Tx) error {
		for _, svc := range []string{"winbind"} {
			if st, _ := tx.Host().Services.State(ctx, svc); st.Exists && !st.Active {
				if err := tx.NeedService(ctx, svc); err != nil {
					return err
				}
			}
		}
		var err error
		for i := 0; i < 20; i++ {
			if _, err = tx.Run(ctx, "wbinfo", "-t"); err == nil {
				break
			}
			sleep(ctx, 1)
		}
		if err != nil {
			return fmt.Errorf("the domain trust does not work: %w", err)
		}
		if _, err := tx.Run(ctx, "wbinfo", "-u"); err != nil {
			return fmt.Errorf("domain users cannot be listed: %w", err)
		}
		// Samba reads the new [global] settings realmd wrote.
		_, _ = tx.Run(ctx, "smbcontrol", "all", "reload-config")
		return nil
	})
	return p.Plan
}

// SSSDConfig renders sssd.conf for an LDAP directory.
func SSSDConfig(d *Directory) string {
	var b strings.Builder
	fmt.Fprintf(&b, `# Written by Haznedar; the previous state comes back when the directory is turned off.
[sssd]
services = nss, pam
domains = haznedar

[domain/haznedar]
id_provider = ldap
auth_provider = ldap
ldap_uri = %s
ldap_search_base = %s
ldap_tls_reqcert = demand
cache_credentials = true
enumerate = false
`, d.URI, d.BaseDN)
	if d.StartTLS {
		b.WriteString("ldap_id_use_start_tls = true\n")
	}
	if d.BindDN != "" {
		fmt.Fprintf(&b, "ldap_default_bind_dn = %s\nldap_default_authtok_type = password\nldap_default_authtok = %s\n", d.BindDN, d.BindPassword)
	}
	return b.String()
}

func ldapPlan(env Env, d *Directory) engine.Plan {
	p := newPlan("Use the LDAP directory "+d.URI, Owner("directory"))
	p.add("Install SSSD", "sssd", func(ctx context.Context, tx *engine.Tx) error {
		return tx.NeedPackages(ctx, platform.PkgSSSD)
	})
	p.add("Keep the system's configuration as it is", "nsswitch.conf, PAM, sssd.conf: put back when the directory is turned off", func(ctx context.Context, tx *engine.Tx) error {
		return preserveDirectoryFiles(ctx, tx)
	})
	p.add("Configure SSSD", "/etc/sssd/sssd.conf", func(ctx context.Context, tx *engine.Tx) error {
		if err := tx.Mkdir("/etc/sssd", 0o711); err != nil {
			return err
		}
		if err := os.WriteFile(tx.Path("/etc/sssd/sssd.conf"), []byte(SSSDConfig(d)), 0o600); err != nil {
			return err
		}
		// Point NSS and PAM at SSSD the distribution's way.
		if _, err := os.Stat(tx.Path("/usr/bin/authselect")); err == nil {
			if _, err := tx.Run(ctx, "authselect", "select", "sssd", "--force"); err != nil {
				return err
			}
		} else if _, err := os.Stat(tx.Path("/usr/sbin/pam-auth-update")); err == nil {
			if _, err := tx.Run(ctx, "pam-auth-update", "--package", "--enable", "sss"); err != nil {
				return err
			}
			if b, err := os.ReadFile(tx.Path("/etc/nsswitch.conf")); err == nil && !strings.Contains(string(b), "sss") {
				s := strings.Replace(string(b), "\npasswd:", "\npasswd: sss", 1)
				s = strings.Replace(s, "\ngroup:", "\ngroup: sss", 1)
				_ = os.WriteFile(tx.Path("/etc/nsswitch.conf"), []byte(s), 0o644)
			}
		}
		if err := tx.NeedService(ctx, "sssd"); err != nil {
			return err
		}
		return tx.Host().Services.Restart(ctx, "sssd")
	})
	p.add("Check the directory", "sssctl domain-status", func(ctx context.Context, tx *engine.Tx) error {
		var err error
		for i := 0; i < 15; i++ {
			if _, err = tx.Run(ctx, "sssctl", "domain-status", "haznedar", "-o"); err == nil {
				return nil
			}
			sleep(ctx, 1)
		}
		return fmt.Errorf("SSSD cannot reach the LDAP server: %w", err)
	})
	return p.Plan
}
