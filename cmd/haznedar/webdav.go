package main

import (
	"context"
	"crypto/tls"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"time"

	"github.com/onurbaydas/haznedar/internal/auth"
	"github.com/onurbaydas/haznedar/internal/webdav"
)

// serveWebDAV runs the WebDAV service (its own systemd unit, written when WebDAV is turned on).
func serveWebDAV(ctx context.Context, stateDir string) error {
	if os.Geteuid() != 0 {
		return errors.New("the WebDAV service runs as root: it acts as each signed-in user")
	}
	if !auth.SystemAvailable {
		return errors.New("this binary was built without PAM or /etc/shadow support; WebDAV needs one to check passwords")
	}
	cfg, err := webdav.LoadConfig(stateDir)
	if err != nil {
		return err
	}
	cert, err := auth.Certificate(stateDir)
	if err != nil {
		return err
	}
	log := slog.New(slog.NewTextHandler(os.Stderr, nil))
	s := &webdav.Server{Config: cfg, Auth: auth.System(), Log: log}
	srv := &http.Server{Addr: cfg.Listen, Handler: s, ReadHeaderTimeout: 20 * time.Second, IdleTimeout: 5 * time.Minute,
		TLSConfig: &tls.Config{Certificates: []tls.Certificate{cert}, MinVersion: tls.VersionTLS12},
		ErrorLog:  slog.NewLogLogger(log.Handler(), slog.LevelWarn)}
	errc := make(chan error, 1)
	go func() { errc <- srv.ListenAndServeTLS("", "") }()
	log.Info("webdav is running", "listen", cfg.Listen, "shares", len(cfg.Shares))
	sdNotify("READY=1")
	select {
	case <-ctx.Done():
		sctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		return srv.Shutdown(sctx)
	case err := <-errc:
		return err
	}
}
