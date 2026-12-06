package main

import (
	"context"
	"errors"
)

func serve(ctx context.Context, stateDir string, args []string) error {
	return errors.New("the daemon is not built yet")
}

func viaDaemon(ctx context.Context, cmd string, args []string) error {
	return errors.New("the Haznedar daemon is running; stop it or use the web interface")
}
