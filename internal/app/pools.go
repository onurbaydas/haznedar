package app

import (
	"context"
	"os"
	"strings"

	"github.com/onurbaydas/haznedar/internal/engine"
	"github.com/onurbaydas/haznedar/internal/jobs"
	"github.com/onurbaydas/haznedar/internal/platform"
	"github.com/onurbaydas/haznedar/internal/storage"
	"github.com/onurbaydas/haznedar/internal/store"
	"github.com/onurbaydas/haznedar/internal/sysrun"
)

func (a *App) pools() store.Coll[storage.Pool] { return store.C[storage.Pool](a.Store, "pools") }

// DiskInfo is a disk with its health.
type DiskInfo struct {
	storage.Disk
	Health storage.Health `json:"health"`
	Pool   string         `json:"pool,omitempty"` // the Haznedar pool it belongs to
}

// Disks lists the disks with SMART health (when smartctl is installed).
func (a *App) Disks(ctx context.Context) ([]DiskInfo, error) {
	ds, err := storage.ListDisks(ctx, a.Host.Runner)
	if err != nil {
		return nil, err
	}
	owner := map[string]string{}
	for _, p := range a.pools().List() {
		for _, d := range p.Disks {
			owner[d] = p.Name
		}
	}
	smart := a.Host.Runner.LookPath("smartctl")
	out := make([]DiskInfo, 0, len(ds))
	for _, d := range ds {
		di := DiskInfo{Disk: d, Pool: owner[d.DevPath()]}
		if di.Pool == "" {
			di.Pool = owner[d.Path]
		}
		if di.Pool != "" {
			// Every disk of a pool is shown the same way, whether it carries the mounted file
			// system or not ("member" is never offered for anything new).
			di.State, di.Reason = storage.DiskMember, ""
		}
		if smart {
			di.Health = storage.SMART(ctx, a.Host.Runner, d.Path)
			di.Health.Raw = nil
		} else {
			di.Health = storage.Health{Status: "unknown"}
		}
		out = append(out, di)
	}
	return out, nil
}

// PoolCapabilities says which pool types this host can create.
func (a *App) PoolCapabilities() storage.Capabilities {
	_, zfs := platform.SpecFor(platform.PkgZFS, a.Host.OS)
	_, btrfs := platform.SpecFor(platform.PkgBtrfs, a.Host.OS)
	if a.Host.Container {
		return storage.Capabilities{}
	}
	zfs = zfs && a.Host.Arch != "386"
	return storage.Capabilities{ZFS: zfs, Btrfs: btrfs, MD: true, LVM: true,
		ZFSBuild: zfs && storage.ZFSNeedsBuild(context.Background(), a.Host)}
}

// Pools returns every managed pool with its live state.
func (a *App) Pools(ctx context.Context) []storage.PoolStatus {
	var out []storage.PoolStatus
	for _, p := range a.pools().List() {
		out = append(out, storage.Status(ctx, a.Host.Runner, p))
	}
	return out
}

// Pool returns one pool.
func (a *App) Pool(name string) (storage.Pool, bool) { return a.pools().Get(name) }

// PlanPool completes and validates a request and returns it with the plan's steps, without
// changing anything: the "what will happen" preview.
func (a *App) PlanPool(ctx context.Context, req storage.PoolRequest) (storage.PoolRequest, engine.Plan, error) {
	var smallest int64
	if ds, err := storage.ListDisks(ctx, a.Host.Runner); err == nil {
		for _, d := range ds {
			for _, n := range req.Disks {
				if strings.TrimPrefix(n, "/dev/") == d.Name && (smallest == 0 || d.Size < smallest) {
					smallest = d.Size
				}
			}
		}
	}
	req = storage.Recommend(req, a.PoolCapabilities(), smallest)
	var names []string
	for _, p := range a.pools().List() {
		names = append(names, p.Name)
	}
	if err := req.Validate(names); err != nil {
		return req, engine.Plan{}, &UserError{Msg: err.Error()}
	}
	caps := a.PoolCapabilities()
	if (req.Type == storage.TypeZFS && !caps.ZFS) || (req.Type == storage.TypeBtrfs && !caps.Btrfs) {
		spec, _ := platform.SpecFor(storage.PkgFor(req.Type), a.Host.OS)
		return req, engine.Plan{}, userErr("%s is not available on %s: %s", req.Type, a.Host.OS.Pretty, spec.Note)
	}
	// Check the disks now too, so the person hears about a problem before pressing the button.
	if _, err := storage.CheckDisksUsable(ctx, a.Host.Runner, req.Disks, req.EraseConfirm); err != nil {
		return req, engine.Plan{}, &UserError{Msg: err.Error()}
	}
	var p storage.Pool
	return req, storage.CreatePoolPlan(a.Host, req, &p), nil
}

// CreatePool starts the job that creates a pool.
func (a *App) CreatePool(ctx context.Context, req storage.PoolRequest, user string, wait bool) (*jobs.Job, error) {
	req, _, err := a.PlanPool(ctx, req)
	if err != nil {
		return nil, err
	}
	var p storage.Pool
	plan := storage.CreatePoolPlan(a.Host, req, &p)
	save := func() error { return a.pools().Put(p) }
	if wait {
		return a.Jobs.Run(plan, user, save), nil
	}
	return a.Jobs.Start(plan, user, save), nil
}

