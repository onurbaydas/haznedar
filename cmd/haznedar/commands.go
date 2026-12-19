package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"sort"
	"strings"
	"time"

	"github.com/onurbaydas/haznedar/internal/api"
	"github.com/onurbaydas/haznedar/internal/app"
	"github.com/onurbaydas/haznedar/internal/jobs"
)

// apiCmd is a command that is one API call. The same table serves the daemon (over its local
// socket) and the offline mode (the API handler runs in this process), so the command line
// can never drift from what the web UI does.
type apiCmd struct {
	Method string
	Path   string // {0}, {1} … are the first arguments (path-escaped)
	Args   []string
	Body   bool // the argument after the path arguments is JSON (- reads stdin)
	Raw    bool // print the reply as text
	Help   string
}

var apiCmds = map[string]apiCmd{
	"pool-disks-check": {Method: "POST", Path: "/api/v1/pools/{0}/disks/check", Args: []string{"POOL"}, Body: true,
		Help: `what a disk change would do, e.g. '{"action":"add","disks":["vdd","vde"]}'`},
	"pool-disks": {Method: "POST", Path: "/api/v1/pools/{0}/disks", Args: []string{"POOL"}, Body: true,
		Help: `add, attach, spare, cache, log, special, replace or remove disks; e.g. '{"action":"replace","member":"vdb","disks":["vdd"]}'`},
	"group-create":          {Method: "POST", Path: "/api/v1/groups", Body: true, Help: `e.g. '{"name":"family","members":["alice","bora"]}'`},
	"group-members":         {Method: "PUT", Path: "/api/v1/groups/{0}/members", Args: []string{"GROUP"}, Body: true, Help: `e.g. family '{"members":["alice","bora"]}'`},
	"group-delete":          {Method: "DELETE", Path: "/api/v1/groups/{0}", Args: []string{"GROUP"}, Help: "delete a group Haznedar made"},
	"user-groups":           {Method: "PUT", Path: "/api/v1/users/{0}/groups", Args: []string{"USER"}, Body: true, Help: `e.g. alice '{"groups":["family"]}'`},
	"pool-mount-degraded":   {Method: "POST", Path: "/api/v1/pools/{0}/mount-degraded", Args: []string{"POOL"}, Help: "mount a Btrfs pool that lost a disk, so the disk can be replaced"},
	"pool-grow":             {Method: "POST", Path: "/api/v1/pools/{0}/grow", Args: []string{"POOL"}, Help: "let the file system use all of a grown pool"},
	"adoptable":             {Method: "GET", Path: "/api/v1/adoptable", Help: "pools and file systems on this server Haznedar could manage"},
	"quotas":                {Method: "GET", Path: "/api/v1/quotas", Help: "user and group quotas: where they can be set, limits and use"},
	"quota-set":             {Method: "PUT", Path: "/api/v1/quotas", Body: true, Help: `e.g. '{"target":"share:media","kind":"user","name":"alice","limit":107374182400}' (limit 0 removes it)`},
	"quotas-on":             {Method: "POST", Path: "/api/v1/pools/{0}/quotas", Args: []string{"POOL"}, Help: "turn on user and group quotas for an ext4 or XFS pool"},
	"tasks":                 {Method: "GET", Path: "/api/v1/tasks", Help: "replication, backup and cloud sync tasks with their recent runs"},
	"task-save":             {Method: "PUT", Path: "/api/v1/tasks", Body: true, Help: "create or change a task (see docs/usage.md for examples)"},
	"task-run":              {Method: "POST", Path: "/api/v1/tasks/{0}/run", Args: []string{"TASK"}, Help: "run a task now (in the background)"},
	"task-stop":             {Method: "POST", Path: "/api/v1/tasks/{0}/stop", Args: []string{"TASK"}, Help: "stop a running task"},
	"task-delete":           {Method: "DELETE", Path: "/api/v1/tasks/{0}", Args: []string{"TASK"}, Help: "delete a task (copies already made stay)"},
	"task-log":              {Method: "GET", Path: "/api/v1/tasks/{0}/runs/{1}", Args: []string{"TASK", "START"}, Help: "one run with its log"},
	"backups":               {Method: "GET", Path: "/api/v1/tasks/{0}/backups", Args: []string{"TASK"}, Help: "the backups of a backup task"},
	"backup-restore":        {Method: "POST", Path: "/api/v1/tasks/{0}/backups/{1}/restore", Args: []string{"TASK", "BACKUP"}, Help: "restore a backup into a new folder of its share"},
	"ssh-key":               {Method: "GET", Path: "/api/v1/ssh", Help: "Haznedar's public SSH key (add it to the other server's authorized_keys)"},
	"ssh-scan":              {Method: "POST", Path: "/api/v1/ssh/scan", Body: true, Help: `a server's host key fingerprints, e.g. '{"host":"nas2"}'`},
	"ssh-trust":             {Method: "POST", Path: "/api/v1/ssh/trust", Body: true, Help: `trust a server's host keys, e.g. '{"host":"nas2","keys":"<ssh-scan keys>"}'`},
	"cloud":                 {Method: "GET", Path: "/api/v1/cloud", Help: "cloud accounts (secrets hidden) and the types offered"},
	"cloud-save":            {Method: "PUT", Path: "/api/v1/cloud", Body: true, Help: `e.g. '{"name":"b2","type":"b2","settings":{"account":"…","key":"…"}}'`},
	"cloud-test":            {Method: "POST", Path: "/api/v1/cloud/{0}/test", Args: []string{"ACCOUNT"}, Help: "check that a cloud account works"},
	"cloud-delete":          {Method: "DELETE", Path: "/api/v1/cloud/{0}", Args: []string{"ACCOUNT"}, Help: "remove a cloud account no task uses"},
	"services":              {Method: "GET", Path: "/api/v1/services", Help: "discovery, UPS, DLNA, FTP, SFTP, WebDAV, S3, directory: settings and state"},
	"service-set":           {Method: "PUT", Path: "/api/v1/services/{0}", Args: []string{"SERVICE"}, Body: true, Help: `turn on/change/off, e.g. sftp '{"enabled":true,"settings":{"users":["alice"]}}'`},
	"volumes":               {Method: "GET", Path: "/api/v1/iscsi", Help: "iSCSI volumes and who is connected"},
	"volume-create":         {Method: "POST", Path: "/api/v1/iscsi", Body: true, Help: `e.g. '{"name":"vm1","pool":"tank","size":107374182400,"thin":true,"initiators":["iqn.1998-01.com.vmware:esx1"]}'`},
	"volume-delete":         {Method: "DELETE", Path: "/api/v1/iscsi/{0}", Args: []string{"VOLUME"}, Help: "stop exporting a volume (its data stays; the web UI can delete it)"},
	"config-export":         {Method: "GET", Path: "/api/v1/config/export", Raw: true, Help: "print the settings as JSON (add secrets: haznedar config-export-secrets); keep it for a reinstall"},
	"config-export-secrets": {Method: "GET", Path: "/api/v1/config/export?secrets=1", Raw: true, Help: "the same, with passwords and keys: keep the file safe"},
	"config-import":         {Method: "POST", Path: "/api/v1/config/import", Body: true, Help: "apply a settings file: haznedar config-import - < file.json; existing items are kept"},
	"audit":                 {Method: "GET", Path: "/api/v1/audit?format=csv", Raw: true, Help: "who did what: sign-ins and every change, as CSV"},
	"pool-adopt":            {Method: "POST", Path: "/api/v1/pools/adopt", Body: true, Help: `manage an existing pool, e.g. '{"kind":"zfs","id":"tank"}'`},
}

