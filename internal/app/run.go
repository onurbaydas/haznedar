package app

import (
	"context"

	"github.com/onurbaydas/haznedar/internal/engine"
	"github.com/onurbaydas/haznedar/internal/jobs"
	"github.com/onurbaydas/haznedar/internal/sysrun"
)

func (a *App) run(p engine.Plan, user string, wait bool, onSuccess func() error) *jobs.Job {
	if wait {
		return a.Jobs.Run(p, user, onSuccess)
	}
	return a.Jobs.Start(p, user, onSuccess)
}

// removeOwnerPlan undoes everything an owner did, as one plan.
func removeOwnerPlan(title, owner string) engine.Plan {
	return engine.Plan{Title: title, Owner: "remove:" + owner, Steps: []engine.Step{{
		Title: title, Detail: "undo every change recorded for " + owner,
		Do: func(ctx context.Context, tx *engine.Tx) error { return tx.RemoveOwner(ctx, owner) },
	}}}
}

// sysCmd is a command without stdin, for a.Host.Runner.Run.
func sysCmd(argv ...string) sysrun.Cmd { return sysrun.Cmd{Argv: argv} }
