package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/Brethel/bubo-memory/internal/api"
	"github.com/Brethel/bubo-memory/internal/db"
	"github.com/Brethel/bubo-memory/internal/logger"
	"github.com/Brethel/bubo-memory/internal/mcpserver"
	"github.com/Brethel/bubo-memory/internal/transport"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

const version = "bubo-0.1.0"

type config struct {
	listenAddress string
	dataDir       string
	logLevel      slog.Level
	showVersion   bool
	mcpMode       bool
	mcpBank       string
	apiToken      string
}

func parseConfig(args []string) (config, error) {
	fs := flag.NewFlagSet("bubo", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	addr := fs.String("addr", "127.0.0.1:28268", "TCP listen address or Unix socket path")
	network := fs.String("network", "tcp", "listen network: tcp or unix")
	listen := fs.String("listen", "", "listen URL, for example unix:///tmp/bubo.sock")
	dataDir := fs.String("data-dir", ".bubo", "directory for per-bank SQLite databases")
	logLevelFlag := fs.String("log-level", "info", "log level: info, debug, or trace")
	verbose := fs.Bool("v", false, "enable debug verbosity")
	veryVerbose := fs.Bool("vv", false, "enable trace verbosity")
	showVersion := fs.Bool("version", false, "print version and exit")
	mcpMode := fs.Bool("mcp", false, "run MCP server over stdio")
	mcpBank := fs.String("mcp-bank", "", "optional bank ID authorization boundary for MCP mode")
	apiToken := fs.String("api-token", "", "optional bearer token required on /v1 and /mcp requests (empty disables auth)")
	if err := fs.Parse(args); err != nil {
		return config{}, err
	}
	lvl, err := logger.ParseLevel(*logLevelFlag, *verbose, *veryVerbose)
	if err != nil {
		return config{}, err
	}
	listenAddress := *listen
	if listenAddress == "" {
		listenAddress = *network + "://" + *addr
	}
	return config{
		listenAddress: listenAddress,
		dataDir:       *dataDir,
		logLevel:      lvl,
		showVersion:   *showVersion,
		mcpMode:       *mcpMode,
		mcpBank:       *mcpBank,
		apiToken:      *apiToken,
	}, nil
}

func run(args []string, out io.Writer, stop <-chan struct{}) error {
	cfg, err := parseConfig(args)
	if err != nil {
		return err
	}
	if cfg.showVersion {
		_, err := fmt.Fprintln(out, version)
		return err
	}
	appLog := logger.NewJSON(out, cfg.logLevel)
	manager, err := db.NewManager(cfg.dataDir)
	if err != nil {
		return err
	}
	defer manager.Close()

	if cfg.mcpMode {
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		go func() {
			select {
			case <-stop:
				cancel()
			case <-ctx.Done():
			}
		}()
		srv := mcpserver.New(version, manager, mcpserver.Options{ScopedBankID: cfg.mcpBank})
		err := srv.Run(ctx, &mcp.StdioTransport{})
		if err != nil && ctx.Err() == nil {
			return err
		}
		return nil
	}

	server, err := transport.NewServer(api.NewHandlerWithOptions(version, manager, handlerOptsFromConfig(cfg), appLog), cfg.listenAddress)

	if err != nil {
		return err
	}
	defer server.Close()

	serveErr := make(chan error, 1)
	go func() { serveErr <- server.Serve() }()
	appLog.Info("bubo listening", "listen", cfg.listenAddress, "data_dir", cfg.dataDir, "version", version)

	select {
	case err := <-serveErr:
		if err != nil && err != http.ErrServerClosed {
			return err
		}
		return nil
	case <-stop:
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		return server.Shutdown(ctx)
	}
}

func handlerOptsFromConfig(cfg config) []api.HandlerOption {
	if cfg.apiToken == "" {
		return nil
	}
	return []api.HandlerOption{api.WithAPIToken(cfg.apiToken)}
}

func main() {
	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, os.Interrupt, syscall.SIGTERM)
	stop := make(chan struct{})
	go func() {
		<-sigCh
		close(stop)
	}()
	if err := run(os.Args[1:], os.Stdout, stop); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
