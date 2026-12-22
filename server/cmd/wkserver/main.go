package main

import (
	"context"
	"errors"
	"flag"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"wonder-world/server/internal/data"
	"wonder-world/server/internal/store"
	"wonder-world/server/internal/world"
)

func main() {
	addr := flag.String("addr", ":8081", "HTTP/WebSocket listen address")
	dataDir := flag.String("data-dir", "../shared/data", "Path to canonical shared/data JSON directory")
	dbPath := flag.String("db", "./data/wonderworld.db", "Path to persistent SQLite database file")
	flag.Parse()

	gd, err := data.Load(*dataDir)
	if err != nil {
		log.Fatalf("failed to load game data from %s: %v", *dataDir, err)
	}

	st, err := store.Open(*dbPath)
	if err != nil {
		log.Fatalf("failed to open store at %s: %v", *dbPath, err)
	}
	defer func() {
		if err := st.Close(); err != nil {
			log.Printf("failed to close store: %v", err)
		}
	}()

	w := world.New(gd, st, world.Options{})
	defer w.Close()

	srv := &http.Server{
		Addr:              *addr,
		Handler:           w.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
	}

	errCh := make(chan error, 1)
	go func() {
		log.Printf("Wonder World server listening on %s (ws: /ws, health: /health, maps: %v)", *addr, w.MapIDs())
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		}
		close(errCh)
	}()

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)

	select {
	case sig := <-sigCh:
		log.Printf("received signal %s, shutting down...", sig)
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = srv.Shutdown(ctx)
	case err := <-errCh:
		if err != nil {
			log.Fatalf("server error: %v", err)
		}
	}
}
