package storage

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"

	"github.com/onurbaydas/haznedar/internal/sysrun"
)

// PoolStatus is a pool's live state.
type PoolStatus struct {
	Pool
	Health   string   `json:"health"` // online, degraded, faulted, locked, unavailable
	Size     int64    `json:"size"`
	Used     int64    `json:"used"`
	Free     int64    `json:"free"`
	Members  []Member `json:"members"`
	Activity string   `json:"activity,omitempty"` // "resync 42%", "scrub in progress", …
	Problems []string `json:"problems,omitempty"`
	Detail   string   `json:"detail,omitempty"` // raw status text for experts
}

// Member is a disk in a pool.
type Member struct {
	Path  string `json:"path"`
	State string `json:"state"` // online, faulted, removed, spare, rebuilding …
	// Class is what the disk does in the pool: data (default), spare, cache, log, special.
	Class string `json:"class,omitempty"`
	// Group is the ZFS vdev the disk is part of ("mirror-0", "raidz1-0"); "" for a disk that
	// is a vdev by itself.
	Group string `json:"group,omitempty"`
}

// Status reads the live state of p.
func Status(ctx context.Context, r sysrun.Runner, p Pool) PoolStatus {
	s := PoolStatus{Pool: p, Health: "online"}
	switch p.Type {
	case TypeZFS:
		zfsStatus(ctx, r, &s)
	case TypeMD:
		mdStatus(ctx, r, &s)
	case TypeBtrfs:
		btrfsStatus(ctx, r, &s)
	case TypeLVM:
		lvmStatus(ctx, r, &s)
	}
	if p.Mountpoint != "" && p.Type != TypeLVM && s.Health != "locked" {
		if _, err := sysrun.Run(ctx, r, "findmnt", "-n", p.Mountpoint); err != nil {
			if s.Health == "online" {
				s.Health = "unavailable"
			}
			s.Problems = append(s.Problems, p.Mountpoint+" is not mounted")
		} else if p.Type != TypeZFS && p.Type != TypeBtrfs || s.Size == 0 {
			var st syscall.Statfs_t
			if syscall.Statfs(p.Mountpoint, &st) == nil {
				s.Size = int64(st.Blocks) * st.Bsize
				s.Free = int64(st.Bavail) * st.Bsize
				s.Used = s.Size - int64(st.Bfree)*st.Bsize
			}
		}
	}
	if p.Type == TypeSingle {
		for _, d := range p.Disks {
			s.Members = append(s.Members, Member{Path: d, State: "online"})
		}
	}
	return s
}

func zfsStatus(ctx context.Context, r sysrun.Runner, s *PoolStatus) {
	out, err := sysrun.Run(ctx, r, "zpool", "list", "-Hp", "-o", "size,alloc,free,health", s.Name)
	if err != nil {
		s.Health = "unavailable"
		s.Problems = append(s.Problems, "the pool is not imported")
		return
	}
	f := strings.Fields(out)
	if len(f) == 4 {
		s.Size, _ = strconv.ParseInt(f[0], 10, 64)
		s.Used, _ = strconv.ParseInt(f[1], 10, 64)
		s.Free, _ = strconv.ParseInt(f[2], 10, 64)
		s.Health = strings.ToLower(f[3])
	}
	// Usable space of the root dataset (after parity) is what people care about.
	if o, err := sysrun.Run(ctx, r, "zfs", "get", "-Hp", "-o", "value", "used,available", s.Name); err == nil {
		v := strings.Fields(o)
		if len(v) == 2 {
			u, _ := strconv.ParseInt(v[0], 10, 64)
			a, _ := strconv.ParseInt(v[1], 10, 64)
			s.Used, s.Free, s.Size = u, a, u+a
		}
	}
	if o, err := sysrun.Run(ctx, r, "zfs", "get", "-H", "-o", "value", "keystatus", s.Name); err == nil && strings.TrimSpace(o) == "unavailable" {
		s.Health = "locked"
	}
	st, _ := sysrun.Run(ctx, r, "zpool", "status", "-P", s.Name)
	s.Detail = st
	s.Members, s.Activity, s.Problems = parseZpoolStatus(st, s.Problems)
}

