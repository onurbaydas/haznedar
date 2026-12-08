// Package protect copies data somewhere else: replication of snapshots (ZFS and Btrfs send
// and receive, to another server over SSH or to another pool here), backups with restic, and
// cloud sync with rclone. A task runs on a schedule or by hand; each run is recorded.
package protect

import (
	"fmt"
	"regexp"
	"strings"
	"time"
)

// Task kinds.
const (
	KindReplicate = "replicate"
	KindBackup    = "backup"
	KindSync      = "sync"
)

// Schedule says when a task runs by itself.
type Schedule struct {
	Every   string `json:"every"`             // manual, hourly, daily, weekly
	Hour    int    `json:"hour"`              // daily/weekly: 0-23
	Minute  int    `json:"minute"`            // 0-59
	Weekday int    `json:"weekday,omitempty"` // weekly: 0 = Sunday
}

// Validate checks a schedule.
func (s Schedule) Validate() error {
	switch s.Every {
	case "manual", "hourly", "daily", "weekly":
	default:
		return fmt.Errorf("run it manually, hourly, daily or weekly (not %q)", s.Every)
	}
	if s.Hour < 0 || s.Hour > 23 || s.Minute < 0 || s.Minute > 59 || s.Weekday < 0 || s.Weekday > 6 {
		return fmt.Errorf("the time of day is out of range")
	}
	return nil
}

// Due reports whether a run should start at now (local time), given when the last one started.
// A slot that was missed while the server was off runs once when it is back, within 12 hours.
func (s Schedule) Due(now, last time.Time) bool {
	var slot time.Time
	switch s.Every {
	case "hourly":
		slot = time.Date(now.Year(), now.Month(), now.Day(), now.Hour(), s.Minute, 0, 0, now.Location())
		if slot.After(now) {
			slot = slot.Add(-time.Hour)
		}
	case "daily":
		slot = time.Date(now.Year(), now.Month(), now.Day(), s.Hour, s.Minute, 0, 0, now.Location())
		if slot.After(now) {
			slot = slot.AddDate(0, 0, -1)
		}
	case "weekly":
		slot = time.Date(now.Year(), now.Month(), now.Day(), s.Hour, s.Minute, 0, 0, now.Location())
		for int(slot.Weekday()) != s.Weekday || slot.After(now) {
			slot = slot.AddDate(0, 0, -1)
		}
	default:
		return false
	}
	return last.Before(slot) && now.Sub(slot) < 12*time.Hour
}

// Keep says how many copies a task keeps at its destination.
type Keep struct {
	Last    int `json:"last,omitempty"`
	Hourly  int `json:"hourly,omitempty"`
	Daily   int `json:"daily,omitempty"`
	Weekly  int `json:"weekly,omitempty"`
	Monthly int `json:"monthly,omitempty"`
	Yearly  int `json:"yearly,omitempty"`
}

func (k Keep) any() bool {
	return k.Last+k.Hourly+k.Daily+k.Weekly+k.Monthly+k.Yearly > 0
}

// Remote is another server reached over SSH with Haznedar's own key.
type Remote struct {
	Host string `json:"host"` // name or address; "" = this server
	Port int    `json:"port,omitempty"`
	User string `json:"user,omitempty"` // default root
}

// Local reports whether the destination is this server.
func (r Remote) Local() bool { return r.Host == "" }

// Target is user@host for ssh.
func (r Remote) Target() string {
	u := r.User
	if u == "" {
		u = "root"
	}
	return u + "@" + r.Host
}

// Task is one replication, backup or sync job.
type Task struct {
	ID       string    `json:"id"`
	Name     string    `json:"name"`
	Kind     string    `json:"kind"`
	Share    string    `json:"share"` // what is copied
	Enabled  bool      `json:"enabled"`
	Schedule Schedule  `json:"schedule"`
	Created  time.Time `json:"created"`

	Replicate *Replicate `json:"replicate,omitempty"`
	Backup    *Backup    `json:"backup,omitempty"`
	Sync      *Sync      `json:"sync,omitempty"`
}

func (t Task) Key() string { return t.ID }

// Replicate sends the share's snapshots to a ZFS dataset or Btrfs folder elsewhere.
type Replicate struct {
	Remote Remote `json:"remote"`
	// Target: a ZFS dataset (backup/media) or a folder on a Btrfs file system that receives
	// the snapshots (/srv/backup/media).
	Target string `json:"target"`
	// KeepRemote is how many received snapshots stay at the destination (default 30).
	KeepRemote int `json:"keepRemote,omitempty"`
}

// Backup backs the share up with restic.
type Backup struct {
	// Repository: a local folder (/srv/haznedar/usb/restic), sftp:user@host:/path,
	// s3:https://host/bucket/path, b2:bucket:path, rest:https://…, azure:…, gs:…, rclone:remote:path.
	Repository string `json:"repository"`
	Password   string `json:"password,omitempty"`
	// Env holds the back end's credentials (AWS_ACCESS_KEY_ID, B2_ACCOUNT_KEY …).
	Env     map[string]string `json:"env,omitempty"`
	Keep    Keep              `json:"keep"`
	Exclude []string          `json:"exclude,omitempty"`
}

// Sync copies the share to or from cloud storage with rclone.
type Sync struct {
	Remote    string `json:"remote"`    // the name of a cloud account (CloudAccount.Name)
	Path      string `json:"path"`      // bucket/folder at the cloud
	Direction string `json:"direction"` // push (share → cloud) or pull (cloud → share)
	// Mode: copy adds and updates, never deletes; mirror also deletes what is gone from the
	// source (rclone sync).
	Mode string `json:"mode"`
	// BandwidthKB limits the transfer (KiB/s, 0 = no limit).
	BandwidthKB int `json:"bandwidthKB,omitempty"`
}

