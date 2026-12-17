package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
)

type API struct{ manager *Manager }

func registerAPI(mux *http.ServeMux, m *Manager) {
	api := &API{manager: m}
	mux.HandleFunc("POST /login", api.login)
	mux.HandleFunc("POST /logout", api.logout)
	mux.HandleFunc("GET /workers", api.workers)
}

type loginRequest struct {
	ClientID string `json:"clientId"`
	Password string `json:"password"`
}

type logoutRequest struct {
	ClientID string `json:"clientId"`
}

type loginResponse struct {
	ClientID    string `json:"clientId"`
	WorkerID    string `json:"workerId"`
	TCPPort     int    `json:"tcpPort"`
	StreamURL   string `json:"streamUrl"`
	MPDPassword string `json:"mpdPassword"`
	Status      string `json:"status"`
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}

func (a *API) login(w http.ResponseWriter, r *http.Request) {
	var req loginRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON")
		return
	}
	ep, err := a.manager.Login(req.ClientID, req.Password)
	switch {
	case errors.Is(err, ErrBadCredentials):
		writeError(w, http.StatusUnauthorized, "invalid credentials")
		return
	case errors.Is(err, ErrQuotaExceeded):
		writeError(w, http.StatusConflict, "no free worker slots")
		return
	case err != nil:
		writeError(w, http.StatusInternalServerError, "failed to start worker")
		return
	}
	host, _, splitErr := net.SplitHostPort(r.Host)
	if splitErr != nil {
		host = r.Host
	}
	writeJSON(w, http.StatusOK, loginResponse{
		ClientID: req.ClientID, WorkerID: ep.ID,
		TCPPort: ep.TCPPort, StreamURL: fmt.Sprintf("http://%s:%d/", host, ep.StreamPort),
		MPDPassword: req.Password,
		Status:      "running",
	})
}

func (a *API) logout(w http.ResponseWriter, r *http.Request) {
	var req logoutRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON")
		return
	}
	a.manager.Logout(req.ClientID)
	writeJSON(w, http.StatusOK, map[string]string{"status": "logged out", "clientId": req.ClientID})
}

func (a *API) workers(w http.ResponseWriter, r *http.Request) {
	type workerInfo struct {
		ClientID   string `json:"clientId"`
		WorkerID   string `json:"workerId"`
		TCPPort    int    `json:"tcpPort"`
		StreamPort int    `json:"streamPort"`
	}
	infos := make([]workerInfo, 0)
	for _, aw := range a.manager.ActiveWorkers() {
		infos = append(infos, workerInfo{aw.ClientID, aw.Endpoint.ID, aw.Endpoint.TCPPort, aw.Endpoint.StreamPort})
	}
	writeJSON(w, http.StatusOK, map[string]any{"workers": infos})
}
