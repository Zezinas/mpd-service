package main

import "testing"

func newTestManager() (*Manager, *FakeRuntime) {
	fake := &FakeRuntime{}
	m := NewManager(NewInMemoryStore(map[string]string{"jonas": "pass1"}), fake, "/music", 5)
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

func TestLoginQuotaExceeded(t *testing.T) {
	fake := &FakeRuntime{}
	clients := map[string]string{
		"c1": "pass", "c2": "pass", "c3": "pass",
		"c4": "pass", "c5": "pass", "c6": "pass",
	}
	m := NewManager(NewInMemoryStore(clients), fake, "/music", 5)

	for _, id := range []string{"c1", "c2", "c3", "c4", "c5"} {
		if _, err := m.Login(id, "pass"); err != nil {
			t.Fatalf("%s: unexpected error: %v", id, err)
		}
	}
	if _, err := m.Login("c6", "pass"); err != ErrQuotaExceeded {
		t.Fatalf("expected ErrQuotaExceeded, got %v", err)
	}
	if len(fake.Started) != 5 {
		t.Fatalf("expected 5 workers started, got %d", len(fake.Started))
	}
}

func TestLoginBadCredentials(t *testing.T) {
	m, fake := newTestManager()

	if _, err := m.Login("jonas", "wrong"); err != ErrBadCredentials {
		t.Fatalf("wrong password: expected ErrBadCredentials, got %v", err)
	}
	if _, err := m.Login("nobody", "pass1"); err != ErrBadCredentials {
		t.Fatalf("unknown client: expected ErrBadCredentials, got %v", err)
	}
	if len(fake.Started) != 0 {
		t.Fatalf("expected 0 workers started, got %d", len(fake.Started))
	}
}

func TestLoginStartFailureRollsBack(t *testing.T) {
	m, fake := newTestManager()
	fake.FailNext = true

	if _, err := m.Login("jonas", "pass1"); err == nil {
		t.Fatal("expected start error, got nil")
	}
	if len(fake.Started) != 0 {
		t.Fatalf("expected 0 workers after failure, got %d", len(fake.Started))
	}

	// Slot and ports were freed: immediate retry succeeds on 6601/8001
	ep, err := m.Login("jonas", "pass1")
	if err != nil {
		t.Fatalf("retry after failure: %v", err)
	}
	if ep.TCPPort != 6601 || ep.StreamPort != 8001 {
		t.Fatalf("expected ports 6601/8001 after rollback, got %d/%d", ep.TCPPort, ep.StreamPort)
	}
	if len(fake.Started) != 1 {
		t.Fatalf("expected 1 worker after retry, got %d", len(fake.Started))
	}
}

func TestLogoutFreesSlotAndPort(t *testing.T) {
	fake := &FakeRuntime{}
	clients := map[string]string{
		"c1": "pass", "c2": "pass", "c3": "pass",
		"c4": "pass", "c5": "pass", "c6": "pass",
	}
	m := NewManager(NewInMemoryStore(clients), fake, "/music", 5)

	for _, id := range []string{"c1", "c2", "c3", "c4", "c5"} {
		if _, err := m.Login(id, "pass"); err != nil {
			t.Fatalf("%s: unexpected error: %v", id, err)
		}
	}

	m.Logout("c1")
	if len(fake.Stopped) != 1 || fake.Stopped[0] != "worker-c1" {
		t.Fatalf("expected Stopped=[worker-c1], got %v", fake.Stopped)
	}

	// c6 was rejected before (quota full), now takes c1's freed slot/port
	ep, err := m.Login("c6", "pass")
	if err != nil {
		t.Fatalf("c6 after logout: %v", err)
	}
	if ep.TCPPort != 6601 || ep.StreamPort != 8001 {
		t.Fatalf("expected reused ports 6601/8001, got %d/%d", ep.TCPPort, ep.StreamPort)
	}
	if len(fake.Started) != 6 {
		t.Fatalf("expected 6 starts total, got %d", len(fake.Started))
	}
}

func TestClientIsolation(t *testing.T) {
	fake := &FakeRuntime{}
	m := NewManager(NewInMemoryStore(map[string]string{
		"jonas": "pass1",
		"ona":   "pass2",
	}), fake, "/music", 5)

	jonasEP, err := m.Login("jonas", "pass1")
	if err != nil {
		t.Fatalf("jonas login: %v", err)
	}
	onaEP, err := m.Login("ona", "pass2")
	if err != nil {
		t.Fatalf("ona login: %v", err)
	}
	if jonasEP == onaEP {
		t.Fatal("jonas and ona got the same endpoint")
	}

	m.Logout("jonas")
	if len(fake.Stopped) != 1 || fake.Stopped[0] != jonasEP.ID {
		t.Fatalf("expected only jonas stopped (%q), got %v", jonasEP.ID, fake.Stopped)
	}

	// Ona unaffected: re-login returns her same endpoint, starts nothing new
	startedBefore := len(fake.Started)
	onaAgain, err := m.Login("ona", "pass2")
	if err != nil {
		t.Fatalf("ona re-login: %v", err)
	}
	if onaAgain != onaEP || len(fake.Started) != startedBefore {
		t.Fatalf("ona affected by jonas logout: ep=%v started=%d", onaAgain, len(fake.Started))
	}

	workers := m.ActiveWorkers()
	if len(workers) != 1 || workers[0].ClientID != "ona" {
		t.Fatalf("expected only ona active, got %v", workers)
	}
}

func TestShutdownStopsAllWorkers(t *testing.T) {
	fake := &FakeRuntime{}
	m := NewManager(NewInMemoryStore(map[string]string{"jonas": "pass1", "ona": "pass2"}), fake, "/music", 5)
	if _, err := m.Login("jonas", "pass1"); err != nil {
		t.Fatal(err)
	}
	if _, err := m.Login("ona", "pass2"); err != nil {
		t.Fatal(err)
	}

	m.Shutdown()

	if len(fake.Stopped) != 2 {
		t.Fatalf("expected 2 workers stopped, got %v", fake.Stopped)
	}
	if len(m.ActiveWorkers()) != 0 {
		t.Fatalf("expected no active workers, got %v", m.ActiveWorkers())
	}
}

func TestLoginIssuesUsableToken(t *testing.T) {
	m, _ := newTestManager()

	ep, err := m.Login("jonas", "pass1")
	if err != nil {
		t.Fatal(err)
	}
	if len(ep.Token) != 64 {
		t.Fatalf("expected 64-char token, got %q", ep.Token)
	}
	if user, role, ok := m.Authenticate(ep.Token); !ok || user != "jonas" || role != "member" {
		t.Fatalf("authenticate: user=%q role=%q ok=%v", user, role, ok)
	}
	if _, _, ok := m.Authenticate("bogus"); ok {
		t.Fatal("bogus token accepted")
	}

	m.Logout("jonas")
	if _, _, ok := m.Authenticate(ep.Token); ok {
		t.Fatal("token still valid after logout")
	}
}
