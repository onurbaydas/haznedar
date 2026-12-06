package app

import (
	"context"
	"strings"

	"github.com/onurbaydas/haznedar/internal/jobs"
	"github.com/onurbaydas/haznedar/internal/users"
)

func (a *App) managedOwners() map[string]bool {
	m := map[string]bool{}
	for _, o := range a.Engine.Ledger.Owners() {
		m[o] = true
	}
	return m
}

// Users lists users and groups.
func (a *App) Users(ctx context.Context) ([]users.User, []users.Group) {
	return users.List(ctx, a.Host.Runner, a.managedOwners())
}

func checkPassword(pw string) error {
	if len(pw) < 8 {
		return userErr("the password needs at least 8 characters")
	}
	if strings.ContainsAny(pw, "\n\r\x00") {
		return userErr("the password cannot contain line breaks")
	}
	return nil
}

// CreateUser adds a share user.
func (a *App) CreateUser(req users.Request, by string, wait bool) (*jobs.Job, error) {
	if err := users.ValidName(req.Name); err != nil {
		return nil, &UserError{Msg: err.Error()}
	}
	if users.Exists(req.Name) {
		return nil, userErr("a user named %s already exists; set a password for it instead", req.Name)
	}
	if err := checkPassword(req.Password); err != nil {
		return nil, err
	}
	for _, g := range req.Groups {
		if !users.GroupExists(g) {
			return nil, userErr("there is no group %s", g)
		}
	}
	return a.run(users.CreatePlan(req), by, wait, nil), nil
}

// SetPassword changes a user's password (system and Samba).
func (a *App) SetPassword(name, pw, by string, wait bool) (*jobs.Job, error) {
	if !users.Exists(name) || name == "root" {
		return nil, userErr("there is no user %s that Haznedar may change", name)
	}
	if err := checkPassword(pw); err != nil {
		return nil, err
	}
	return a.run(users.PasswordPlan(name, pw), by, wait, nil), nil
}

// SetUserGroups changes a managed user's groups.
func (a *App) SetUserGroups(name string, groups []string, by string, wait bool) (*jobs.Job, error) {
	if !a.managedOwners()[users.Owner(name)] {
		return nil, userErr("only users created in Haznedar can be changed here")
	}
	for _, g := range groups {
		if !users.GroupExists(g) {
			return nil, userErr("there is no group %s", g)
		}
	}
	return a.run(users.GroupsPlan(name, groups), by, wait, nil), nil
}

// DeleteUser removes a user Haznedar created; their files stay.
func (a *App) DeleteUser(ctx context.Context, name, by string, wait bool) (*jobs.Job, error) {
	if !a.managedOwners()[users.Owner(name)] {
		return nil, userErr("only users created in Haznedar can be deleted here")
	}
	for _, s := range a.Shares() {
		if _, ok := s.Users[name]; ok {
			return nil, userErr("%s still has access to share %s; remove it there first", name, s.Name)
		}
	}
	return a.run(removeOwnerPlan("Delete user "+name, users.Owner(name)), by, wait, nil), nil
}

// CreateGroup adds a group.
func (a *App) CreateGroup(name string, members []string, by string, wait bool) (*jobs.Job, error) {
	if err := users.ValidName(name); err != nil {
		return nil, &UserError{Msg: err.Error()}
	}
	for _, m := range members {
		if !users.Exists(m) {
			return nil, userErr("there is no user %s", m)
		}
	}
	return a.run(users.CreateGroupPlan(name, members), by, wait, nil), nil
}

// SetMembers changes a group's members.
func (a *App) SetMembers(name string, members []string, by string, wait bool) (*jobs.Job, error) {
	if !users.GroupExists(name) {
		return nil, userErr("there is no group %s", name)
	}
	for _, m := range members {
		if !users.Exists(m) {
			return nil, userErr("there is no user %s", m)
		}
	}
	return a.run(users.MembersPlan(name, members), by, wait, nil), nil
}

// DeleteGroup removes a group Haznedar created.
func (a *App) DeleteGroup(name, by string, wait bool) (*jobs.Job, error) {
	if !a.managedOwners()[users.GroupOwner(name)] {
		return nil, userErr("only groups created in Haznedar can be deleted here")
	}
	for _, s := range a.Shares() {
		if _, ok := s.Groups[name]; ok {
			return nil, userErr("group %s still has access to share %s; remove it there first", name, s.Name)
		}
	}
	return a.run(removeOwnerPlan("Delete group "+name, users.GroupOwner(name)), by, wait, nil), nil
}
