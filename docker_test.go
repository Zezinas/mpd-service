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
