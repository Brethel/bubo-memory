package transport

import (
	"context"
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

func TestParseListenAddressAndErrorBranches(t *testing.T) {
	if netw, addr, err := ParseListenAddress("tcp://127.0.0.1:0"); err != nil || netw != "tcp" || addr != "127.0.0.1:0" {
		t.Fatalf("ParseListenAddress(tcp://) = %q, %q, %v", netw, addr, err)
	}
	for _, raw := range []string{"", "unix://", "http://127.0.0.1:8080", "tcp://127.0.0.1:8080/extra"} {
		if _, _, err := ParseListenAddress(raw); err == nil {
			t.Fatalf("ParseListenAddress(%q) unexpectedly succeeded", raw)
		}
		if _, err := NewServer(http.NotFoundHandler(), raw); err == nil {
			t.Fatalf("NewServer(%q) unexpectedly succeeded", raw)
		}
	}
	if _, err := Listen("unix", ""); err == nil {
		t.Fatal("expected error for empty unix path")
	}
	regFile := filepath.Join(t.TempDir(), "regular.file")
	if err := os.WriteFile(regFile, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Listen("unix", regFile); err == nil {
		t.Fatal("expected error refusing to overwrite regular file")
	}

	tcpServer, err := NewServer(http.NotFoundHandler(), "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- tcpServer.Serve() }()
	if err := tcpServer.Shutdown(context.Background()); err != nil {
		t.Fatal(err)
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
}
