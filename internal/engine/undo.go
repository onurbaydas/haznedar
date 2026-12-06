package engine

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"strings"

	"github.com/onurbaydas/haznedar/internal/atomicfile"
	"github.com/onurbaydas/haznedar/internal/sysrun"
)

// undo reverses one record. rollback is true while a failed transaction is being rolled back
// (the only time Keep records are undone).
func (e *Engine) undo(ctx context.Context, r Record, rollback bool) error {
	switch r.Kind {
	case KindNeed:
		return nil
	case KindFile:
		return e.undoFile(ctx, r)
	case KindLine:
		return e.undoLine(r)
	case KindDir:
		d, err := decode[dirData](r)
		if err != nil {
			return err
		}
		err = os.Remove(e.path(d.Path))
		if err == nil || errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return &KeptError{Reason: d.Path + " is not empty and was kept"}
	case KindPkg:
		d, err := decode[pkgData](r)
		if err != nil {
			return err
		}
		return e.undoPkg(ctx, d)
	case KindService:
		d, err := decode[serviceData](r)
		if err != nil {
			return err
		}
		sm := e.Host.Services
		now, _ := sm.State(ctx, d.Name)
		if !now.Exists {
			return nil
		}
		if !d.Before.Enabled && now.Enabled {
			if err := sm.Disable(ctx, d.Name, !d.Before.Active); err != nil {
				return err
			}
		} else if !d.Before.Active && now.Active {
			return sm.Stop(ctx, d.Name)
		}
		return nil
	case KindPort:
		d, err := decode[portData](r)
		if err != nil {
			return err
		}
		if e.Host.FW == nil || e.Host.FW.Name() != d.Firewall {
			return &KeptError{Reason: fmt.Sprintf("port %s was opened in %s, which is no longer the active firewall", d.Port, d.Firewall)}
		}
		return e.Host.FW.Close(ctx, d.Port)
	case KindExec:
		if r.Keep && !rollback {
			return nil
		}
		d, err := decode[execData](r)
		if err != nil {
			return err
		}
		if len(d.Undo) == 0 {
			return nil
		}
		_, err = sysrun.Run(ctx, e.Host.Runner, d.Undo...)
		if err != nil && (d.IgnoreUndoFailure || r.Pending) {
			return nil
		}
		return err
	}
	return fmt.Errorf("unknown record kind %q", r.Kind)
}

func (e *Engine) undoFile(ctx context.Context, r Record) error {
	d, err := decode[fileData](r)
	if err != nil {
		return err
	}
	real := e.path(d.Path)
	cur, err := os.ReadFile(real)
	switch {
	case errors.Is(err, os.ErrNotExist):
		if !d.Existed {
			return nil
		}
	case err != nil:
		return err
	default:
		if sum(cur) != d.Hash && !r.Pending {
			// Someone edited the file after Haznedar wrote it: keep their version next to it
			// instead of throwing it away.
			_ = atomicfile.Write(real+".haznedar-save", cur, 0o600)
		}
	}
	if d.Existed {
		old, err := os.ReadFile(d.Backup)
		if err != nil {
			return fmt.Errorf("the saved copy of %s is missing (%v); the file was left as it is", d.Path, err)
		}
		if err := atomicfile.Write(real, old, fs.FileMode(d.Mode)); err != nil {
			return err
		}
		chownLike(real, d.Owner)
	} else if err := os.Remove(real); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	for _, s := range d.Reload {
		if st, _ := e.Host.Services.State(ctx, s); st.Active {
			_ = e.Host.Services.Reload(ctx, s)
		}
	}
	return nil
}

func (e *Engine) undoLine(r Record) error {
	d, err := decode[lineData](r)
	if err != nil {
		return err
	}
	real := e.path(d.Path)
	b, err := os.ReadFile(real)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	ls := strings.Split(string(b), "\n")
	out := ls[:0]
	removed := false
	for _, l := range ls {
		if !removed && strings.TrimSpace(l) == d.Line {
			removed = true
			continue
		}
		out = append(out, l)
	}
	res := strings.Join(out, "\n")
	if d.Created && strings.TrimSpace(res) == "" {
		return os.Remove(real)
	}
	return atomicfile.Write(real, []byte(res), fileMode(real, 0o644))
}

func (e *Engine) undoPkg(ctx context.Context, d pkgData) error {
	pm := e.Host.Pkgs
	if pm == nil {
		return errors.New("no package manager")
	}
	names := d.Names
	if len(names) == 0 && len(d.Before) > 0 {
		// Interrupted install: remove whatever of the requested set did get installed.
		names = d.Before
	}
	set, err := pm.InstalledSet(ctx)
	if err != nil {
		return err
	}
	var present []string
	for _, n := range names {
		if set[n] {
			present = append(present, n)
		}
	}
	if len(present) == 0 {
		return nil
	}
	if err := pm.CanRemove(ctx, present); err != nil {
		return &KeptError{Reason: fmt.Sprintf("packages %s were kept: %v", strings.Join(present, " "), err)}
	}
	return pm.Remove(ctx, present)
}