// parseZpoolStatus reads the device table, scan line and error summary of `zpool status -P`.
// The table's indentation tells the pool line (0), top-level vdevs and class headers (logs,
// cache, spares, special: 0 or 2) and the disks below them.
func parseZpoolStatus(st string, problems []string) ([]Member, string, []string) {
	var members []Member
	var activity string
	inConfig := false
	class, group := "data", ""
	for _, l := range strings.Split(st, "\n") {
		t := strings.TrimSpace(l)
		switch {
		case strings.HasPrefix(t, "scan:"):
			if strings.Contains(t, "in progress") {
				activity = strings.TrimSpace(strings.TrimPrefix(t, "scan:"))
			}
		case strings.HasPrefix(t, "errors:"):
			if !strings.Contains(t, "No known data errors") {
				problems = append(problems, "data errors: "+strings.TrimSpace(strings.TrimPrefix(t, "errors:")))
			}
		case strings.HasPrefix(t, "NAME") && strings.Contains(t, "STATE"):
			inConfig = true
		case inConfig && t == "":
			inConfig = false
		case inConfig:
			indent := len(strings.TrimLeft(l, "\t")) - len(strings.TrimLeft(strings.TrimLeft(l, "\t"), " "))
			f := strings.Fields(t)
			if len(f) == 0 {
				continue
			}
			if indent == 0 {
				switch f[0] {
				case "logs":
					class = "log"
				case "cache":
					class = "cache"
				case "spares":
					class = "spare"
				case "special":
					class = "special"
				case "dedup":
					class = "dedup"
				default:
					class = "data" // the pool's own line
				}
				group = ""
				continue
			}
			if !strings.HasPrefix(f[0], "/") {
				// A vdev: mirror-0, raidz2-1, replacing-0, spare-0 …
				if indent <= 2 {
					group = f[0]
				}
				continue
			}
			if indent <= 2 {
				group = ""
			}
			m := Member{Path: f[0], Class: class, Group: group}
			if len(f) >= 2 {
				m.State = strings.ToLower(f[1])
			}
			if len(f) >= 5 && (f[2] != "0" || f[3] != "0" || f[4] != "0") {
				problems = append(problems, fmt.Sprintf("%s has errors (read %s, write %s, checksum %s)", filepath.Base(f[0]), f[2], f[3], f[4]))
			}
			members = append(members, m)
		}
	}
	return members, activity, problems
}

func readSys(p string) string {
	b, _ := os.ReadFile(p)
	return strings.TrimSpace(string(b))
}

// MDDevice is the device path of an array: its UUID link, or its name for arrays adopted
// without one.
func MDDevice(p Pool) string {
	if p.Array != "" {
		return p.Array
	}
	return "/dev/md/" + p.Name
}

// MDNode is the array's kernel device (/dev/md127). Manage commands (mdadm DEV --add …) take
// it as the array's name, and mdadm refuses names as long as /dev/disk/by-id/md-uuid-….
func MDNode(p Pool) string {
	if d, err := filepath.EvalSymlinks(MDDevice(p)); err == nil {
		return d
	}
	return MDDevice(p)
}

