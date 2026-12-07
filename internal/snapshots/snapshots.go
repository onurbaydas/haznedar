// Package snapshots takes, lists, deletes and restores read-only snapshots of shares: ZFS
// snapshots of a share's dataset, or read-only Btrfs snapshots of its subvolume kept in the
// share's .snapshots folder. Names follow one format, hz-YYYY-MM-DD_HH.MM.SS in UTC, which is
// the format the share's Samba configuration gives shadow_copy2, so every snapshot appears in
// Windows as a "Previous Version".
//
// Snapshots are the user's data, not configuration: they are not recorded in the ledger and an
// uninstall leaves them in place.
package snapshots

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/onurbaydas/haznedar/internal/sysrun"
)

// Prefix and Layout make a snapshot name: Prefix + time.Format(Layout), UTC.
const (
	Prefix = "hz-"
	Layout = "2006-01-02_15.04.05"
	// BtrfsDir is where a Btrfs share keeps its snapshots (relative to the share).
	BtrfsDir = ".snapshots"
)

// Target is what can be snapshotted: a share's folder and what it is made of.
type Target struct {
	Path      string // the share's folder (a dataset's mountpoint or a subvolume)
	Dataset   string // ZFS dataset, or ""
	Subvolume bool   // Btrfs subvolume
}

// Supported says whether t can have snapshots, and why not.
func Supported(t Target) (bool, string) {
	if t.Dataset != "" || t.Subvolume {
		return true, ""
	}
	return false, "snapshots need a share on a ZFS or Btrfs pool; this share is a plain folder"
}

// Snapshot is one snapshot of a share.
type Snapshot struct {
	Name string    `json:"name"`
	Time time.Time `json:"time"`
	// Used is the space only this snapshot holds (ZFS); 0 when unknown (Btrfs without quotas).
	Used int64 `json:"used,omitempty"`
	// Path is where its files can be read, for browsing and restoring.
	Path string `json:"path"`
	// Foreign snapshots were not made by Haznedar (other name): listed, never deleted automatically.
	Foreign bool `json:"foreign,omitempty"`
}

// NameAt is the snapshot name for time t.
func NameAt(t time.Time) string { return Prefix + t.UTC().Format(Layout) }

// TimeOf parses a Haznedar snapshot name.
func TimeOf(name string) (time.Time, bool) {
	if !strings.HasPrefix(name, Prefix) {
		return time.Time{}, false
	}
	t, err := time.ParseInLocation(Layout, strings.TrimPrefix(name, Prefix), time.UTC)
	return t, err == nil
}

// ValidName refuses anything that is not a plain snapshot name.
func ValidName(name string) error {
	if name == "" || len(name) > 200 || strings.ContainsAny(name, "/@ \t\n\\") || name == "." || name == ".." || strings.HasPrefix(name, "-") {
		return fmt.Errorf("invalid snapshot name %q", name)
	}
	return nil
}

// List returns the share's snapshots, newest first.
func List(ctx context.Context, r sysrun.Runner, t Target) ([]Snapshot, error) {
	var out []Snapshot
	switch {
	case t.Dataset != "":
		res, err := sysrun.Run(ctx, r, "zfs", "list", "-H", "-p", "-t", "snapshot", "-d", "1", "-o", "name,creation,used", t.Dataset)
		if err != nil {
			return nil, err
		}
		for _, line := range strings.Split(strings.TrimSpace(res), "\n") {
			f := strings.Split(line, "\t")
			if len(f) != 3 {
				continue
			}
			_, name, ok := strings.Cut(f[0], "@")
			if !ok {
				continue
			}
			s := Snapshot{Name: name, Path: filepath.Join(t.Path, ".zfs", "snapshot", name)}
			if ts, ok := TimeOf(name); ok {
				s.Time = ts
			} else {
				s.Foreign = true
				if sec, err := strconv.ParseInt(f[1], 10, 64); err == nil {
					s.Time = time.Unix(sec, 0).UTC()
				}
			}
			s.Used, _ = strconv.ParseInt(f[2], 10, 64)
			out = append(out, s)
		}
	case t.Subvolume:
		ents, err := os.ReadDir(filepath.Join(t.Path, BtrfsDir))
		if errors.Is(err, os.ErrNotExist) {
			return nil, nil
		}
		if err != nil {
			return nil, err
		}
		for _, e := range ents {
			p := filepath.Join(t.Path, BtrfsDir, e.Name())
			if !e.IsDir() || !isSubvolume(p) {
				continue
			}
			s := Snapshot{Name: e.Name(), Path: p}
			if ts, ok := TimeOf(e.Name()); ok {
				s.Time = ts
			} else {
				s.Foreign = true
				if st, err := os.Stat(p); err == nil {
					s.Time = st.ModTime().UTC()
				}
			}
			out = append(out, s)
		}
	default:
		_, why := Supported(t)
		return nil, errors.New(why)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Time.After(out[j].Time) })
	return out, nil
}

