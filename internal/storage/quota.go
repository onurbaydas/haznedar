package storage

import (
	"context"
	"fmt"
	"os"
	"regexp"
	"strconv"
	"strings"

	"github.com/onurbaydas/haznedar/internal/engine"
	"github.com/onurbaydas/haznedar/internal/platform"
	"github.com/onurbaydas/haznedar/internal/sysrun"
)

// Quota is one user's or group's space limit and use.
type Quota struct {
	Kind  string `json:"kind"` // user, group
	Name  string `json:"name"`
	Limit int64  `json:"limit"` // bytes; 0 = none
	Used  int64  `json:"used"`
}

var quotaNameRE = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9_.@\\-]{0,63}$`)

// ValidQuota checks a quota request.
func ValidQuota(kind, name string, limit int64) error {
	if kind != "user" && kind != "group" {
		return fmt.Errorf("a quota is for a user or a group")
	}
	if !quotaNameRE.MatchString(name) {
		return fmt.Errorf("%q is not a user or group name", name)
	}
	if limit < 0 {
		return fmt.Errorf("the limit cannot be negative")
	}
	if limit > 0 && limit < 1<<20 {
		return fmt.Errorf("a limit below 1 MB makes no sense")
	}
	return nil
}

// ZFSQuotas reads the user and group quotas of a dataset (`zfs userspace`, `zfs groupspace`).
func ZFSQuotas(ctx context.Context, r sysrun.Runner, ds string) ([]Quota, error) {
	var out []Quota
	for _, k := range []string{"user", "group"} {
		s, err := sysrun.Run(ctx, r, "zfs", k+"space", "-Hp", "-o", "name,used,quota", ds)
		if err != nil {
			return nil, err
		}
		out = append(out, parseZFSSpace(k, s)...)
	}
	return out, nil
}

func parseZFSSpace(kind, s string) []Quota {
	var out []Quota
	for _, l := range strings.Split(strings.TrimSpace(s), "\n") {
		f := strings.Split(l, "\t")
		if len(f) != 3 {
			continue
		}
		q := Quota{Kind: kind, Name: f[0]}
		q.Used, _ = strconv.ParseInt(f[1], 10, 64)
		q.Limit, _ = strconv.ParseInt(f[2], 10, 64) // "none" parses to 0
		if q.Name == "root" && q.Limit == 0 {
			continue
		}
		out = append(out, q)
	}
	return out
}

// SetZFSQuota sets (limit > 0) or clears a user or group quota on a dataset.
func SetZFSQuota(ctx context.Context, r sysrun.Runner, ds, kind, name string, limit int64) error {
	v := "none"
	if limit > 0 {
		v = strconv.FormatInt(limit, 10)
	}
	_, err := sysrun.Run(ctx, r, "zfs", "set", kind+"quota@"+name+"="+v, ds)
	return err
}

// FSQuotaOn reports whether user and group quotas are enforced on a mounted ext4/XFS file system.
func FSQuotaOn(ctx context.Context, r sysrun.Runner, mnt string) bool {
	opts, err := sysrun.Run(ctx, r, "findmnt", "-no", "OPTIONS", mnt)
	if err != nil {
		return false
	}
	o := "," + strings.TrimSpace(opts) + ","
	return (strings.Contains(o, ",usrquota,") || strings.Contains(o, ",uquota,") || strings.Contains(o, ",usrjquota=")) &&
		(strings.Contains(o, ",grpquota,") || strings.Contains(o, ",gquota,") || strings.Contains(o, ",grpjquota="))
}

// FSQuotas reads the quotas of an ext4 or XFS file system (repquota from quota-tools).
func FSQuotas(ctx context.Context, r sysrun.Runner, mnt string) ([]Quota, error) {
	var out []Quota
	for _, k := range []string{"user", "group"} {
		flag := "-u"
		if k == "group" {
			flag = "-g"
		}
		// -n: numeric ids are resolved below; -p: grace as seconds; -O csv is not in every
		// version, so the classic table is read: name, flags, used, soft, hard (KiB) …
		// -v: without it repquota leaves out everyone who uses nothing yet, even with a limit.
		s, err := sysrun.Run(ctx, r, "repquota", "-v", flag, mnt)
		if err != nil {
			return nil, err
		}
		out = append(out, parseRepquota(k, s)...)
	}
	return out, nil
}

func parseRepquota(kind, s string) []Quota {
	var out []Quota
	started := false
	for _, l := range strings.Split(s, "\n") {
		if strings.HasPrefix(l, "----") {
			started = true
			continue
		}
		if !started {
			continue
		}
		f := strings.Fields(l)
		if len(f) < 5 || !strings.HasPrefix(f[1], "-") && !strings.HasPrefix(f[1], "+") {
			continue
		}
		used, _ := strconv.ParseInt(f[2], 10, 64)
		hard, _ := strconv.ParseInt(f[4], 10, 64)
		name := strings.TrimPrefix(f[0], "#")
		if hard == 0 && (used == 0 || name == "root") {
			continue // no limit: only worth showing for someone who uses space
		}
		out = append(out, Quota{Kind: kind, Name: name, Used: used * 1024, Limit: hard * 1024})
	}
	return out
}

// SetFSQuota sets a hard block limit on an ext4 or XFS file system (setquota, KiB).
func SetFSQuota(ctx context.Context, r sysrun.Runner, mnt, kind, name string, limit int64) error {
	flag := "-u"
	if kind == "group" {
		flag = "-g"
	}
	kib := strconv.FormatInt((limit+1023)/1024, 10)
	_, err := sysrun.Run(ctx, r, "setquota", flag, name, "0", kib, "0", "0", mnt)
	return err
}

// kernelQuotaSupport checks that the running kernel can keep ext4 quotas (the quota_v2 module,
// or the same built in). An ext4 with the quota feature does not mount without it ("mount(2)
// system call failed: No such process"); Ubuntu's virtual and cloud kernels leave the module
// out (it is in linux-modules-extra), found in the lab on Ubuntu 24.04.
func kernelQuotaSupport(ctx context.Context, h *platform.Host) error {
	if _, err := sysrun.Run(ctx, h.Runner, "modprobe", "-n", "-q", "quota_v2"); err == nil {
		return nil
	}
	hint := "a kernel with quota support (CONFIG_QFMT_V2)"
	if h.OS.ID == "ubuntu" {
		hint = "on Ubuntu, the package linux-generic, which brings linux-modules-extra for this kernel and the later ones; then restart"
	}
	return fmt.Errorf("the running kernel cannot keep quotas (the quota_v2 module is missing), and an ext4 with quotas would not mount without it. Install %s, and turn quotas on again. Nothing was changed", hint)
}

// EnableQuotaPlan turns user and group quotas on for an ext4 or XFS pool: the file system is
// unmounted, ext4 gets its quota feature (hidden quota inodes, tune2fs -O quota), and the
// mount unit mounts it with usrquota,grpquota from now on. Files in use keep it from
// unmounting: the plan then fails and changes nothing.
func EnableQuotaPlan(h *platform.Host, p Pool, out *Pool) engine.Plan {
	*out = p
	unit := UnitName(p.Mountpoint, "mount")
	pl := engine.Plan{Title: "Turn on quotas for pool " + p.Name, Owner: p.Owner()}
	add := func(t, d string, do func(context.Context, *engine.Tx) error) {
		pl.Steps = append(pl.Steps, engine.Step{Title: t, Detail: d, Do: do})
	}
	if p.FS == "ext4" {
		add("Check that the kernel can keep quotas", "modprobe -n quota_v2", func(ctx context.Context, tx *engine.Tx) error {
			return kernelQuotaSupport(ctx, tx.Host())
		})
	}
	add("Install the quota tools", "quota (setquota, repquota)", func(ctx context.Context, tx *engine.Tx) error {
		return tx.NeedPackages(ctx, platform.PkgQuota)
	})
	openrc := h.Init == "openrc"
	again := []string{"systemctl", "start", unit}
	if openrc {
		unit = MountService(h, p)
		again = []string{"rc-service", unit, "start"}
	}
	add("Unmount the pool for a moment", "stop "+unit+" (shares on it pause)", func(ctx context.Context, tx *engine.Tx) error {
		if err := tx.Host().Services.Stop(ctx, unit); err != nil {
			return fmt.Errorf("the pool is in use and cannot be unmounted now (%v); close open files and try again", err)
		}
		if err := tx.OnFailure("mount pool "+p.Name+" again", again); err != nil {
			return err
		}
		if _, err := tx.Run(ctx, "findmnt", "-n", p.Mountpoint); err == nil {
			return fmt.Errorf("%s is still mounted (perhaps also elsewhere); quotas need it unmounted for a moment", p.Mountpoint)
		}
		return nil
	})
	if p.FS == "ext4" {
		add("Give the file system its quota feature", "tune2fs -O quota", func(ctx context.Context, tx *engine.Tx) error {
			dev := p.Device
			if len(p.Mappers) == 1 {
				dev = "/dev/mapper/" + p.Mappers[0]
			}
			// Undone only if this plan fails: an ext4 with the quota feature does not mount
			// at all where the kernel cannot keep quotas. On uninstall it stays (it is the
			// file system's, and turning it off needs the file system unmounted).
			return tx.Exec(ctx, "quota feature of "+dev, []string{"tune2fs", "-O", "quota", dev}, []string{"tune2fs", "-O", "^quota", dev}, true)
		})
	}
	add("Mount it with quotas", "usrquota,grpquota in the mount unit", func(ctx context.Context, tx *engine.Tx) error {
		if openrc {
			q := p
			q.Quotas = true
			if err := writeOpenRCMount(ctx, tx, &q); err != nil {
				return err
			}
			if err := tx.Host().Services.Start(ctx, unit); err != nil {
				return err
			}
			if !FSQuotaOn(ctx, tx.Host().Runner, p.Mountpoint) {
				return fmt.Errorf("the file system mounted without quotas")
			}
			out.Quotas = true
			return nil
		}
		path := "/etc/systemd/system/" + unit
		b, err := os.ReadFile(tx.Path(path))
		if err != nil {
			return fmt.Errorf("pool %s has no mount unit of Haznedar's (%v); quotas need one", p.Name, err)
		}
		s := string(b)
		if !strings.Contains(s, "usrquota") {
			s = strings.Replace(s, "\nOptions=", "\nOptions=usrquota,grpquota,", 1)
		}
		if err := tx.WriteFile(path, []byte(s), engine.FileOpts{Unit: true}); err != nil {
			return err
		}
		if err := tx.Host().Services.Start(ctx, unit); err != nil {
			return err
		}
		if !FSQuotaOn(ctx, tx.Host().Runner, p.Mountpoint) {
			return fmt.Errorf("the file system mounted without quotas")
		}
		out.Quotas = true
		return nil
	})
	return pl
}
