package main

import "errors"

type WorkerSpec struct {
	ClientID    string
	TCPPort     int
	StreamPort  int
	LibraryPath string // mounted read-only
	StateDir    string // per-client, isolated
	Password    string // for per-client mpd.conf
}

type Endpoint struct {
	ID         string
	TCPPort    int
	StreamPort int
	Token      string // session token, set by Manager.Login (not by runtime)
}

type WorkerRuntime interface {
	Start(spec WorkerSpec) (Endpoint, error)
	Stop(id string) error
}

type FakeRuntime struct {
	Started  []WorkerSpec
	Stopped  []string
	FailNext bool
}

func (f *FakeRuntime) Start(spec WorkerSpec) (Endpoint, error) {
	if f.FailNext {
		f.FailNext = false
		return Endpoint{}, errors.New("fake: start failed")
	}
	f.Started = append(f.Started, spec)
	return Endpoint{ID: "worker-" + spec.ClientID, TCPPort: spec.TCPPort, StreamPort: spec.StreamPort}, nil
}

func (f *FakeRuntime) Stop(id string) error {
	f.Stopped = append(f.Stopped, id)
	return nil
}
