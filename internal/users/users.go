// Package users manages the people and groups who use the shares: a system account (no home,
// no shell unless SFTP needs it) plus a Samba password, kept in step.
package users

import (
	"bufio"
	"context"
	"fmt"
	"os"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/onurbaydas/haznedar/internal/engine"
	"github.com/onurbaydas/haznedar/internal/platform"
	"github.com/onurbaydas/haznedar/internal/shares"
	"github.com/onurbaydas/haznedar/internal/sysrun"
)

// User is an account that can use shares.
type User struct {
	Name     string   `json:"name"`
	UID      int      `json:"uid"`
	FullName string   `json:"fullName,omitempty"`
	Groups   []string `json:"groups,omitempty"`
	Shell    string   `json:"shell,omitempty"`
	SMB      bool     `json:"smb"`     // has a Samba password
	Managed  bool     `json:"managed"` // created by Haznedar (deleting it is allowed)
	System   bool     `json:"system"`  // uid < 1000 or root: listed for completeness, not editable
}

// Group is a group of users.
type Group struct {
	Name    string   `json:"name"`
	GID     int      `json:"gid"`
	Members []string `json:"members"`
	Managed bool     `json:"managed"`
}

// The account databases; tests point them elsewhere.
var (
	passwdPath = "/etc/passwd"
	groupPath  = "/etc/group"
)

var nameRE = regexp.MustCompile(`^[a-z_][a-z0-9_-]{0,31}$`)

// ValidName checks a user or group name (the portable subset of what useradd accepts).
func ValidName(n string) error {
	if !nameRE.MatchString(n) {
		return fmt.Errorf("%q: use up to 32 lower-case letters, digits, _ and -, starting with a letter", n)
	}
	return nil
}

// Owner is the ledger owner of a user's records.
func Owner(name string) string { return "user:" + name }

// GroupOwner is the ledger owner of a group's records.
func GroupOwner(name string) string { return "group:" + name }

func readDB(path string) [][]string {
	f, err := os.Open(path)
	if err != nil {
		return nil
	}
	defer f.Close()
	var out [][]string
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		l := sc.Text()
		if l == "" || strings.HasPrefix(l, "#") {
			continue
		}
		out = append(out, strings.Split(l, ":"))
	}
	return out
}

// List returns local users (uid >= 1000 and root) and groups; managed marks those Haznedar
// created, smb those with a Samba password.
func List(ctx context.Context, r sysrun.Runner, managed map[string]bool) ([]User, []Group) {
	smb := map[string]bool{}
	if out, err := sysrun.Run(ctx, r, "pdbedit", "-L"); err == nil {
		for _, l := range strings.Split(out, "\n") {
			if n, _, ok := strings.Cut(l, ":"); ok {
				smb[n] = true
			}
		}
	}
	memberOf := map[string][]string{}
	var groups []Group
	for _, g := range readDB(groupPath) {
		if len(g) < 4 {
			continue
		}
		gid, _ := strconv.Atoi(g[2])
		var members []string
		for _, m := range strings.Split(g[3], ",") {
			if m != "" {
				members = append(members, m)
				memberOf[m] = append(memberOf[m], g[0])
			}
		}
		if gid >= 1000 && gid < 60000 || managed["group:"+g[0]] {
			groups = append(groups, Group{Name: g[0], GID: gid, Members: members, Managed: managed["group:"+g[0]]})
		}
	}
	var users []User
	for _, u := range readDB(passwdPath) {
		if len(u) < 7 {
			continue
		}
		uid, _ := strconv.Atoi(u[2])
		if (uid < 1000 && uid != 0) || uid >= 60000 {
			continue
		}
		full, _, _ := strings.Cut(u[4], ",")
		users = append(users, User{Name: u[0], UID: uid, FullName: full, Shell: u[6], Groups: memberOf[u[0]], SMB: smb[u[0]],
			Managed: managed["user:"+u[0]], System: uid == 0})
	}
	sort.Slice(users, func(i, j int) bool { return users[i].Name < users[j].Name })
	sort.Slice(groups, func(i, j int) bool { return groups[i].Name < groups[j].Name })
	return users, groups
}

// Exists reports whether a system user exists.
func Exists(name string) bool {
	for _, u := range readDB(passwdPath) {
		if len(u) > 0 && u[0] == name {
			return true
		}
	}
	return false
}

// GroupExists reports whether a system group exists.
func GroupExists(name string) bool {
	for _, g := range readDB(groupPath) {
		if len(g) > 0 && g[0] == name {
			return true
		}
	}
	return false
}

// Request creates or changes a user.
type Request struct {
	Name     string   `json:"name"`
	FullName string   `json:"fullName,omitempty"`
	Password string   `json:"password,omitempty"`
	Groups   []string `json:"groups,omitempty"`
	SFTP     bool     `json:"sftp,omitempty"` // needs a login shell restricted by sshd to SFTP
}

func nologin(r sysrun.Runner) string {
	for _, p := range []string{"/usr/sbin/nologin", "/sbin/nologin", "/usr/bin/nologin"} {
		if r.LookPath(p) {
			return p
		}
	}
	return "/bin/false"
}

