package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/onurbaydas/haznedar/internal/jobs"
)

// viaDaemon sends a command to the running daemon over its local socket.
func viaDaemon(ctx context.Context, cmd string, args []string) error {
	c := &http.Client{Transport: &http.Transport{DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, "unix", SocketPath)
	}}}
	call := func(method, path string, body any) ([]byte, int, error) {
		var rd io.Reader
		if body != nil {
			b, _ := json.Marshal(body)
			rd = bytes.NewReader(b)
		}
		req, _ := http.NewRequestWithContext(ctx, method, "http://haznedar"+path, rd)
		req.Header.Set("Content-Type", "application/json")
		resp, err := c.Do(req)
		if err != nil {
			return nil, 0, fmt.Errorf("cannot reach the daemon at %s: %w", SocketPath, err)
		}
		defer resp.Body.Close()
		b, _ := io.ReadAll(resp.Body)
		if resp.StatusCode >= 400 {
			var e struct {
				Error string `json:"error"`
			}
			_ = json.Unmarshal(b, &e)
			if e.Error == "" {
				e.Error = resp.Status
			}
			return b, resp.StatusCode, errors.New(e.Error)
		}
		return b, resp.StatusCode, nil
	}
	show := func(path string) error {
		b, _, err := call("GET", path, nil)
		if err != nil {
			return err
		}
		var v any
		_ = json.Unmarshal(b, &v)
		return printJSON(v)
	}
	follow := func(b []byte, err error) error {
		if err != nil {
			return err
		}
		var j jobs.Job
		if err := json.Unmarshal(b, &j); err != nil {
			return err
		}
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
	body := func(i int) (any, error) {
		if len(args) <= i {
			return nil, fmt.Errorf("%s needs a JSON argument", cmd)
		}
		var v map[string]any
		return v, readJSON(args[i], &v)
	}
	if _, ok := apiCmds[cmd]; ok {
		return runAPICmd(cmd, args, func(method, path string, b []byte) ([]byte, int, error) {
			if b == nil {
				return call(method, path, nil)
			}
			return call(method, path, json.RawMessage(b))
		})
	}
	has := func(f string) bool { return slices.Contains(args, f) }
	switch cmd {
	case "info":
		return show("/api/v1/system")
	case "disks":
		return show("/api/v1/disks")
	case "pools":
		return show("/api/v1/pools")
	case "shares":
		return show("/api/v1/shares")
	case "users":
		return show("/api/v1/users")
	case "jobs":
		return show("/api/v1/jobs")
	case "ledger":
		return show("/api/v1/ledger")
	case "pool-create":
		v, err := body(0)
		if err != nil {
			return err
		}
		b, _, err := call("POST", "/api/v1/pools", v)
		return follow(b, err)
	case "pool-remove":
		if len(args) < 1 {
			return errors.New("pool-remove needs a pool name")
		}
		q := url.Values{"confirm": {args[0]}}
		if has("--destroy") {
			q.Set("destroy", "1")
		}
		b, _, err := call("DELETE", "/api/v1/pools/"+url.PathEscape(args[0])+"?"+q.Encode(), nil)
		return follow(b, err)
	case "share-save":
		v, err := body(0)
		if err != nil {
			return err
		}
		m, _ := v.(map[string]any)
		name, _ := m["name"].(string)
		b, _, err := call("PUT", "/api/v1/shares/"+url.PathEscape(name), v)
		return follow(b, err)
	case "share-delete":
		if len(args) < 1 {
			return errors.New("share-delete needs a share name")
		}
		q := url.Values{"confirm": {args[0]}}
		if has("--delete-data") {
			q.Set("deleteData", "1")
		}
		b, _, err := call("DELETE", "/api/v1/shares/"+url.PathEscape(args[0])+"?"+q.Encode(), nil)
		return follow(b, err)
	case "user-create":
		if len(args) < 1 {
			return errors.New("user-create needs a user name")
		}
		pw, err := readPassword()
		if err != nil {
			return err
		}
		b, _, err := call("POST", "/api/v1/users", map[string]any{"name": args[0], "password": pw})
		return follow(b, err)
	case "user-delete":
		if len(args) < 1 {
			return errors.New("user-delete needs a user name")
		}
		b, _, err := call("DELETE", "/api/v1/users/"+url.PathEscape(args[0]), nil)
		return follow(b, err)
	case "snapshots":
		if len(args) < 1 {
			return errors.New("snapshots needs a share name")
		}
		return show("/api/v1/shares/" + url.PathEscape(args[0]) + "/snapshots")
	case "snapshot-take":
		if len(args) < 1 {
			return errors.New("snapshot-take needs a share name")
		}
		b, _, err := call("POST", "/api/v1/shares/"+url.PathEscape(args[0])+"/snapshots", map[string]any{"note": strings.Join(args[1:], " ")})
		if err != nil {
			return err
		}
		var r struct{ Name string }
		_ = json.Unmarshal(b, &r)
		fmt.Println(r.Name)
		return nil
	case "snapshot-delete":
		if len(args) < 2 {
			return errors.New("snapshot-delete needs a share and a snapshot name")
		}
		_, _, err := call("DELETE", "/api/v1/shares/"+url.PathEscape(args[0])+"/snapshots/"+url.PathEscape(args[1]), nil)
		return err
	case "snapshot-restore":
		if len(args) < 2 {
			return errors.New("snapshot-restore needs a share and a snapshot name")
		}
		b, _, err := call("POST", "/api/v1/shares/"+url.PathEscape(args[0])+"/snapshots/"+url.PathEscape(args[1])+"/restore", nil)
		return follow(b, err)
	case "snapshot-schedule":
		v, err := body(1)
		if err != nil {
			return err
		}
		_, _, err = call("PUT", "/api/v1/shares/"+url.PathEscape(args[0])+"/snapshot-policy", v)
		return err
	case "alerts":
		b, _, err := call("POST", "/api/v1/monitor/check", nil)
		if err != nil {
			return err
		}
		var v struct {
			Open json.RawMessage `json:"open"`
		}
		if err := json.Unmarshal(b, &v); err != nil {
			return err
		}
		var out any
		_ = json.Unmarshal(v.Open, &out)
		return printJSON(out)
	case "monitor":
		return show("/api/v1/monitor")
	case "notify-set", "maintenance-set":
		v, err := body(0)
		if err != nil {
			return err
		}
		path := "/api/v1/monitor/notify"
		if cmd == "maintenance-set" {
			path = "/api/v1/monitor/maintenance"
		}
		_, _, err = call("PUT", path, v)
		return err
	case "metrics":
		b, _, err := call("GET", "/metrics", nil)
		if err == nil {
			_, err = os.Stdout.Write(b)
		}
		return err
	case "alerts-test":
		_, _, err := call("POST", "/api/v1/monitor/notify/test", nil)
		if err == nil {
			fmt.Println("sent")
		}
		return err
	case "scrub":
		if len(args) < 1 {
			return errors.New("scrub needs a pool name")
		}
		_, _, err := call("POST", "/api/v1/pools/"+url.PathEscape(args[0])+"/scrub", nil)
		return err
	case "uninstall":
		return errors.New("stop the daemon first (systemctl stop haznedar), or run the uninstaller, which does both")
	}
	fmt.Fprintln(os.Stderr, "unknown command", cmd)
	usage()
	return errors.New("unknown command")
}
