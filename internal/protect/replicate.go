package protect

import (
	"context"
	"fmt"
	"path"
	"sort"
	"strings"

	"github.com/onurbaydas/haznedar/internal/snapshots"
	"github.com/onurbaydas/haznedar/internal/sysrun"
)

// ReplicateResult is what one replication did.
type ReplicateResult struct {
	Sent        string // the snapshot now at the destination
	Base        string // the snapshot the increment was based on ("" = full copy)
	Bytes       int64
	PrunedThere []string
}

// RunReplication sends snapshot snap of the share (src) to the task's destination: in full the first
// time, after that only what changed since the newest snapshot both sides have. Old snapshots
// at the destination are deleted down to KeepRemote, never the newest one.
func RunReplication(ctx context.Context, s SSH, r sysrun.Runner, src snapshots.Target, rep Replicate, snap string, log *Log) (ReplicateResult, error) {
	local, err := snapshots.List(ctx, r, src)
	if err != nil {
		return ReplicateResult{}, err
	}
	if src.Dataset != "" {
		return replicateZFS(ctx, s, src, rep, snap, local, log)
	}
	if src.Subvolume {
		return replicateBtrfs(ctx, s, src, rep, snap, local, log)
	}
	return ReplicateResult{}, fmt.Errorf("replication needs a share on ZFS or Btrfs")
}

// common returns the newest local Haznedar snapshot (other than snap) that the destination has.
func common(local []snapshots.Snapshot, there map[string]bool, snap string) string {
	for _, l := range local { // newest first
		if l.Name != snap && !l.Foreign && there[l.Name] {
			return l.Name
		}
	}
	return ""
}

func replicateZFS(ctx context.Context, s SSH, src snapshots.Target, rep Replicate, snap string, local []snapshots.Snapshot, log *Log) (ReplicateResult, error) {
	res := ReplicateResult{Sent: snap}
	run := func(argv ...string) (string, error) { return Output(ctx, s.Command(rep.Remote, argv...), nil) }
	exists := true
	out, err := run("zfs", "list", "-H", "-p", "-t", "snapshot", "-o", "name", "-s", "createtxg", "-d", "1", rep.Target)
	if err != nil {
		if !strings.Contains(err.Error(), "does not exist") {
			return res, fmt.Errorf("cannot read the destination: %w", err)
		}
		exists = false
	}
	there := map[string]bool{}
	var thereOrder []string
	for _, l := range strings.Split(strings.TrimSpace(out), "\n") {
		if _, n, ok := strings.Cut(l, "@"); ok {
			there[n] = true
			thereOrder = append(thereOrder, n)
		}
	}
	res.Base = common(local, there, snap)
	if exists && res.Base == "" {
		if _, err := run("zfs", "list", "-H", "-o", "name", rep.Target); err == nil {
			return res, fmt.Errorf("the destination %s already exists and has no snapshot in common with this share; choose a dataset that does not exist yet (Haznedar creates it)", rep.Target)
		}
	}
	if !exists {
		if parent := path.Dir(rep.Target); parent != "." && parent != rep.Target && strings.Contains(rep.Target, "/") {
			if _, err := run("zfs", "list", "-H", "-o", "name", parent); err != nil {
				log.Printf("creating %s at the destination", parent)
				if _, err := run("zfs", "create", "-p", parent); err != nil {
					return res, fmt.Errorf("the destination's parent dataset %s does not exist and could not be created: %w", parent, err)
				}
			}
		}
	}
	send := []string{"zfs", "send"}
	if enc, err := Output(ctx, []string{"zfs", "get", "-H", "-o", "value", "encryption", src.Dataset}, nil); err == nil && strings.TrimSpace(enc) != "off" {
		// Raw: the data stays encrypted on the way and at the destination, which never sees the key.
		send = append(send, "-w")
	}
	if res.Base != "" {
		send = append(send, "-i", "@"+res.Base)
	}
	send = append(send, src.Dataset+"@"+snap)
	recv := []string{"zfs", "receive", "-u"}
	if res.Base == "" {
		recv = append(recv, "-o", "readonly=on")
	}
	recv = append(recv, rep.Target)
	if res.Base == "" {
		log.Printf("full copy of %s@%s to %s", src.Dataset, snap, dest(rep))
	} else {
		log.Printf("changes from %s to %s, to %s", res.Base, snap, dest(rep))
	}
	n, err := Pipe(ctx, send, s.Command(rep.Remote, recv...), log)
	res.Bytes = n
	if err != nil {
		return res, err
	}
	thereOrder = append(thereOrder, snap)
	for _, old := range pruneList(thereOrder, rep.KeepRemote, snap) {
		if _, err := run("zfs", "destroy", rep.Target+"@"+old); err != nil {
			log.Printf("could not delete old snapshot %s at the destination: %v", old, err)
			continue
		}
		res.PrunedThere = append(res.PrunedThere, old)
	}
	return res, nil
}

