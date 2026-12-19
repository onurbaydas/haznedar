// Command haznedar is the Haznedar storage manager: the daemon (haznedar serve) and the
// command-line interface to it.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/signal"
	"strings"
	"syscall"

	"github.com/onurbaydas/haznedar/internal/app"
	"github.com/onurbaydas/haznedar/internal/jobs"
)

const defaultState = "/var/lib/haznedar"

func usage() {
	fmt.Fprint(os.Stderr, `Haznedar - storage manager for the Linux you already run

Usage: haznedar <command> [arguments]

  install                  set Haznedar up as a service (again: upgrade it)
  serve                    run the daemon (systemd starts it)
  info                     what Haznedar knows about this system
  disks                    disks and their health
  pools                    pools and their state
  pool-create JSON         create a pool; JSON as in the API (- reads stdin)
  pool-remove NAME [--destroy]
  shares                   shares
  share-save JSON          create or change a share
  share-delete NAME [--delete-data]
  snapshots SHARE          a share's snapshots and schedule
  snapshot-take SHARE [NOTE]
  snapshot-delete SHARE SNAPSHOT
  snapshot-restore SHARE SNAPSHOT   files back as in the snapshot (current state kept as a snapshot)
  snapshot-schedule SHARE JSON      e.g. '{"keep":{"hourly":24,"daily":14,"weekly":8,"monthly":12}}'
  alerts                   check now and list open problems
  alerts-test              send a test message to the configured e-mail and webhooks
  monitor                  open problems, history, notification and maintenance settings
  notify-set JSON          e-mail/webhook settings, e.g. '{"webhooks":[{"name":"phone","url":"https://ntfy.sh/x","format":"ntfy"}],"minSeverity":"warning","remindHours":24,"resolved":true}'
  maintenance-set JSON     e.g. '{"smartShort":"weekly","smartLong":"monthly","scrub":"monthly","hour":2}'
  metrics                  the Prometheus metrics (also at https://HOST:8421/metrics with an API token)
  scrub POOL               check every block of a pool now (ZFS, Btrfs, Linux RAID)
  users                    users and groups
  user-create NAME         create a share user (password on stdin)
  user-delete NAME
  jobs                     recent jobs
  ledger                   every change Haznedar made to this system
  uninstall [--yes]        undo every change Haznedar made (your data stays)
  completion bash|zsh|fish print a shell completion script
  version

More commands (each is one API call, the same as the web UI makes):
`+apiUsage()+`
Environment: HAZNEDAR_STATE (default /var/lib/haznedar)
`)
}

func main() {
	if len(os.Args) < 2 {
		usage()
		os.Exit(2)
	}
	stateDir := os.Getenv("HAZNEDAR_STATE")
	if stateDir == "" {
		stateDir = defaultState
	}
	cmd, args := os.Args[1], os.Args[2:]
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	var err error
	switch cmd {
	case "serve":
		err = serve(ctx, stateDir, args)
	case "install":
		err = install(ctx, stateDir)
	case "webdav":
		err = serveWebDAV(ctx, stateDir)
	case "completion":
		shell := ""
		if len(args) > 0 {
			shell = args[0]
		}
		err = completion(os.Stdout, shell)
	case "version", "--version":
		fmt.Println("haznedar", app.Version)
	case "help", "-h", "--help":
		usage()
	default:
		err = cli(ctx, stateDir, cmd, args)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "haznedar:", err)
		os.Exit(1)
	}
}

func readJSON(arg string, v any) error {
	var b []byte
	var err error
	if arg == "-" {
		b, err = io.ReadAll(os.Stdin)
	} else {
		b = []byte(arg)
	}
	if err != nil {
		return err
	}
	dec := json.NewDecoder(strings.NewReader(string(b)))
	dec.DisallowUnknownFields()
	return dec.Decode(v)
}

func printJSON(v any) error {
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	return enc.Encode(v)
}

func jobResult(j *jobs.Job, err error) error {
	if err != nil {
		return err
	}
	for _, e := range j.Events {
		mark := map[string]string{"running": "  …", "done": "  ✓", "failed": "  ✗", "rolled-back": "  ↺", "plan-done": "✓", "plan-failed": "✗"}[string(e.Status)]
		if e.Status == "running" {
			continue
		}
		line := mark + " " + e.Title
		if e.Message != "" {
			line += ": " + e.Message
		}
		fmt.Println(line)
	}
	if j.Result != nil {
		for _, n := range j.Result.Notes {
			fmt.Println("note:", n)
		}
		if !j.Result.OK {
			if len(j.Result.RollbackErrors) > 0 {
				fmt.Println("could not undo:", strings.Join(j.Result.RollbackErrors, "; "))
			}
			return errors.New(j.Result.Error)
		}
	}
	return nil
}

func logger() *slog.Logger {
	return slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelInfo}))
}
