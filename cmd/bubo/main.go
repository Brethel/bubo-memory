package main

import (
	"context"
	"flag"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/Brethel/bubo-memory/internal/api"
	"github.com/Brethel/bubo-memory/internal/db"
	"github.com/Brethel/bubo-memory/internal/transport"
)

func main() {
	addr := flag.String("addr", "127.0.0.1:8888", "TCP listen address or Unix socket path")
	network := flag.String("network", "tcp", "listen network: tcp or unix")
	listen := flag.String("listen", "", "listen URL, for example unix:///tmp/bubo.sock")
	dataDir := flag.String("data-dir", ".bubo", "directory for per-bank SQLite databases")
	flag.Parse()

	manager, err := db.NewManager(*dataDir)
	if err != nil {
		log.Fatal(err)
	}
	defer manager.Close()

	listenAddress := *listen
	if listenAddress == "" {
		listenAddress = *network + "://" + *addr
	}
	server, err := transport.NewServer(api.NewHandler("bubo-dev", manager), listenAddress)
	if err != nil {
		log.Fatal(err)
	}
	defer server.Close()

	serveErr := make(chan error, 1)
	go func() { serveErr <- server.Serve() }()
	log.Printf("bubo listening on %s (data dir %s)", listenAddress, *dataDir)

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt, syscall.SIGTERM)
	select {
	case err := <-serveErr:
		if err != nil && err != http.ErrServerClosed {
			log.Fatal(err)
		}
	case <-stop:
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := server.Shutdown(ctx); err != nil {
			log.Fatal(err)
		}
	}
}
