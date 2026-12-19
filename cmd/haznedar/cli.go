package main

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"
	"syscall"

	"github.com/onurbaydas/haznedar/internal/app"
	"github.com/onurbaydas/haznedar/internal/monitor"
	"github.com/onurbaydas/haznedar/internal/shares"
	"github.com/onurbaydas/haznedar/internal/snapshots"
	"github.com/onurbaydas/haznedar/internal/storage"
	"github.com/onurbaydas/haznedar/internal/users"
)

// cli runs a command in this process. It needs the state lock: when the daemon runs, the
// command is sent to it instead (client.go).
func cli(ctx context.Context, stateDir, cmd string, args []string) error {
	if os.Geteuid() != 0 {
		return errors.New("run as root (sudo haznedar " + cmd + ")")
	}
	if cmd == "uninstall" {
		// The daemon is part of what is removed; this process does the work. If the uninstall
		// is cancelled before anything was undone, the service is started again.
		if stopDaemon(ctx) {
			defer func() {
				if _, err := os.Stat(stateDir); err == nil && uninstallCancelled {
					serviceCtl(context.WithoutCancel(ctx), "start")
				}
			}()
		}
	}
	lock, err := app.Lock(stateDir)
	if errors.Is(err, app.ErrLocked) {
		return viaDaemon(ctx, cmd, args)
	}
	if err != nil {
		return err
	}
	defer lock.Close()
	a, err := app.Open(ctx, stateDir, logger())
	if err != nil {
		return err
	}
	if _, ok := apiCmds[cmd]; ok {
		return runAPICmd(cmd, args, inProcess(ctx, a))
	}
	has := func(f string) bool { return slices.Contains(args, f) }
	need := func(n int) error {
		if len(args) < n {
			return fmt.Errorf("%s needs %d argument(s); see haznedar help", cmd, n)
		}
		return nil
	}
	switch cmd {
	case "info":
		return printJSON(map[string]any{"host": a.Host, "pools": a.PoolCapabilities(), "version": app.Version})
	case "disks":
		d, err := a.Disks(ctx)
		if err != nil {
			return err
		}
		return printJSON(d)
	case "pools":
		return printJSON(a.Pools(ctx))
	case "pool-create":
		if err := need(1); err != nil {
			return err
		}
		var req storage.PoolRequest
		if err := readJSON(args[0], &req); err != nil {
			return err
		}
		return jobResult(a.CreatePool(ctx, req, "root", true))
	case "pool-remove":
		if err := need(1); err != nil {
			return err
		}
		return jobResult(a.RemovePool(ctx, args[0], has("--destroy"), args[0], "root"))
	case "shares":
		return printJSON(a.Shares())
	case "share-save":
		if err := need(1); err != nil {
			return err
		}
		var s shares.Share
		if err := readJSON(args[0], &s); err != nil {
			return err
		}
		return jobResult(a.SaveShare(ctx, s, "root", true))
	case "share-delete":
		if err := need(1); err != nil {
			return err
		}
		return jobResult(a.DeleteShare(args[0], has("--delete-data"), args[0], "root", true))
	case "users":
		u, g := a.Users(ctx)
		return printJSON(map[string]any{"users": u, "groups": g})
	case "user-create":
		if err := need(1); err != nil {
			return err
		}
		pw, err := readPassword()
		if err != nil {
			return err
		}
		return jobResult(a.CreateUser(users.Request{Name: args[0], Password: pw}, "root", true))
	case "user-delete":
		if err := need(1); err != nil {
			return err
		}
		return jobResult(a.DeleteUser(ctx, args[0], "root", true))
	case "snapshots":
		if err := need(1); err != nil {
			return err
		}
		v, err := a.Snapshots(ctx, args[0])
		if err != nil {
			return err
		}
		return printJSON(v)
	case "snapshot-take":
		if err := need(1); err != nil {
			return err
		}
		note := ""
		if len(args) > 1 {
			note = strings.Join(args[1:], " ")
		}
		name, err := a.TakeSnapshot(ctx, args[0], note)
		if err == nil {
			fmt.Println(name)
		}
		return err
	case "snapshot-delete":
		if err := need(2); err != nil {
			return err
		}
		return a.DeleteSnapshot(ctx, args[0], args[1])
	case "snapshot-restore":
		if err := need(2); err != nil {
			return err
		}
		return jobResult(a.RestoreSnapshot(ctx, args[0], args[1], "root", true))
	case "snapshot-schedule":
		if err := need(2); err != nil {
			return err
		}
		var p snapshots.Policy
		if err := readJSON(args[1], &p); err != nil {
			return err
		}
		p.Share = args[0]
		return a.SetSnapshotPolicy(p)
	case "alerts":
		if err := a.CheckNow(ctx, true); err != nil {
			return err
		}
		return printJSON(a.Monitor(ctx).Open)
	case "alerts-test":
		return a.TestNotification(ctx)
	case "monitor":
		return printJSON(a.Monitor(ctx))
	case "notify-set":
		if err := need(1); err != nil {
			return err
		}
		var v monitor.Settings
		if err := readJSON(args[0], &v); err != nil {
			return err
		}
		return a.SaveNotifySettings(v)
	case "maintenance-set":
		if err := need(1); err != nil {
			return err
		}
		var v monitor.Maintenance
		if err := readJSON(args[0], &v); err != nil {
			return err
		}
		return a.SaveMaintenance(v)
	case "scrub":
		if err := need(1); err != nil {
			return err
		}
		return a.Scrub(ctx, args[0])
	case "jobs":
		return printJSON(a.Jobs.List(50))
	case "ledger":
		return printJSON(a.Engine.Ledger.Records(nil))
	case "uninstall":
		return uninstall(ctx, a, stateDir, has("--yes"), has("--package"))
	}
	usage()
	return fmt.Errorf("unknown command %q", cmd)
}

