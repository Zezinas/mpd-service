package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"
)

type clientFile struct {
	ID       string `json:"id"`
	Password string `json:"password"`
}

func envOr(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

func loadClients(path string) (map[string]string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var list []clientFile
	if err := json.Unmarshal(data, &list); err != nil {
		return nil, err
	}
	if len(list) == 0 {
		return nil, fmt.Errorf("no clients in %s", path)
	}
	clients := make(map[string]string, len(list))
	for _, c := range list {
		clients[c.ID] = c.Password
	}
	return clients, nil
}

func main() {
	maxWorkers, err := strconv.Atoi(envOr("MAX_WORKERS", "5"))
	if err != nil {
		log.Fatalf("MAX_WORKERS: %v", err)
	}
	clients, err := loadClients(envOr("CLIENTS_FILE", "clients.json"))
	if err != nil {
		log.Fatalf("load clients: %v", err)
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
	manager := NewManager(clients, rt, envOr("LIBRARY_PATH", "/music"), maxWorkers)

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