func mdStatus(ctx context.Context, r sysrun.Runner, s *PoolStatus) {
	dev, err := filepath.EvalSymlinks(MDDevice(s.Pool))
	if err != nil {
		s.Health = "unavailable"
		s.Problems = append(s.Problems, "the array is not assembled")
		return
	}
	k := filepath.Base(dev)
	sys := "/sys/block/" + k + "/md/"
	action := readSys(sys + "sync_action")
	if n, _ := strconv.Atoi(readSys(sys + "degraded")); n > 0 {
		if action == "recover" {
			// A new RAID 5/6 is built by "recovering" onto its last disk; after a disk swap it
			// is the same operation. Either way the array is rebuilding, not missing a disk.
			s.Health = "rebuilding"
		} else {
			s.Health = "degraded"
			s.Problems = append(s.Problems, fmt.Sprintf("%d disk(s) missing from the array", n))
		}
	}
	if a := action; a != "" && a != "idle" {
		done := readSys(sys + "sync_completed")
		if x, y, ok := strings.Cut(done, " / "); ok {
			xs, _ := strconv.ParseFloat(x, 64)
			ys, _ := strconv.ParseFloat(y, 64)
			if ys > 0 {
				done = fmt.Sprintf("%.0f%%", 100*xs/ys)
			}
		}
		s.Activity = a + " " + done
	}
	entries, _ := os.ReadDir(sys)
	for _, e := range entries {
		if !strings.HasPrefix(e.Name(), "dev-") {
			continue
		}
		state := readSys(sys + e.Name() + "/state")
		st, cls := "online", ""
		switch {
		case strings.Contains(state, "faulty"):
			st = "faulted"
			s.Problems = append(s.Problems, strings.TrimPrefix(e.Name(), "dev-")+" has failed")
		case strings.Contains(state, "spare") && readSys(sys+e.Name()+"/slot") == "none":
			// A spare waits with no slot; a disk being rebuilt into the array has one.
			st, cls = "spare", "spare"
		case !strings.Contains(state, "in_sync"):
			st = "rebuilding"
		}
		s.Members = append(s.Members, Member{Path: "/dev/" + strings.TrimPrefix(e.Name(), "dev-"), State: st, Class: cls})
	}
	if mm := readSys(sys + "mismatch_cnt"); mm != "" && mm != "0" && s.Activity == "" {
		s.Problems = append(s.Problems, "the last check found "+mm+" mismatched sectors")
	}
	s.Detail, _ = sysrun.Run(ctx, r, "mdadm", "--detail", dev)
}

// parseBtrfsShow reads the devices of "btrfs filesystem show". A disk that is gone is marked
// MISSING at the end of its line by btrfs-progs 6 ("devid 2 size 0 used 0 path /dev/x
// MISSING"); older versions add "*** Some devices missing" under the list instead.
func parseBtrfsShow(out, health string, problems []string) ([]Member, string, []string) {
	var members []Member
	missing := false
	for _, l := range strings.Split(out, "\n") {
		t := strings.TrimSpace(l)
		gone := strings.Contains(strings.ToLower(t), "missing")
		if strings.HasPrefix(t, "devid") {
			f := strings.Fields(t)
			path := f[len(f)-1]
			for i := range f {
				if f[i] == "path" && i+1 < len(f) {
					path = f[i+1]
				}
			}
			m := Member{Path: path, State: "online"}
			if gone {
				m.State = "missing"
			}
			members = append(members, m)
		}
		missing = missing || gone
	}
	if missing {
		health = "degraded"
		problems = append(problems, "a disk is missing")
	}
	return members, health, problems
}

func btrfsStatus(ctx context.Context, r sysrun.Runner, s *PoolStatus) {
	if s.Mountpoint == "" {
		return
	}
	if _, err := sysrun.Run(ctx, r, "findmnt", "-n", s.Mountpoint); err != nil {
		// Not mounted: Btrfs refuses to mount with a disk missing unless told to. Say so.
		if uuid, ok := strings.CutPrefix(s.Device, "UUID="); ok {
			if out, err := sysrun.Run(ctx, r, "btrfs", "filesystem", "show", "--raw", uuid); err == nil {
				s.Detail = out
				var problems []string
				s.Members, _, problems = parseBtrfsShow(out, s.Health, nil)
				if len(problems) > 0 {
					s.Health = "unavailable"
					s.Problems = append(s.Problems, "a disk is missing, so the pool was not mounted: mount it degraded, then replace the disk")
				}
			}
		}
		return
	}
	out, err := sysrun.Run(ctx, r, "btrfs", "filesystem", "show", "--raw", s.Mountpoint)
	if err != nil {
		s.Health = "unavailable"
		return
	}
	s.Detail = out
	s.Members, s.Health, s.Problems = parseBtrfsShow(out, s.Health, s.Problems)
	if st, err := sysrun.Run(ctx, r, "btrfs", "device", "stats", s.Mountpoint); err == nil {
		for _, l := range strings.Split(st, "\n") {
			f := strings.Fields(l)
			if len(f) == 2 && f[1] != "0" {
				s.Problems = append(s.Problems, "device error counter "+f[0]+" = "+f[1])
				if s.Health == "online" {
					s.Health = "degraded"
				}
			}
		}
	}
	if sc, err := sysrun.Run(ctx, r, "btrfs", "scrub", "status", s.Mountpoint); err == nil {
		s.Activity = btrfsScrubActivity(sc)
		for _, l := range strings.Split(sc, "\n") {
			if v, ok := strings.CutPrefix(strings.TrimSpace(l), "Error summary:"); ok {
				if v = strings.TrimSpace(v); v != "" && v != "no errors found" {
					s.Problems = append(s.Problems, "the last scrub found errors: "+v)
				}
			}
		}
	}
	if u, err := sysrun.Run(ctx, r, "btrfs", "filesystem", "usage", "-b", s.Mountpoint); err == nil {
		for _, l := range strings.Split(u, "\n") {
			k, v, ok := strings.Cut(strings.TrimSpace(l), ":")
			if !ok {
				continue
			}
			n, _ := strconv.ParseInt(strings.Fields(v + " 0")[0], 10, 64)
			switch k {
			case "Free (estimated)":
				s.Free = n
			case "Used":
				s.Used = n
			}
		}
		s.Size = s.Used + s.Free
	}
}

