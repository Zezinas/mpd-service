package main

import (
	"strings"
	"testing"
)

func TestPasswordFragment(t *testing.T) {
	frag := passwordFragment(WorkerSpec{ClientID: "jonas", Password: "pass1"})
	want := "password \"pass1@read,add,control,admin\"\n"
	if frag != want {
		t.Fatalf("got %q, want %q", frag, want)
	}
	if strings.Contains(passwordFragment(WorkerSpec{ClientID: "ona", Password: "pass2"}), "pass1") {
		t.Error("ona fragment leaks jonas password")
	}
}

func TestMountSourcesHostPaths(t *testing.T) {
	r := &DockerRuntime{HostLibraryPath: "/host/music", HostDataDir: "/host/data"}
	lib, state, conf := r.mountSources(WorkerSpec{ClientID: "jonas"}, "/app/music", "/app/data/jonas")
	if lib != "/host/music" || state != "/host/data/jonas" || conf != "/host/data/jonas/mpd-password.conf" {
		t.Fatalf("got lib=%q state=%q conf=%q", lib, state, conf)
	}
	plain := &DockerRuntime{}
	lib, state, conf = plain.mountSources(WorkerSpec{ClientID: "ona"}, "/app/music", "/app/data/ona")
	if lib != "/app/music" || state != "/app/data/ona" || conf != "/app/data/ona/mpd-password.conf" {
		t.Fatalf("defaults: lib=%q state=%q conf=%q", lib, state, conf)
	}
}
