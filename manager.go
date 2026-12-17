package main

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"sort"
	"sync"
)

var (
	ErrBadCredentials = errors.New("invalid credentials")
	ErrQuotaExceeded  = errors.New("no free worker slots")
)

type session struct {
	username string
	role     string
}

type Manager struct {
	mu          sync.Mutex
	store       ClientStore
	sessions    map[string]session // token -> identity
	runtime     WorkerRuntime
	libraryPath string
	maxWorkers  int
	active      map[string]Endpoint // clientID -> endpoint
}

func NewManager(store ClientStore, rt WorkerRuntime, libraryPath string, maxWorkers int) *Manager {
	return &Manager{store: store, sessions: map[string]session{}, runtime: rt, libraryPath: libraryPath, maxWorkers: maxWorkers, active: map[string]Endpoint{}}
}

func (m *Manager) Login(clientID, password string) (Endpoint, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	client, ok, err := m.store.GetByUsername(clientID)
	if err != nil {
		return Endpoint{}, fmt.Errorf("lookup client: %w", err)
	}
	if !ok || !CheckPassword(client.PasswordHash, password) {
		return Endpoint{}, ErrBadCredentials
	}
	if ep, ok := m.active[clientID]; ok {
		return ep, nil
	}
	if len(m.active) >= m.maxWorkers {
		return Endpoint{}, ErrQuotaExceeded
	}
	tcpPort, streamPort := m.freePorts()
	token, err := newToken()
	if err != nil {
		return Endpoint{}, err
	}
	ep, err := m.runtime.Start(WorkerSpec{
		ClientID: clientID, TCPPort: tcpPort, StreamPort: streamPort,
		LibraryPath: m.libraryPath, StateDir: "data/" + clientID, Password: password,
	})
	if err != nil {
		return Endpoint{}, err // rollback: nothing recorded in active, ports stay free
	}
	m.sessions[token] = session{username: client.Username, role: client.Role}
	ep.Token = token
	m.active[clientID] = ep
	return ep, nil
}

func (m *Manager) Logout(clientID string) {
	m.mu.Lock()
	defer m.mu.Unlock()

	if ep, ok := m.active[clientID]; ok {
		_ = m.runtime.Stop(ep.ID)
		delete(m.active, clientID)
	}
	for token, s := range m.sessions {
		if s.username == clientID {
			delete(m.sessions, token)
		}
	}
}

func (m *Manager) freePorts() (int, int) {
	usedTCP := map[int]bool{}
	usedStream := map[int]bool{}
	for _, ep := range m.active {
		usedTCP[ep.TCPPort] = true
		usedStream[ep.StreamPort] = true
	}
	for i := 0; ; i++ {
		tcp, stream := 6601+i, 8001+i
		if !usedTCP[tcp] && !usedStream[stream] {
			return tcp, stream
		}
	}
}

type ActiveWorker struct {
	ClientID string
	Endpoint Endpoint
}

func (m *Manager) ActiveWorkers() []ActiveWorker {
	m.mu.Lock()
	defer m.mu.Unlock()

	out := make([]ActiveWorker, 0, len(m.active))
	for id, ep := range m.active {
		out = append(out, ActiveWorker{ClientID: id, Endpoint: ep})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ClientID < out[j].ClientID })
	return out
}

func newToken() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

func (m *Manager) Authenticate(token string) (string, string, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	s, ok := m.sessions[token]
	return s.username, s.role, ok
}

func (m *Manager) Shutdown() {
	m.mu.Lock()
	workers := make([]ActiveWorker, 0, len(m.active))
	for id, ep := range m.active {
		workers = append(workers, ActiveWorker{ClientID: id, Endpoint: ep})
	}
	m.active = map[string]Endpoint{}
	m.mu.Unlock()

	for _, aw := range workers {
		_ = m.runtime.Stop(aw.Endpoint.ID)
	}
}
