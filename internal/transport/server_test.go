package transport

import (
	"net"
	"net/http"
	"os"
	"path/filepath"
	"testing"
)

func shortSocketPath(t *testing.T) string {
	t.Helper()
	dir, err := os.MkdirTemp("/tmp", "bubo-t-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	return filepath.Join(dir, "bubo.sock")
}

func TestListenUnixCreates0600Socket(t *testing.T) {
	path := shortSocketPath(t)
	listener, err := Listen("unix", path)
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()

	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("socket mode = %o, want 600", info.Mode().Perm())
	}
}

func TestListenUnixRemovesStaleSocket(t *testing.T) {
	path := shortSocketPath(t)
	stale, err := net.Listen("unix", path)
	if err != nil {
		t.Fatal(err)
	}
	if err := stale.Close(); err != nil {
		t.Fatal(err)
	}

	listener, err := Listen("unix", path)
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
}

func TestListenUnixRejectsActiveSocket(t *testing.T) {
	path := shortSocketPath(t)
	active, err := net.Listen("unix", path)
	if err != nil {
		t.Fatal(err)
	}
	defer active.Close()

	if listener, err := Listen("unix", path); err == nil {
		listener.Close()
		t.Fatal("expected active socket error")
	}
}

func TestNewServerParsesUnixURL(t *testing.T) {
	server, err := NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}), "unix://"+shortSocketPath(t))
	if err != nil {
		t.Fatal(err)
	}
	if server.Network() != "unix" {
		t.Fatalf("network = %q, want unix", server.Network())
	}
	server.Close()
}
