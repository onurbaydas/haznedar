package main

import (
	"context"
	"crypto/tls"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"log/slog"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/onurbaydas/haznedar/internal/api"
	"github.com/onurbaydas/haznedar/internal/app"
	"github.com/onurbaydas/haznedar/internal/auth"
	"github.com/onurbaydas/haznedar/web"
)

// SocketPath is where the daemon listens for the local haznedar command (root only).
const SocketPath = "/run/haznedar/haznedar.sock"

func serve(ctx context.Context, stateDir string, args []string) error {
	fl := flag.NewFlagSet("serve", flag.ContinueOnError)
	listen := fl.String("listen", "0.0.0.0:8421", "address for the web interface and API")
	tlsMode := fl.String("tls", "on", "on (self-signed certificate created on first start, replaceable), off (only behind a TLS proxy)")
	authMode := fl.String("auth", "pam", "pam: the system's accounts (through PAM, or /etc/shadow in the musl build); none: development only, refused unless listening on localhost")
	debug := fl.Bool("debug", false, "log every command run on the host")
	if err := fl.Parse(args); err != nil {
		return err
	}
	level := slog.LevelInfo
	if *debug {
		level = slog.LevelDebug
	}
	log := slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: level}))
	if os.Geteuid() != 0 {
		return errors.New("the daemon runs as root: it manages disks, services and users")
	}
	lock, err := app.Lock(stateDir)
	if err != nil {
		return fmt.Errorf("%w (is haznedar already running?)", err)
	}
	defer lock.Close()
	a, err := app.Open(ctx, stateDir, log)
	if err != nil {
		return err
	}
	authn := auth.System()
	switch *authMode {
	case "pam", "system":
		if !auth.SystemAvailable {
			return errors.New("this binary was built without PAM or /etc/shadow support; use a release build")
		}
	case "none":
		host, _, _ := net.SplitHostPort(*listen)
		if host != "127.0.0.1" && host != "localhost" && host != "::1" {
			return errors.New("-auth none is only allowed with -listen on localhost")
		}
		authn = auth.NoAuth{}
		log.Warn("sign-in is disabled (-auth none): development mode")
	default:
		return fmt.Errorf("unknown -auth %q", *authMode)
	}
	am, err := auth.NewManager(authn, stateDir)
	if err != nil {
		return err
	}
	var ui fs.FS
	if sub, err := fs.Sub(web.Dist, "dist"); err == nil {
		if _, err := fs.Stat(sub, "index.html"); err == nil {
			ui = sub
		}
	}
	srv := &api.Server{App: a, Auth: am, UI: ui, Log: log}
	h := srv.Handler()

	errc := make(chan error, 2)
	web := &http.Server{Addr: *listen, Handler: h, ReadHeaderTimeout: 10 * time.Second, IdleTimeout: 2 * time.Minute,
		ErrorLog: slog.NewLogLogger(log.Handler(), slog.LevelWarn)}
	ln, err := net.Listen("tcp", *listen)
	if err != nil {
		return err
	}
	if *tlsMode == "on" {
		cert, err := auth.Certificate(stateDir)
		if err != nil {
			return err
		}
		web.TLSConfig = &tls.Config{Certificates: []tls.Certificate{cert}, MinVersion: tls.VersionTLS12}
		go func() { errc <- web.ServeTLS(ln, "", "") }()
	} else {
		go func() { errc <- web.Serve(ln) }()
	}

	// The local socket: the haznedar command talks to the daemon here, as root.
	_ = os.MkdirAll(filepath.Dir(SocketPath), 0o700)
	_ = os.Remove(SocketPath)
	uln, err := net.Listen("unix", SocketPath)
	if err != nil {
		return err
	}
	_ = os.Chmod(SocketPath, 0o600)
	local := &http.Server{Handler: rootOnly(api.WithUser(h, "root")), ReadHeaderTimeout: 10 * time.Second,
		ConnContext: func(ctx context.Context, c net.Conn) context.Context { return context.WithValue(ctx, connKey{}, c) }}
	go func() { errc <- local.Serve(uln) }()

	log.Info("haznedar is running", "version", app.Version, "listen", *listen, "tls", *tlsMode, "os", a.Host.OS.Pretty)
	sdNotify("READY=1")
	go watchdog(ctx)
	go a.SnapshotScheduler(ctx)
	go a.MonitorLoop(ctx)
	go a.TaskScheduler(ctx)

	select {
	case <-ctx.Done():
	case err := <-errc:
		if !errors.Is(err, http.ErrServerClosed) {
			return err
		}
	}
	sdNotify("STOPPING=1")
	sctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	_ = web.Shutdown(sctx)
	_ = local.Shutdown(sctx)
	_ = os.Remove(SocketPath)
	return nil
}

type connKey struct{}

// rootOnly admits only connections from uid 0 (SO_PEERCRED), on top of the socket's 0600 mode.
func rootOnly(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		uc, ok := r.Context().Value(connKey{}).(*net.UnixConn)
		if !ok {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		raw, err := uc.SyscallConn()
		if err != nil {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		var cred *syscall.Ucred
		_ = raw.Control(func(fd uintptr) {
			cred, _ = syscall.GetsockoptUcred(int(fd), syscall.SOL_SOCKET, syscall.SO_PEERCRED)
		})
		if cred == nil || cred.Uid != 0 {
			http.Error(w, "only root may use the local socket", http.StatusForbidden)
			return
		}
		h.ServeHTTP(w, r)
	})
}

// sdNotify tells systemd about the daemon's state (Type=notify units).
func sdNotify(state string) {
	sock := os.Getenv("NOTIFY_SOCKET")
	if sock == "" {
		return
	}
	if strings.HasPrefix(sock, "@") {
		sock = "\x00" + sock[1:]
	}
	c, err := net.DialUnix("unixgram", nil, &net.UnixAddr{Name: sock, Net: "unixgram"})
	if err != nil {
		return
	}
	defer c.Close()
	_, _ = c.Write([]byte(state))
}

func watchdog(ctx context.Context) {
	usec := os.Getenv("WATCHDOG_USEC")
	var n int64
	if _, err := fmt.Sscan(usec, &n); err != nil || n <= 0 {
		return
	}
	t := time.NewTicker(time.Duration(n/2) * time.Microsecond)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			sdNotify("WATCHDOG=1")
		}
	}
}