// CreatePlan creates a user with a Samba password.
func CreatePlan(req Request) engine.Plan {
	p := engine.Plan{Title: "Create user " + req.Name, Owner: Owner(req.Name)}
	p.Steps = append(p.Steps,
		engine.Step{Title: "Install Samba (for the password database)", Detail: "smbpasswd, pdbedit", Do: func(ctx context.Context, tx *engine.Tx) error {
			if err := tx.NeedPackages(ctx, platform.PkgSamba); err != nil {
				return err
			}
			return shares.EnsureSMBConf(tx)
		}},
		engine.Step{Title: "Create the account", Detail: "useradd --no-create-home, no login shell", Do: func(ctx context.Context, tx *engine.Tx) error {
			if Exists(req.Name) {
				return fmt.Errorf("a user named %s already exists", req.Name)
			}
			if err := tx.NeedBaseTool(ctx, platform.PkgShadow); err != nil {
				return err
			}
			argv := []string{"useradd", "-M", "-s", nologin(tx.Host().Runner)}
			if req.FullName != "" {
				argv = append(argv, "-c", strings.ReplaceAll(req.FullName, ":", " "))
			}
			if len(req.Groups) > 0 {
				argv = append(argv, "-G", strings.Join(req.Groups, ","))
			}
			argv = append(argv, req.Name)
			return tx.Exec(ctx, "create user "+req.Name, argv, userUndo(req.Name), false)
		}},
		engine.Step{Title: "Set the password", Detail: "chpasswd and smbpasswd, password passed on stdin", Do: func(ctx context.Context, tx *engine.Tx) error {
			return setPassword(ctx, tx, req.Name, req.Password, true)
		}},
	)
	return p
}

func setPassword(ctx context.Context, tx *engine.Tx, name, pw string, record bool) error {
	if _, err := tx.RunCmd(ctx, sysrun.Cmd{Argv: []string{"chpasswd"}, Stdin: []byte(name + ":" + pw + "\n"), Secret: true}); err != nil {
		return err
	}
	if record {
		if err := tx.Undoable("Samba password of "+name, []string{"smbpasswd", "-x", name}, false); err != nil {
			return err
		}
	}
	_, err := tx.RunCmd(ctx, sysrun.Cmd{Argv: []string{"smbpasswd", "-s", "-a", name}, Stdin: []byte(pw + "\n" + pw + "\n"), Secret: true})
	return err
}

// PasswordPlan changes a user's password everywhere (system and Samba).
func PasswordPlan(name, pw string) engine.Plan {
	return engine.Plan{Title: "Change password of " + name, Owner: Owner(name), Steps: []engine.Step{{
		Title: "Set the new password", Detail: "chpasswd, smbpasswd",
		Do: func(ctx context.Context, tx *engine.Tx) error {
			if err := tx.NeedPackages(ctx, platform.PkgSamba); err != nil {
				return err
			}
			if err := shares.EnsureSMBConf(tx); err != nil {
				return err
			}
			// A user created outside Haznedar gets a Samba entry the first time: record it so
			// uninstall removes the entry (the account itself stays: it is not ours).
			out, _ := tx.Run(ctx, "pdbedit", "-L")
			has := strings.Contains("\n"+out, "\n"+name+":")
			return setPassword(ctx, tx, name, pw, !has)
		},
	}}}
}

// GroupsPlan sets a user's supplementary groups.
func GroupsPlan(name string, groups []string) engine.Plan {
	return engine.Plan{Title: "Change groups of " + name, Owner: Owner(name), Steps: []engine.Step{{
		Title: "Set group membership", Detail: "usermod -G",
		Do: func(ctx context.Context, tx *engine.Tx) error {
			if err := tx.NeedBaseTool(ctx, platform.PkgShadow); err != nil {
				return err
			}
			_, err := tx.Run(ctx, "usermod", "-G", strings.Join(groups, ","), name)
			return err
		},
	}}}
}

// CreateGroupPlan creates a group.
func CreateGroupPlan(name string, members []string) engine.Plan {
	return engine.Plan{Title: "Create group " + name, Owner: GroupOwner(name), Steps: []engine.Step{{
		Title: "Create the group", Detail: "groupadd, then gpasswd -M for the members",
		Do: func(ctx context.Context, tx *engine.Tx) error {
			if GroupExists(name) {
				return fmt.Errorf("a group named %s already exists", name)
			}
			if err := tx.NeedBaseTool(ctx, platform.PkgShadow); err != nil {
				return err
			}
			if err := tx.Exec(ctx, "create group "+name, []string{"groupadd", name}, []string{"groupdel", name}, false); err != nil {
				return err
			}
			if len(members) > 0 {
				_, err := tx.Run(ctx, "gpasswd", "-M", strings.Join(members, ","), name)
				return err
			}
			return nil
		},
	}}}
}

// MembersPlan sets a group's members.
func MembersPlan(name string, members []string) engine.Plan {
	return engine.Plan{Title: "Change members of " + name, Owner: GroupOwner(name), Steps: []engine.Step{{
		Title: "Set the members", Detail: "gpasswd -M",
		Do: func(ctx context.Context, tx *engine.Tx) error {
			if err := tx.NeedBaseTool(ctx, platform.PkgShadow); err != nil {
				return err
			}
			_, err := tx.Run(ctx, "gpasswd", "-M", strings.Join(members, ","), name)
			return err
		},
	}}}
}

// userUndo deletes an account Haznedar created; one that is gone already counts as undone.
// useradd also makes an empty mailbox where CREATE_MAIL_SPOOL=yes (RHEL, Fedora) and userdel
// keeps it: an empty mailbox of that account is removed with it.
func userUndo(name string) []string {
	return []string{"sh", "-c", `id -u "$1" >/dev/null 2>&1 || exit 0
u=$(id -u "$1")
userdel "$1" || exit $?
for f in /var/spool/mail/"$1" /var/mail/"$1"; do
	if [ -f "$f" ] && [ ! -s "$f" ] && [ "$(stat -c %u "$f")" = "$u" ]; then rm -f "$f"; fi
done
exit 0`, "sh", name}
}