// Run is one execution of a task.
type Run struct {
	Task    string    `json:"task"`
	Start   time.Time `json:"start"`
	End     time.Time `json:"end,omitempty"`
	OK      bool      `json:"ok"`
	Running bool      `json:"running,omitempty"`
	Manual  bool      `json:"manual,omitempty"`
	Summary string    `json:"summary,omitempty"` // what was done, in one line
	Error   string    `json:"error,omitempty"`
	Bytes   int64     `json:"bytes,omitempty"`
	Log     string    `json:"log,omitempty"` // the end of the tools' output
}

var idRE = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,39}$`)
var hostRE = regexp.MustCompile(`^[A-Za-z0-9]([A-Za-z0-9.:-]{0,252})$`)
var userRE = regexp.MustCompile(`^[a-z_][a-z0-9_.-]{0,31}$`)
var datasetRE = regexp.MustCompile(`^[A-Za-z0-9/][A-Za-z0-9_.:/-]{0,250}$`) // a dataset, or a folder for Btrfs

// Validate checks a task (secrets may be empty when they are kept from before).
func (t *Task) Validate() error {
	if !idRE.MatchString(t.ID) {
		return fmt.Errorf("task id %q: lower-case letters, digits and -", t.ID)
	}
	if strings.TrimSpace(t.Name) == "" || len(t.Name) > 80 {
		return fmt.Errorf("give the task a name (up to 80 characters)")
	}
	if err := t.Schedule.Validate(); err != nil {
		return err
	}
	n := 0
	for _, x := range []bool{t.Replicate != nil, t.Backup != nil, t.Sync != nil} {
		if x {
			n++
		}
	}
	if n != 1 {
		return fmt.Errorf("a task replicates, backs up or syncs: exactly one of them")
	}
	switch t.Kind {
	case KindReplicate:
		r := t.Replicate
		if r == nil {
			return fmt.Errorf("replication settings missing")
		}
		if err := r.Remote.Validate(); err != nil {
			return err
		}
		if !datasetRE.MatchString(r.Target) || strings.Contains(r.Target, "..") || strings.Contains(r.Target, "@") {
			return fmt.Errorf("destination %q: a ZFS dataset (pool/name) or an absolute folder", r.Target)
		}
		if r.KeepRemote < 0 || r.KeepRemote > 10000 {
			return fmt.Errorf("keep between 1 and 10000 snapshots at the destination")
		}
		if r.KeepRemote == 0 {
			r.KeepRemote = 30
		}
	case KindBackup:
		b := t.Backup
		if b == nil {
			return fmt.Errorf("backup settings missing")
		}
		if err := validRepo(b.Repository); err != nil {
			return err
		}
		if !b.Keep.any() {
			b.Keep = Keep{Daily: 7, Weekly: 4, Monthly: 12}
		}
		for k := range b.Env {
			if !envRE.MatchString(k) {
				return fmt.Errorf("%q is not an environment variable name", k)
			}
		}
		for _, e := range b.Exclude {
			if strings.ContainsAny(e, "\n\x00") {
				return fmt.Errorf("exclude patterns are one line each")
			}
		}
	case KindSync:
		s := t.Sync
		if s == nil {
			return fmt.Errorf("sync settings missing")
		}
		if !nameRE.MatchString(s.Remote) {
			return fmt.Errorf("choose a cloud account")
		}
		if strings.ContainsAny(s.Path, "\n\x00") || strings.HasPrefix(s.Path, "-") || strings.Contains(s.Path, "..") {
			return fmt.Errorf("cloud path %q is not valid", s.Path)
		}
		if s.Direction != "push" && s.Direction != "pull" {
			return fmt.Errorf("direction: push (to the cloud) or pull (from the cloud)")
		}
		if s.Mode != "copy" && s.Mode != "mirror" {
			return fmt.Errorf("mode: copy (never deletes) or mirror (deletes what the source no longer has)")
		}
		if s.BandwidthKB < 0 {
			return fmt.Errorf("bandwidth cannot be negative")
		}
	default:
		return fmt.Errorf("unknown task kind %q", t.Kind)
	}
	return nil
}

var envRE = regexp.MustCompile(`^[A-Z][A-Z0-9_]{0,63}$`)
var nameRE = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,31}$`)

// Validate checks a remote server's address.
func (r Remote) Validate() error {
	if r.Host == "" {
		return nil
	}
	if !hostRE.MatchString(r.Host) || strings.HasPrefix(r.Host, "-") {
		return fmt.Errorf("server %q: a host name or address", r.Host)
	}
	if r.User != "" && !userRE.MatchString(r.User) {
		return fmt.Errorf("user %q is not a valid user name", r.User)
	}
	if r.Port < 0 || r.Port > 65535 {
		return fmt.Errorf("port out of range")
	}
	return nil
}

func validRepo(repo string) error {
	if repo == "" || strings.ContainsAny(repo, "\n\x00") || strings.HasPrefix(repo, "-") {
		return fmt.Errorf("give the restic repository: a folder, sftp:user@host:/path, s3:…, b2:…, rest:… or rclone:…")
	}
	if strings.HasPrefix(repo, "/") {
		return nil
	}
	for _, p := range []string{"sftp:", "s3:", "b2:", "rest:", "azure:", "gs:", "swift:", "rclone:"} {
		if strings.HasPrefix(repo, p) {
			return nil
		}
	}
	return fmt.Errorf("restic repository %q: start with /, sftp:, s3:, b2:, rest:, azure:, gs:, swift: or rclone:", repo)
}
