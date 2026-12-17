package main

import (
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os"
	"strconv"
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
		rt = &DockerRuntime{Image: envOr("WORKER_IMAGE", "mpd-worker:latest")}
	case "fake":
		rt = &FakeRuntime{}
	default:
		log.Fatalf("unknown RUNTIME %q (want fake|docker)", envOr("RUNTIME", ""))
	}
	manager := NewManager(clients, rt, envOr("LIBRARY_PATH", "/music"), maxWorkers)

	mux := http.NewServeMux()
	registerAPI(mux, manager)

	addr := ":" + envOr("PORT", "8080")
	log.Printf("listening on %s (maxWorkers=%d, library=%s, clients=%d)", addr, maxWorkers, envOr("LIBRARY_PATH", "/music"), len(clients))
	log.Fatal(http.ListenAndServe(addr, mux))
}
