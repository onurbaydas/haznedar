package protect

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// Restic runs restic for one backup task.
type Restic struct {
	B        Backup
	Task     string
	CacheDir string
	SSH      SSH
}

func (x Restic) env() []string {
	env := []string{"RESTIC_REPOSITORY=" + x.B.Repository, "RESTIC_PASSWORD=" + x.B.Password, "RESTIC_CACHE_DIR=" + x.CacheDir}
	for k, v := range x.B.Env {
		env = append(env, k+"="+v)
	}
	return env
}

func (x Restic) args(a ...string) []string {
	out := []string{"restic"}
	if strings.HasPrefix(x.B.Repository, "sftp:") {
		// sftp repositories use Haznedar's own key and known hosts.
		host, port := sftpHost(x.B.Repository)
		r := Remote{Host: host, Port: port}
		o := x.SSH.Options(r)
		user, h := userHost(x.B.Repository)
		cmd := "ssh " + strings.Join(quoteAll(o), " ") + " " + user + "@" + h + " -s sftp"
		out = append(out, "-o", "sftp.command="+cmd)
	}
	return append(out, a...)
}

func quoteAll(l []string) []string {
	out := make([]string, len(l))
	for i, s := range l {
		out[i] = Quote(s)
	}
	return out
}

// sftp:user@host:/path or sftp://user@host:port//path
func userHost(repo string) (string, string) {
	r := strings.TrimPrefix(strings.TrimPrefix(repo, "sftp:"), "//")
	at := strings.Index(r, "@")
	user := "root"
	if at > 0 {
		user, r = r[:at], r[at+1:]
	}
	h := r
	if i := strings.IndexAny(r, ":/"); i >= 0 {
		h = r[:i]
	}
	return user, h
}

func sftpHost(repo string) (string, int) {
	_, h := userHost(repo)
	r := strings.TrimPrefix(repo, "sftp://")
	if r != repo {
		if i := strings.Index(r, "@"); i >= 0 {
			r = r[i+1:]
		}
		if _, p, ok := strings.Cut(strings.SplitN(r, "/", 2)[0], ":"); ok {
			n, _ := strconv.Atoi(p)
			return h, n
		}
	}
	return h, 0
}

func (x Restic) run(ctx context.Context, log *Log, a ...string) (string, error) {
	c := exec.CommandContext(ctx, x.args(a...)[0], x.args(a...)[1:]...)
	c.Env = append(baseEnv(), x.env()...)
	var out strings.Builder
	c.Stdout = &out
	c.Stderr = log
	err := c.Run()
	if err != nil {
		return out.String(), fmt.Errorf("restic %s failed (%s): %w", a[0], lastLine(log.String()), err)
	}
	return out.String(), nil
}

func lastLine(s string) string {
	l := strings.Split(strings.TrimSpace(s), "\n")
	return strings.TrimSpace(l[len(l)-1])
}

// Init creates the repository unless it exists.
func (x Restic) Init(ctx context.Context, log *Log) (bool, error) {
	if err := os.MkdirAll(x.CacheDir, 0o700); err != nil {
		return false, err
	}
	if strings.HasPrefix(x.B.Repository, "/") {
		if _, err := os.Stat(x.B.Repository + "/config"); err == nil {
			return false, nil
		}
	}
	probe := &Log{}
	if _, err := x.run(ctx, probe, "cat", "config"); err == nil {
		return false, nil
	} else if s := probe.String(); !strings.Contains(s, "does not exist") && !strings.Contains(s, "Is there a repository") && !strings.Contains(s, "no such file") && !strings.Contains(s, "unable to open config file") {
		log.Write([]byte(s))
		return false, fmt.Errorf("cannot open the repository: %s", lastLine(s))
	}
	if strings.HasPrefix(x.B.Repository, "/") {
		if err := os.MkdirAll(x.B.Repository, 0o700); err != nil {
			return false, err
		}
	}
	log.Printf("creating the restic repository %s", x.B.Repository)
	_, err := x.run(ctx, log, "init")
	return err == nil, err
}

// BackupSummary is restic's closing message.
type BackupSummary struct {
	FilesNew     int    `json:"files_new"`
	FilesChanged int    `json:"files_changed"`
	DataAdded    int64  `json:"data_added"`
	TotalFiles   int    `json:"total_files_processed"`
	TotalBytes   int64  `json:"total_bytes_processed"`
	SnapshotID   string `json:"snapshot_id"`
	MessageType  string `json:"message_type"`
}