// RemovePool takes a pool out of Haznedar. With destroy, the pool and all data on it are
// destroyed (confirm must equal the pool's name); without, the pool is only unmounted and
// forgotten, and its disks keep their data.
func (a *App) RemovePool(ctx context.Context, name string, destroy bool, confirm, user string) (*jobs.Job, error) {
	p, ok := a.pools().Get(name)
	if !ok {
		return nil, userErr("there is no pool %s", name)
	}
	for _, s := range a.Shares() {
		if s.Pool == name {
			return nil, userErr("share %s is on this pool; delete it first", s.Name)
		}
	}
	if destroy && confirm != name {
		return nil, userErr("type the pool's name to confirm that all data on it is destroyed")
	}
	if destroy && p.Adopted {
		return nil, userErr("pool %s existed before Haznedar; Haznedar only forgets it, destroy it yourself if you must", name)
	}
	title := "Forget pool " + name
	if destroy {
		title = "Destroy pool " + name
	}
	// Undone records are gone for good, so removing the pool's configuration (which also
	// releases its tools: zpool, mdadm …) comes last, after everything that can fail.
	plan := engine.Plan{Title: title, Owner: "remove:" + p.Owner()}
	if destroy {
		plan.Steps = append(plan.Steps,
			engine.Step{Title: "Unmount the pool", Detail: "stop its mount unit", Do: func(ctx context.Context, tx *engine.Tx) error {
				if p.Type == storage.TypeZFS || p.Mountpoint == "" {
					return nil // zpool destroy unmounts its file systems itself
				}
				return tx.Host().Services.Stop(ctx, storage.MountService(tx.Host(), p))
			}},
			engine.Step{Title: "Destroy the pool and its data", Detail: destroyDetail(p),
				Do: func(ctx context.Context, tx *engine.Tx) error { return destroyPool(ctx, tx.Host().Runner, p) }})
	}
	plan.Steps = append(plan.Steps, engine.Step{
		Title:  "Stop using the pool",
		Detail: "unmount it, remove its mount unit and configuration",
		Do: func(ctx context.Context, tx *engine.Tx) error {
			if p.Type == storage.TypeZFS && !destroy && !p.Adopted {
				if _, err := tx.Run(ctx, "zpool", "export", p.Name); err != nil {
					return err
				}
			}
			if err := removePoolOwners(ctx, tx, a.Engine, p); err != nil {
				return err
			}
			return tx.RemoveOwner(ctx, p.Owner())
		},
	})
	return a.Jobs.Run(plan, user, func() error { return a.pools().Delete(name) }), nil
}

func destroyDetail(p storage.Pool) string {
	switch p.Type {
	case storage.TypeZFS:
		return "zpool destroy " + p.Name
	case storage.TypeMD:
		return "mdadm --stop, then --zero-superblock on every member and wipefs"
	case storage.TypeLVM:
		return "vgremove, pvremove"
	}
	return "wipefs on every disk"
}

func destroyPool(ctx context.Context, r sysrun.Runner, p storage.Pool) error {
	run := func(argv ...string) error { _, err := sysrun.Run(ctx, r, argv...); return err }
	switch p.Type {
	case storage.TypeZFS:
		if err := run("zpool", "destroy", "-f", p.Name); err != nil {
			return err
		}
	case storage.TypeMD:
		// With encryption LUKS sits on the array: it is closed first, or the array is busy.
		for _, m := range p.Mappers {
			if _, err := os.Stat("/dev/mapper/" + m); err != nil {
				continue // not unlocked
			}
			if err := run("cryptsetup", "close", m); err != nil {
				return err
			}
		}
		if err := run("mdadm", "--stop", storage.MDDevice(p)); err != nil {
			return err
		}
		for _, d := range p.Disks {
			_ = run("mdadm", "--zero-superblock", d)
		}
	case storage.TypeLVM:
		if err := run("vgremove", "-f", p.Name); err != nil {
			return err
		}
		for _, m := range p.Mappers {
			_ = run("cryptsetup", "close", m)
		}
	default:
		for _, m := range p.Mappers {
			_ = run("cryptsetup", "close", m)
		}
	}
	for _, d := range p.Disks {
		// The partitions first (ZFS makes two per disk and keeps its labels inside them),
		// then the disk; then the kernel forgets the old partitions. udev rereads the table
		// by itself, mdev (Alpine) does not, and the old labels would then still show.
		if out, err := sysrun.Run(ctx, r, "lsblk", "-nrpo", "NAME,TYPE", d); err == nil {
			for _, l := range strings.Split(out, "\n") {
				if f := strings.Fields(l); len(f) == 2 && f[1] == "part" {
					_ = run("wipefs", "--all", "--force", f[0])
				}
			}
		}
		if err := run("wipefs", "--all", "--force", d); err != nil {
			return err
		}
		_ = run("blockdev", "--rereadpt", d)
	}
	if p.Encrypted {
		_ = os.Remove(storage.KeyDir + "/" + p.Name + ".key")
	}
	return nil
}
