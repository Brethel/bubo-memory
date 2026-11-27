//go:build bdd

package bubo_test

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"github.com/Brethel/bubo-memory/internal/api"
	"github.com/Brethel/bubo-memory/internal/db"
	"github.com/Brethel/bubo-memory/internal/transport"
	"github.com/cucumber/godog"
)

type transportState struct {
	dataDir   string
	socketDir string
	socket    string
	server    *transport.Server
	manager   *db.Manager
	status    int
}

type transportStateKey struct{}

func registerTransportSteps(ctx *godog.ScenarioContext) {
	ctx.After(func(ctx context.Context, _ *godog.Scenario, err error) (context.Context, error) {
		if state, ok := ctx.Value(transportStateKey{}).(*transportState); ok && state != nil {
			if state.server != nil {
				state.server.Close()
			}
			if state.manager != nil {
				state.manager.Close()
			}
			os.RemoveAll(state.dataDir)
			os.RemoveAll(state.socketDir)
		}
		return ctx, err
	})
	ctx.Step(`^Bubo is configured to listen on "unix:///tmp/bubo.sock"$`, configureUnix)
	ctx.Step(`^Bubo starts up$`, startTransport)
	ctx.Step(`^the socket file "/tmp/bubo.sock" must exist$`, socketExists)
	ctx.Step(`^its file mode permissions must be exactly 0600 \(owner read/write only\)$`, socketMode)
	ctx.Step(`^an HTTP request over the socket to "/health" returns 200 OK$`, healthOverSocket)
	ctx.Step(`^a dead socket file exists at "/tmp/bubo.sock"$`, deadSocketExists)
	ctx.Step(`^Bubo starts up with "unix:///tmp/bubo.sock"$`, startTransport)
	ctx.Step(`^Bubo removes the dead socket and starts successfully without crashing$`, startedSuccessfully)
}

func transportStateFor(ctx context.Context) (context.Context, *transportState, error) {
	if state, ok := ctx.Value(transportStateKey{}).(*transportState); ok && state != nil {
		return ctx, state, nil
	}
	dataDir, err := os.MkdirTemp("", "bubo-transport-data-")
	if err != nil {
		return ctx, nil, err
	}
	socketDir, err := os.MkdirTemp("/tmp", "bubo-s-")
	if err != nil {
		return ctx, nil, err
	}
	state := &transportState{dataDir: dataDir, socketDir: socketDir, socket: filepath.Join(socketDir, "bubo.sock")}
	return context.WithValue(ctx, transportStateKey{}, state), state, nil
}

func configureUnix(ctx context.Context) (context.Context, error) {
	ctx, _, err := transportStateFor(ctx)
	return ctx, err
}

func deadSocketExists(ctx context.Context) (context.Context, error) {
	ctx, state, err := transportStateFor(ctx)
	if err != nil {
		return ctx, err
	}
	if state == nil {
		return ctx, fmt.Errorf("transport state is nil")
	}
	listener, err := net.Listen("unix", state.socket)
	if err != nil {
		return ctx, err
	}
	return ctx, listener.Close()
}

func startTransport(ctx context.Context) (context.Context, error) {
	ctx, state, err := transportStateFor(ctx)
	if err != nil {
		return ctx, err
	}
	manager, err := db.NewManager(state.dataDir)
	if err != nil {
		return ctx, err
	}
	state.manager = manager
	state.server, err = transport.NewServer(api.NewHandler("bubo-bdd", manager), "unix://"+state.socket)
	if err != nil {
		manager.Close()
		return ctx, err
	}
	go func() { _ = state.server.Serve() }()
	for i := 0; i < 50; i++ {
		if _, statErr := os.Stat(state.socket); statErr == nil {
			return ctx, nil
		}
		time.Sleep(10 * time.Millisecond)
	}
	return ctx, fmt.Errorf("socket did not start: %s", state.socket)
}

func socketExists(ctx context.Context) error {
	_, state, err := transportStateFor(ctx)
	if err != nil {
		return err
	}
	_, err = os.Stat(state.socket)
	return err
}

func socketMode(ctx context.Context) error {
	_, state, err := transportStateFor(ctx)
	if err != nil {
		return err
	}
	info, err := os.Stat(state.socket)
	if err != nil {
		return err
	}
	if info.Mode().Perm() != 0o600 {
		return fmt.Errorf("socket mode = %o, want 600", info.Mode().Perm())
	}
	return nil
}

func healthOverSocket(ctx context.Context) error {
	_, state, err := transportStateFor(ctx)
	if err != nil {
		return err
	}
	client := &http.Client{Transport: &http.Transport{DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, "unix", state.socket)
	}}}
	response, err := client.Get("http://bubo/health")
	if err != nil {
		return err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return fmt.Errorf("status = %d, want 200", response.StatusCode)
	}
	return nil
}

func startedSuccessfully(ctx context.Context) error {
	return socketExists(ctx)
}
