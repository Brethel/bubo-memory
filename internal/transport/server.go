package transport

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

type Server struct {
	httpServer *http.Server
	listener   net.Listener
	network    string
	address    string
	closeOnce  sync.Once
	closeErr   error
}

func Listen(network, address string) (net.Listener, error) {
	if network != "unix" {
		return net.Listen(network, address)
	}
	if address == "" {
		return nil, errors.New("unix socket path cannot be empty")
	}
	if err := os.MkdirAll(filepath.Dir(address), 0o700); err != nil {
		return nil, fmt.Errorf("create socket directory: %w", err)
	}
	if info, err := os.Lstat(address); err == nil {
		if info.Mode()&os.ModeSocket == 0 {
			return nil, fmt.Errorf("refusing to replace non-socket path %q", address)
		}
		probe, dialErr := net.DialTimeout("unix", address, 100*time.Millisecond)
		if dialErr == nil {
			probe.Close()
			return nil, fmt.Errorf("unix socket already active: %s", address)
		}
		if err := os.Remove(address); err != nil {
			return nil, fmt.Errorf("remove stale unix socket: %w", err)
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return nil, fmt.Errorf("inspect unix socket: %w", err)
	}

	listener, err := net.Listen("unix", address)
	if err != nil {
		return nil, fmt.Errorf("listen on unix socket: %w", err)
	}
	if err := os.Chmod(address, 0o600); err != nil {
		listener.Close()
		os.Remove(address)
		return nil, fmt.Errorf("set unix socket permissions: %w", err)
	}
	return listener, nil
}

func NewServer(handler http.Handler, listenAddress string) (*Server, error) {
	network, address, err := ParseListenAddress(listenAddress)
	if err != nil {
		return nil, err
	}
	listener, err := Listen(network, address)
	if err != nil {
		return nil, err
	}
	return &Server{
		httpServer: &http.Server{Handler: handler},
		listener:   listener,
		network:    network,
		address:    address,
	}, nil
}

func ParseListenAddress(raw string) (string, string, error) {
	if raw == "" {
		return "", "", errors.New("listen address cannot be empty")
	}
	if strings.HasPrefix(raw, "unix://") {
		path := strings.TrimPrefix(raw, "unix://")
		if path == "" {
			return "", "", errors.New("unix socket path cannot be empty")
		}
		return "unix", path, nil
	}
	if strings.Contains(raw, "://") {
		parsed, err := url.Parse(raw)
		if err != nil || parsed.Scheme != "tcp" || parsed.Host == "" || parsed.Path != "" {
			return "", "", fmt.Errorf("unsupported listen address %q", raw)
		}
		return "tcp", parsed.Host, nil
	}
	return "tcp", raw, nil
}

func (s *Server) Network() string {
	return s.network
}

func (s *Server) Serve() error {
	err := s.httpServer.Serve(s.listener)
	if errors.Is(err, http.ErrServerClosed) {
		return nil
	}
	return err
}

func (s *Server) Shutdown(ctx context.Context) error {
	err := s.httpServer.Shutdown(ctx)
	cleanupErr := s.cleanupSocket()
	if err != nil {
		return err
	}
	return cleanupErr
}

func (s *Server) Close() error {
	s.closeOnce.Do(func() {
		s.closeErr = s.httpServer.Close()
		if cleanupErr := s.cleanupSocket(); s.closeErr == nil {
			s.closeErr = cleanupErr
		}
	})
	return s.closeErr
}

func (s *Server) cleanupSocket() error {
	if s.network != "unix" {
		return nil
	}
	if err := os.Remove(s.address); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("remove unix socket: %w", err)
	}
	return nil
}