// Run backs path up, then applies the keep rules (forget --prune).
func (x Restic) Run(ctx context.Context, host, path string, log *Log) (BackupSummary, error) {
	var sum BackupSummary
	if _, err := x.Init(ctx, log); err != nil {
		return sum, err
	}
	a := []string{"backup", "--json", "--host", host, "--tag", "haznedar", "--tag", "task:" + x.Task,
		"--exclude", path + "/.zfs", "--exclude", path + "/.snapshots", "--exclude-caches"}
	for _, e := range x.B.Exclude {
		a = append(a, "--exclude", e)
	}
	a = append(a, path)
	out, err := x.run(ctx, log, a...)
	sc := bufio.NewScanner(strings.NewReader(out))
	sc.Buffer(make([]byte, 1<<20), 1<<20)
	for sc.Scan() {
		var m BackupSummary
		if json.Unmarshal(sc.Bytes(), &m) == nil && m.MessageType == "summary" {
			sum = m
		}
	}
	if err != nil {
		// Exit code 3: the snapshot was made but some files could not be read.
		var ex *exec.ExitError
		if errors.As(err, &ex) && ex.ExitCode() == 3 && sum.SnapshotID != "" {
			return sum, fmt.Errorf("backup %s was made, but some files could not be read (see the log)", short(sum.SnapshotID))
		}
		return sum, err
	}
	f := []string{"forget", "--tag", "task:" + x.Task, "--host", host, "--prune"}
	k := x.B.Keep
	for _, p := range []struct {
		flag string
		n    int
	}{{"--keep-last", k.Last}, {"--keep-hourly", k.Hourly}, {"--keep-daily", k.Daily}, {"--keep-weekly", k.Weekly}, {"--keep-monthly", k.Monthly}, {"--keep-yearly", k.Yearly}} {
		if p.n > 0 {
			f = append(f, p.flag, strconv.Itoa(p.n))
		}
	}
	if _, err := x.run(ctx, log, f...); err != nil {
		return sum, fmt.Errorf("the backup was made, but old backups could not be cleaned up: %w", err)
	}
	return sum, nil
}

func short(id string) string {
	if len(id) > 8 {
		return id[:8]
	}
	return id
}

// Snapshot is one restic backup.
type Snapshot struct {
	ID    string    `json:"id"`
	Short string    `json:"short_id"`
	Time  time.Time `json:"time"`
	Paths []string  `json:"paths"`
	Host  string    `json:"hostname"`
}

// Snapshots lists the task's backups, newest first.
func (x Restic) Snapshots(ctx context.Context) ([]Snapshot, error) {
	log := &Log{}
	out, err := x.run(ctx, log, "snapshots", "--json", "--tag", "task:"+x.Task)
	if err != nil {
		return nil, err
	}
	var s []Snapshot
	if err := json.Unmarshal([]byte(out), &s); err != nil {
		return nil, err
	}
	for i, j := 0, len(s)-1; i < j; i, j = i+1, j-1 {
		s[i], s[j] = s[j], s[i]
	}
	return s, nil
}

// Restore writes the files of backup id (which backed up folder src) into target, a new
// folder: nothing existing is overwritten.
func (x Restic) Restore(ctx context.Context, id, src, target string, log *Log) error {
	if _, err := os.Stat(target); err == nil {
		return fmt.Errorf("%s exists; restore into a new folder", target)
	}
	if x.subpathRestore(ctx) {
		// id:path restores the folder's content, not the whole path leading to it.
		_, err := x.run(ctx, log, "restore", id+":"+src, "--target", target)
		return err
	}
	// restic before 0.16 (Debian 12 has 0.14) always restores the
	// whole path: restore into a staging folder next to the target, move the folder itself
	// into place, then remove the empty folders that led to it. Only empty folders are removed.
	stage := target + ".partial"
	if _, err := os.Stat(stage); err == nil {
		return fmt.Errorf("%s exists; remove it or restore again later", stage)
	}
	if _, err := x.run(ctx, log, "restore", id, "--include", src, "--target", stage); err != nil {
		return err
	}
	if err := os.Rename(filepath.Join(stage, src), target); err != nil {
		return fmt.Errorf("the backup was restored to %s, but could not be moved into place: %w", filepath.Join(stage, src), err)
	}
	for d := filepath.Dir(filepath.Join(stage, src)); len(d) >= len(stage); d = filepath.Dir(d) {
		if os.Remove(d) != nil {
			break
		}
	}
	return nil
}

// subpathRestore says whether restic understands "restore id:path": restic 0.16.0 and later
// (github.com/restic/restic/releases/tag/v0.16.0, enhancement #3871).
func (x Restic) subpathRestore(ctx context.Context) bool {
	out, err := exec.CommandContext(ctx, "restic", "version").Output()
	if err != nil {
		return true
	}
	return resticAtLeast(string(out), 0, 16)
}

// resticAtLeast reads "restic 0.16.4 compiled with go1.22 on linux/amd64".
func resticAtLeast(version string, major, minor int) bool {
	f := strings.Fields(version)
	if len(f) < 2 {
		return true
	}
	p := strings.SplitN(f[1], ".", 3)
	if len(p) < 2 {
		return true
	}
	ma, err1 := strconv.Atoi(p[0])
	mi, err2 := strconv.Atoi(p[1])
	if err1 != nil || err2 != nil {
		return true
	}
	return ma > major || (ma == major && mi >= minor)
}
