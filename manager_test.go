package main

import "testing"

func newTestManager() (*Manager, *FakeRuntime) {
	fake := &FakeRuntime{}
	m := NewManager(map[string]string{"jonas": "pass1"}, fake, "/music", 5)
	return m, fake
}

func TestLoginStartsWorker(t *testing.T) {
	m, fake := newTestManager()

	ep, err := m.Login("jonas", "pass1")
	if err != nil {
		t.Fatalf("Login returned error: %v", err)
	}
	if len(fake.Started) != 1 {
		t.Fatalf("expected 1 worker started, got %d", len(fake.Started))
	}
	if ep.TCPPort != 6601 || ep.StreamPort != 8001 {
		t.Fatalf("expected ports 6601/8001, got %d/%d", ep.TCPPort, ep.StreamPort)
	}
	if fake.Started[0].LibraryPath != "/music" {
		t.Fatalf("expected library /music, got %q", fake.Started[0].LibraryPath)
	}
}

func TestLoginTwiceReturnsSameWorker(t *testing.T) {
	m, fake := newTestManager()

	ep1, err := m.Login("jonas", "pass1")
	if err != nil {
		t.Fatalf("first Login error: %v", err)
	}
	ep2, err := m.Login("jonas", "pass1")
	if err != nil {
		t.Fatalf("second Login error: %v", err)
	}
	if ep2 != ep1 {
		t.Fatalf("expected same endpoint %v, got %v", ep1, ep2)
	}
	if len(fake.Started) != 1 {
		t.Fatalf("expected 1 worker started, got %d", len(fake.Started))
	}
}