type caller func(method, path string, body []byte) ([]byte, int, error)

// runAPICmd runs table command name with args through call, following a started job to its end.
func runAPICmd(name string, args []string, call caller) error {
	c := apiCmds[name]
	if len(args) < len(c.Args) || (c.Body && len(args) < len(c.Args)+1) {
		usageOf := name + " " + strings.Join(c.Args, " ")
		if c.Body {
			usageOf += " JSON"
		}
		return fmt.Errorf("usage: haznedar %s", usageOf)
	}
	path := c.Path
	for i := range c.Args {
		path = strings.ReplaceAll(path, fmt.Sprintf("{%d}", i), url.PathEscape(args[i]))
	}
	var body []byte
	if c.Body {
		var v any
		if err := readJSON(args[len(c.Args)], &v); err != nil {
			return err
		}
		body, _ = json.Marshal(v)
	}
	b, status, err := call(c.Method, path, body)
	if err != nil {
		return err
	}
	if c.Raw {
		_, err := os.Stdout.Write(b)
		return err
	}
	if status == http.StatusAccepted {
		var j jobs.Job
		if json.Unmarshal(b, &j) == nil && j.ID != "" {
			for j.Status == jobs.Running {
				time.Sleep(400 * time.Millisecond)
				nb, _, err := call("GET", "/api/v1/jobs/"+j.ID, nil)
				if err != nil {
					return err
				}
				_ = json.Unmarshal(nb, &j)
			}
			return jobResult(&j, nil)
		}
	}
	if len(bytes.TrimSpace(b)) == 0 {
		return nil
	}
	var v any
	if err := json.Unmarshal(b, &v); err != nil {
		_, err = os.Stdout.Write(b)
		return err
	}
	return printJSON(v)
}

// inProcess calls the API handler of this process as root (the offline mode).
func inProcess(ctx context.Context, a *app.App) caller {
	s := &api.Server{App: a, Log: a.Log}
	h := api.WithUser(s.Handler(), "root")
	return func(method, path string, body []byte) ([]byte, int, error) {
		var rd io.Reader
		if body != nil {
			rd = bytes.NewReader(body)
		}
		req := httptest.NewRequest(method, path, rd).WithContext(ctx)
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, req)
		b := w.Body.Bytes()
		if w.Code >= 400 {
			var e struct {
				Error string `json:"error"`
			}
			_ = json.Unmarshal(b, &e)
			if e.Error == "" {
				e.Error = http.StatusText(w.Code)
			}
			return b, w.Code, errors.New(e.Error)
		}
		return b, w.Code, nil
	}
}

// apiUsage lists the table commands for the help text.
func apiUsage() string {
	names := make([]string, 0, len(apiCmds))
	for n := range apiCmds {
		names = append(names, n)
	}
	sort.Strings(names)
	var b strings.Builder
	for _, n := range names {
		c := apiCmds[n]
		u := n
		if len(c.Args) > 0 {
			u += " " + strings.Join(c.Args, " ")
		}
		if c.Body {
			u += " JSON"
		}
		fmt.Fprintf(&b, "  %-24s %s\n", u, c.Help)
	}
	return b.String()
}