func lvmStatus(ctx context.Context, r sysrun.Runner, s *PoolStatus) {
	out, err := sysrun.Run(ctx, r, "lvs", "--noheadings", "--units", "b", "--nosuffix", "-o", "lv_size,data_percent", s.Name+"/thinpool")
	if err != nil {
		s.Health = "unavailable"
		return
	}
	f := strings.Fields(out)
	if len(f) == 2 {
		s.Size, _ = strconv.ParseInt(f[0], 10, 64)
		pct, _ := strconv.ParseFloat(strings.ReplaceAll(f[1], ",", "."), 64)
		s.Used = int64(float64(s.Size) * pct / 100)
		s.Free = s.Size - s.Used
		if pct > 90 {
			s.Problems = append(s.Problems, fmt.Sprintf("the thin pool is %.0f%% full: volumes stop accepting writes when it fills", pct))
		}
	}
	if pv, err := sysrun.Run(ctx, r, "pvs", "--noheadings", "-o", "pv_name,pv_missing", "-S", "vg_name="+s.Name); err == nil {
		for _, l := range strings.Split(pv, "\n") {
			f := strings.Fields(l)
			if len(f) >= 1 {
				st := "online"
				if len(f) == 2 && f[1] == "missing" {
					st = "missing"
					s.Health = "degraded"
				}
				s.Members = append(s.Members, Member{Path: f[0], State: st})
			}
		}
	}
}

// btrfsScrubActivity reads `btrfs scrub status`: "scrub 42%" while one runs.
func btrfsScrubActivity(out string) string {
	running := false
	var done, total float64
	for _, l := range strings.Split(out, "\n") {
		k, v, ok := strings.Cut(strings.TrimSpace(l), ":")
		if !ok {
			continue
		}
		v = strings.TrimSpace(v)
		switch k {
		case "Status":
			running = v == "running"
		case "Bytes scrubbed":
			done = parseSize(strings.Fields(v + " 0")[0])
		case "Total to scrub":
			total = parseSize(v)
		}
	}
	if !running {
		return ""
	}
	if total > 0 && done > 0 {
		return fmt.Sprintf("scrub %.0f%%", 100*done/total)
	}
	return "scrub in progress"
}

// parseSize reads btrfs-progs sizes: 1.50GiB, 300.00MiB, 4096 (bytes).
func parseSize(s string) float64 {
	units := []struct {
		suffix string
		mult   float64
	}{{"TiB", 1 << 40}, {"GiB", 1 << 30}, {"MiB", 1 << 20}, {"KiB", 1 << 10}, {"B", 1}}
	for _, u := range units {
		if n, ok := strings.CutSuffix(s, u.suffix); ok {
			f, _ := strconv.ParseFloat(n, 64)
			return f * u.mult
		}
	}
	f, _ := strconv.ParseFloat(s, 64)
	return f
}