// pruneList returns the Haznedar snapshots (oldest first in order) beyond the newest keep.
func pruneList(order []string, keep int, newest string) []string {
	var ours []string
	for _, n := range order {
		if _, ok := snapshots.TimeOf(n); ok {
			ours = append(ours, n)
		}
	}
	sort.Strings(ours) // the name is the UTC time: lexical order is time order
	if keep < 1 {
		keep = 1
	}
	var out []string
	for i := 0; i < len(ours)-keep; i++ {
		if ours[i] != newest {
			out = append(out, ours[i])
		}
	}
	return out
}

func dest(rep Replicate) string {
	if rep.Remote.Local() {
		return rep.Target + " on this server"
	}
	return rep.Remote.Target() + ":" + rep.Target
}

func replicateBtrfs(ctx context.Context, s SSH, src snapshots.Target, rep Replicate, snap string, local []snapshots.Snapshot, log *Log) (ReplicateResult, error) {
	res := ReplicateResult{Sent: snap}
	if !strings.HasPrefix(rep.Target, "/") {
		return res, fmt.Errorf("a Btrfs destination is a folder (an absolute path) on a Btrfs file system")
	}
	run := func(argv ...string) (string, error) { return Output(ctx, s.Command(rep.Remote, argv...), nil) }
	if _, err := run("mkdir", "-p", rep.Target); err != nil {
		return res, fmt.Errorf("cannot create the destination folder: %w", err)
	}
	if fs, err := run("stat", "-f", "-c", "%T", rep.Target); err != nil || strings.TrimSpace(fs) != "btrfs" {
		return res, fmt.Errorf("the destination %s is not on a Btrfs file system", rep.Target)
	}
	out, err := run("ls", "-1A", rep.Target)
	if err != nil {
		return res, err
	}
	there := map[string]bool{}
	var thereOrder []string
	for _, l := range strings.Split(strings.TrimSpace(out), "\n") {
		if l = strings.TrimSpace(l); l != "" {
			there[l] = true
			thereOrder = append(thereOrder, l)
		}
	}
	if there[snap] {
		return res, fmt.Errorf("the destination already has %s", snap)
	}
	snapPath := func(n string) string { return path.Join(src.Path, snapshots.BtrfsDir, n) }
	res.Base = common(local, there, snap)
	send := []string{"btrfs", "send"}
	if res.Base != "" {
		send = append(send, "-p", snapPath(res.Base))
		log.Printf("changes from %s to %s, to %s", res.Base, snap, dest(rep))
	} else {
		log.Printf("full copy of %s to %s", snap, dest(rep))
	}
	send = append(send, snapPath(snap))
	n, err := Pipe(ctx, send, s.Command(rep.Remote, "btrfs", "receive", rep.Target), log)
	res.Bytes = n
	if err != nil {
		// A broken receive leaves a half-written subvolume behind: it must not look like a copy.
		if _, e := run("btrfs", "subvolume", "delete", path.Join(rep.Target, snap)); e == nil {
			log.Printf("removed the incomplete copy at the destination")
		}
		return res, err
	}
	thereOrder = append(thereOrder, snap)
	for _, old := range pruneList(thereOrder, rep.KeepRemote, snap) {
		if _, err := run("btrfs", "subvolume", "delete", path.Join(rep.Target, old)); err != nil {
			log.Printf("could not delete old snapshot %s at the destination: %v", old, err)
			continue
		}
		res.PrunedThere = append(res.PrunedThere, old)
	}
	return res, nil
}

// CheckDestination tests the connection and that the destination can receive (zfs or btrfs
// present). It returns a sentence for the person.
func CheckDestination(ctx context.Context, s SSH, src snapshots.Target, rep Replicate) (string, error) {
	tool := "zfs"
	if src.Dataset == "" {
		tool = "btrfs"
	}
	if _, err := Output(ctx, s.Command(rep.Remote, tool, "--version"), nil); err != nil {
		if rep.Remote.Local() {
			return "", fmt.Errorf("%s is not installed here", tool)
		}
		return "", fmt.Errorf("cannot run %s on %s: %w", tool, rep.Remote.Host, err)
	}
	if tool == "zfs" {
		pool := strings.Split(rep.Target, "/")[0]
		if _, err := Output(ctx, s.Command(rep.Remote, "zfs", "list", "-H", "-o", "name", pool), nil); err != nil {
			return "", fmt.Errorf("the destination has no ZFS pool %s", pool)
		}
	}
	return "The destination is reachable and can receive " + tool + " snapshots.", nil
}