// isSubvolume: the root directory of every Btrfs subvolume has inode number 256.
func isSubvolume(p string) bool {
	var st syscall.Stat_t
	return syscall.Stat(p, &st) == nil && st.Ino == 256
}

// Create takes a snapshot now and returns its name. Within the same second the time is moved
// on by a second, so names stay unique.
func Create(ctx context.Context, r sysrun.Runner, t Target, now time.Time) (string, error) {
	if ok, why := Supported(t); !ok {
		return "", errors.New(why)
	}
	existing, err := List(ctx, r, t)
	if err != nil {
		return "", err
	}
	taken := map[string]bool{}
	for _, s := range existing {
		taken[s.Name] = true
	}
	name := NameAt(now)
	for taken[name] {
		now = now.Add(time.Second)
		name = NameAt(now)
	}
	if t.Dataset != "" {
		_, err = sysrun.Run(ctx, r, "zfs", "snapshot", t.Dataset+"@"+name)
		return name, err
	}
	dir := filepath.Join(t.Path, BtrfsDir)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	_, err = sysrun.Run(ctx, r, "btrfs", "subvolume", "snapshot", "-r", t.Path, filepath.Join(dir, name))
	return name, err
}

// Destroy deletes one snapshot.
func Destroy(ctx context.Context, r sysrun.Runner, t Target, name string) error {
	if err := ValidName(name); err != nil {
		return err
	}
	switch {
	case t.Dataset != "":
		_, err := sysrun.Run(ctx, r, "zfs", "destroy", t.Dataset+"@"+name)
		return err
	case t.Subvolume:
		p := filepath.Join(t.Path, BtrfsDir, name)
		if !isSubvolume(p) {
			return fmt.Errorf("there is no snapshot %s", name)
		}
		_, err := sysrun.Run(ctx, r, "btrfs", "subvolume", "delete", p)
		return err
	}
	_, why := Supported(t)
	return errors.New(why)
}

// DestroyAllBtrfs deletes every snapshot in a Btrfs share's .snapshots folder, so that the share
// subvolume itself can be deleted (Btrfs refuses to delete a subvolume that contains others).
func DestroyAllBtrfs(ctx context.Context, r sysrun.Runner, path string) error {
	ents, err := os.ReadDir(filepath.Join(path, BtrfsDir))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	for _, e := range ents {
		p := filepath.Join(path, BtrfsDir, e.Name())
		if e.IsDir() && isSubvolume(p) {
			if _, err := sysrun.Run(ctx, r, "btrfs", "subvolume", "delete", p); err != nil {
				return err
			}
		}
	}
	return nil
}

// RestoreArgs is the rsync command that makes the share's files those of the snapshot again:
// changed and deleted files come back, files made since are removed, the snapshots themselves
// are left alone. Hard links, ACLs and extended attributes are kept. Files are compared by
// content (--checksum): rsync's default check of size and time misses a file changed within the
// same second to the same size, and a restore must be exact.
func RestoreArgs(t Target, snapPath string) []string {
	return []string{"rsync", "-aHAX", "--checksum", "--delete", "--exclude=/" + BtrfsDir + "/", "--exclude=/.zfs/", strings.TrimSuffix(snapPath, "/") + "/", strings.TrimSuffix(t.Path, "/") + "/"}
}
