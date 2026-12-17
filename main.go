package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"
)

func envOr(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

func main() {
	maxWorkers, err := strconv.Atoi(envOr("MAX_WORKERS", "5"))
	if err != nil {
		log.Fatalf("MAX_WORKERS: %v", err)
	}
	store, err := OpenSQLiteStore(envOr("DB_PATH", "clients.db"))
	if err != nil {
		log.Fatalf("open store: %v", err)
	}
	defer store.Close()
	if err := SeedDemoClients(store); err != nil {
		log.Fatalf("seed clients: %v", err)
	}

	var rt WorkerRuntime
	switch envOr("RUNTIME", "fake") {
	case "docker":
		dockerRT := &DockerRuntime{Image: envOr("WORKER_IMAGE", "mpd-worker:latest")}
		if err := dockerRT.CleanupOrphans(); err != nil {
			log.Fatalf("cleanup orphan workers: %v", err)
		}
		rt = dockerRT
	case "fake":
		rt = &FakeRuntime{}
	default:
		log.Fatalf("unknown RUNTIME %q (want fake|docker)", envOr("RUNTIME", ""))
	}
	manager := NewManager(store, rt, envOr("LIBRARY_PATH", "/music"), maxWorkers)

	mux := http.NewServeMux()
	registerAPI(mux, manager)

	addr := ":" + envOr("PORT", "8080")

	srv := &http.Server{Addr: addr, Handler: mux}
	errCh := make(chan error, 1)
	go func() { errCh <- srv.ListenAndServe() }()

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)
	defer signal.Stop(sigCh)

	select {
	case err := <-errCh:
		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatalf("server: %v", err)
		}
	case sig := <-sigCh:
		log.Printf("received %s, shutting down...", sig)
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := srv.Shutdown(ctx); err != nil {
			log.Printf("server shutdown: %v", err)
		}
		manager.Shutdown()
		log.Printf("workers stopped")
	}
}
