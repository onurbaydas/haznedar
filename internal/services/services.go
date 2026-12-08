// Package services turns host services on and off: network discovery (WS-Discovery, mDNS),
// a UPS (NUT), a DLNA media server, FTP, SFTP-only accounts and WebDAV. Each one is a plan
// under its own ledger owner ("service:<id>"), so turning it off, or uninstalling Haznedar,
// takes exactly its changes away again.
package services

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"

	"github.com/onurbaydas/haznedar/internal/engine"
	"github.com/onurbaydas/haznedar/internal/platform"
	"github.com/onurbaydas/haznedar/internal/shares"
)

// Env is what a service needs to know about the system.
type Env struct {
	Host     *platform.Host
	Shares   []shares.Share
	StateDir string
	Hostname string
	// Binary is Haznedar's own program (services it runs itself: WebDAV).
	Binary string
	// Parts are the ledger owners below this service's owner that exist now
	// ("service:dlna/share:media"), so a changed setting can drop the parts no longer wanted.
	Parts []string
}

func hasPart(env Env, owner string) bool {
	for _, p := range env.Parts {
		if p == owner {
			return true
		}
	}
	return false
}

// Def describes one service.
type Def struct {
	ID    string
	Title string
	Pkgs  []platform.Pkg // what must be installable for the service to be offered
	// Default returns the settings a new service starts with.
	Default func() any
	// Check validates settings (and fills defaults).
	Check func(env Env, s any) error
	// Plan turns the service on, or applies changed settings.
	Plan func(env Env, s any) engine.Plan
	// Status reads the live state (optional).
	Status func(ctx context.Context, env Env, s any) any
	// Off runs after the owner's changes were undone (optional, e.g. reload a daemon).
	Off func(ctx context.Context, tx *engine.Tx, env Env) error
}

// Owner is the ledger owner of a service.
func Owner(id string) string { return "service:" + id }

var defs = map[string]Def{}

func register(d Def) { defs[d.ID] = d }

// Get returns a service by id.
func Get(id string) (Def, bool) { d, ok := defs[id]; return d, ok }

// All lists the services, sorted by id.
func All() []Def {
	out := make([]Def, 0, len(defs))
	for _, d := range defs {
		out = append(out, d)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

// Decode reads stored settings of service d.
func Decode(d Def, raw json.RawMessage) (any, error) {
	v := d.Default()
	if len(raw) > 0 {
		if err := json.Unmarshal(raw, v); err != nil {
			return nil, fmt.Errorf("settings of %s: %w", d.ID, err)
		}
	}
	return v, nil
}

// OffPlan turns a service off: everything recorded under its owner (and its parts) is undone.
func OffPlan(env Env, d Def, parts []string) engine.Plan {
	return engine.Plan{Title: "Turn off " + d.Title, Owner: "remove:" + Owner(d.ID), Steps: []engine.Step{{
		Title: "Remove the " + d.Title + " configuration", Detail: "undo every change recorded for " + Owner(d.ID),
		Do: func(ctx context.Context, tx *engine.Tx) error {
			for _, p := range parts {
				if err := tx.RemoveOwner(ctx, p); err != nil {
					return err
				}
			}
			if err := tx.RemoveOwner(ctx, Owner(d.ID)); err != nil {
				return err
			}
			if d.Off != nil {
				return d.Off(ctx, tx, env)
			}
			return nil
		},
	}}}
}

// plan is a small builder.
type plan struct{ engine.Plan }

func newPlan(title, owner string) *plan { return &plan{engine.Plan{Title: title, Owner: owner}} }

func (p *plan) add(title, detail string, do func(context.Context, *engine.Tx) error) {
	p.Steps = append(p.Steps, engine.Step{Title: title, Detail: detail, Do: do})
}

// configPath picks the first family-specific path.
func configPath(f platform.Family, paths map[platform.Family]string, def string) string {
	if p, ok := paths[f]; ok {
		return p
	}
	return def
}

func shareByName(env Env, name string) (shares.Share, bool) {
	for _, s := range env.Shares {
		if s.Name == name {
			return s, true
		}
	}
	return shares.Share{}, false
}