func readPassword() (string, error) {
	r := bufio.NewReader(os.Stdin)
	l, err := r.ReadString('\n')
	if err != nil && l == "" {
		return "", errors.New("give the password on standard input")
	}
	return strings.TrimRight(l, "\r\n"), nil
}

// uninstallCancelled is set when the user said no: nothing was undone, so the service that was
// stopped for the uninstall is started again.
var uninstallCancelled bool

// uninstall undoes every change. fromPackage is set by the removal scripts of the .deb and
// .rpm packages: they run while the package manager holds its lock, so they stop before
// undoing anything when that would need apt, dnf or zypper (see PackageRemovalBlockers).
func uninstall(ctx context.Context, a *app.App, stateDir string, yes, fromPackage bool) error {
	recs := a.Engine.Ledger.Records(nil)
	if fromPackage {
		if b := a.PackageRemovalBlockers(); len(b) > 0 {
			uninstallCancelled = true
			fmt.Fprintln(os.Stderr, "Haznedar set things up that the package manager cannot undo while it removes Haznedar:")
			for _, x := range b {
				fmt.Fprintln(os.Stderr, "  -", x)
			}
			fmt.Fprintln(os.Stderr, "Run sudo haznedar uninstall first (it undoes every change; pools and files stay), then remove the package again.")
			return errors.New("the package was not removed; nothing was changed")
		}
	}
	fmt.Printf("Haznedar will undo %d recorded changes. Pools, shares' files, users' data and encryption keys stay.\n", len(recs))
	if !yes {
		fmt.Print("Continue? [y/N] ")
		var ans string
		fmt.Scanln(&ans)
		if !strings.EqualFold(strings.TrimSpace(ans), "y") {
			uninstallCancelled = true
			return errors.New("cancelled")
		}
	}
	errs := a.Engine.Uninstall(ctx)
	for _, k := range a.Engine.TakeKept() {
		fmt.Println("kept:", k)
	}
	for _, e := range errs {
		fmt.Println("could not undo:", e)
	}
	if len(errs) > 0 {
		return fmt.Errorf("%d changes could not be undone; they are still in the ledger, run uninstall again after fixing them", len(errs))
	}
	// Haznedar's own records go last: the ledger is empty now, so nothing in the state directory
	// is needed any more (pools describe themselves on their disks, keys live in /etc/haznedar).
	if err := os.RemoveAll(stateDir); err != nil {
		return fmt.Errorf("all changes were undone, but %s could not be removed: %w", stateDir, err)
	}
	_ = os.RemoveAll("/run/haznedar")
	// Undone files and the removed state are on disk before this returns: a power cut right
	// after must not bring back a ledger of changes that are gone (found in the lab).
	syscall.Sync()
	if self, _ := os.Executable(); self == app.PackagedPath && !fromPackage {
		fmt.Println("All changes were undone. The program itself came from a package: remove it with")
		fmt.Println("apt remove haznedar, dnf remove haznedar, zypper remove haznedar or pacman -R haznedar-bin.")
		return nil
	}
	fmt.Println("All changes were undone. Haznedar is removed.")
	return nil
}
