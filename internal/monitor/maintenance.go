package monitor

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/onurbaydas/haznedar/internal/storage"
	"github.com/onurbaydas/haznedar/internal/sysrun"
)

// Maintenance is when disks are tested and pools are checked end to end.
type Maintenance struct {
	SmartShort string `json:"smartShort"` // daily, weekly (default), off
	SmartLong  string `json:"smartLong"`  // monthly (default), off
	Scrub      string `json:"scrub"`      // weekly, monthly (default), off
	Hour       int    `json:"hour"`       // local hour the work starts at (default 2)
}

// Key makes Maintenance a store object (there is one).
func (Maintenance) Key() string { return "maintenance" }

// DefaultMaintenance follows common practice for home and small-office NAS systems: a short
// SMART self-test every week, a long one and a scrub every month, at night.
func DefaultMaintenance() Maintenance {
	return Maintenance{SmartShort: "weekly", SmartLong: "monthly", Scrub: "monthly", Hour: 2}
}

// Validate checks the values.
func (m Maintenance) Validate() error {
	ok := func(v string, allowed ...string) bool {
		for _, a := range allowed {
			if v == a {
				return true
			}
		}
		return false
	}
	if !ok(m.SmartShort, "daily", "weekly", "off") || !ok(m.SmartLong, "monthly", "off") || !ok(m.Scrub, "weekly", "monthly", "off") {
		return errors.New("schedules are daily, weekly, monthly or off")
	}
	if m.Hour < 0 || m.Hour > 23 {
		return errors.New("the hour must be between 0 and 23")
	}
	return nil
}

// Period of a schedule value (0: off).
func Period(v string) time.Duration {
	switch v {
	case "daily":
		return 24 * time.Hour
	case "weekly":
		return 7 * 24 * time.Hour
	case "monthly":
		return 30 * 24 * time.Hour
	}
	return 0
}

// Due says whether work last done at last, on schedule v, should start at t. Work starts in
// the configured hour only; the period has a one-hour slack so that a weekly job that ran at
// 02:10 is due again at 02:05 a week later.
func Due(v string, last time.Time, hour int, t time.Time) bool {
	p := Period(v)
	if p == 0 || t.Hour() != hour {
		return false
	}
	return last.IsZero() || t.Sub(last) >= p-time.Hour
}

// Runs records when maintenance last ran, per target.
type Runs struct {
	Last map[string]time.Time `json:"last"` // "short:<disk id>", "long:<disk id>", "scrub:<pool>"
}

// Key makes Runs a store object (there is one).
func (Runs) Key() string { return "maintenance-runs" }

// SystemScrub says whether the operating system already checks this pool on a schedule, and
// where, so Haznedar does not check it twice. What each distribution ships was read from its
// packages (see PROGRESS.md, D16):
//   - mdadm: mdcheck_start.timer (Debian 13, Ubuntu, openSUSE: first Sunday of the month),
//     raid-check.timer (Fedora, RHEL family: weekly), /etc/cron.d/mdadm (Debian 12: checkarray
//     on the first Sunday).
//   - ZFS: /etc/cron.d/zfsutils-linux (Debian, Ubuntu: every online pool on the second Sunday,
//     unless the pool's org.debian:periodic-scrub property is "disable"); the
//     zfs-scrub-{weekly,monthly}@<pool>.timer units when an admin enabled them.
//   - Btrfs: btrfs-scrub@<mount>.timer (Arch's btrfs-progs; off by default) and
//     btrfsmaintenance's btrfs-scrub.timer (openSUSE; not installed by default).
func SystemScrub(ctx context.Context, r sysrun.Runner, p storage.Pool) string {
	enabled := func(unit string) bool {
		out, err := sysrun.Run(ctx, r, "systemctl", "is-enabled", unit)
		return err == nil && strings.TrimSpace(out) == "enabled"
	}
	exists := func(f string) bool { _, err := os.Stat(f); return err == nil }
	switch p.Type {
	case storage.TypeMD:
		for _, u := range []string{"mdcheck_start.timer", "raid-check.timer"} {
			if enabled(u) {
				return u
			}
		}
		if exists("/etc/cron.d/mdadm") {
			return "/etc/cron.d/mdadm"
		}
	case storage.TypeZFS:
		for _, u := range []string{"zfs-scrub-monthly@" + p.Name + ".timer", "zfs-scrub-weekly@" + p.Name + ".timer"} {
			if enabled(u) {
				return u
			}
		}
		if exists("/etc/cron.d/zfsutils-linux") {
			out, _ := sysrun.Run(ctx, r, "zfs", "get", "-H", "-o", "value", "org.debian:periodic-scrub", p.Name)
			if strings.TrimSpace(out) != "disable" {
				return "/etc/cron.d/zfsutils-linux"
			}
		}
	case storage.TypeBtrfs:
		if p.Mountpoint != "" {
			if esc, err := sysrun.Run(ctx, r, "systemd-escape", "--path", p.Mountpoint); err == nil {
				if u := "btrfs-scrub@" + strings.TrimSpace(esc) + ".timer"; enabled(u) {
					return u
				}
			}
		}
		if enabled("btrfs-scrub.timer") {
			return "btrfs-scrub.timer"
		}
	}
	return ""
}

// Scrubbable says whether a pool type can be checked end to end. Single disks and LVM carry
// ext4/XFS, whose metadata-only checks need the file system offline or e2scrub's snapshots;
// the distributions schedule those themselves (e2scrub_all.timer).
func Scrubbable(p storage.Pool) bool {
	switch p.Type {
	case storage.TypeZFS, storage.TypeBtrfs, storage.TypeMD:
		return true
	}
	return false
}

// StartScrub starts a pool check in the background; the pool status shows its progress and
// any errors it finds. A check already running is left alone.
func StartScrub(ctx context.Context, r sysrun.Runner, p storage.Pool, activity string) error {
	if activity != "" {
		return nil
	}
	switch p.Type {
	case storage.TypeZFS:
		_, err := sysrun.Run(ctx, r, "zpool", "scrub", p.Name)
		return err
	case storage.TypeBtrfs:
		// Without -B the scrub runs in the background; progress: btrfs scrub status.
		_, err := sysrun.Run(ctx, r, "btrfs", "scrub", "start", p.Mountpoint)
		return err
	case storage.TypeMD:
		// The kernel's own check: reads every stripe and counts mismatches (mismatch_cnt).
		dev, err := mdSysName(storage.MDDevice(p))
		if err != nil {
			return err
		}
		return os.WriteFile("/sys/block/"+dev+"/md/sync_action", []byte("check"), 0o644)
	}
	return errors.New("this pool type has no scrub")
}

func mdSysName(dev string) (string, error) {
	real, err := filepath.EvalSymlinks(dev)
	if err != nil {
		return "", err
	}
	return real[strings.LastIndex(real, "/")+1:], nil
}
