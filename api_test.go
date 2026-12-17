package main

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func newTestAPI(t *testing.T) string {
	t.Helper()
	jonasHash, _ := HashPassword("pass1")
	onaHash, _ := HashPassword("pass2")
	store := &InMemoryStore{clients: map[string]Client{
		"jonas": {Username: "jonas", PasswordHash: jonasHash, Role: "admin"},
		"ona":   {Username: "ona", PasswordHash: onaHash, Role: "member"},
	}}
	m := NewManager(store, &FakeRuntime{}, "/music", 5)
	mux := http.NewServeMux()
	registerAPI(mux, m)
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv.URL
}

func loginToken(t *testing.T, base, user, pw string) string {
	t.Helper()
	resp, err := http.Post(base+"/login", "application/json",
		strings.NewReader(fmt.Sprintf(`{"clientId":%q,"password":%q}`, user, pw)))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var out loginResponse
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusOK || out.Token == "" {
		t.Fatalf("login %s: status=%d token=%q", user, resp.StatusCode, out.Token)
	}
	return out.Token
}

func doReq(t *testing.T, method, url, token, body string) (int, string) {
	t.Helper()
	var rdr io.Reader
	if body != "" {
		rdr = strings.NewReader(body)
	}
	req, err := http.NewRequest(method, url, rdr)
	if err != nil {
		t.Fatal(err)
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, string(b)
}

func TestAPIWorkersAndLogoutRequireToken(t *testing.T) {
	base := newTestAPI(t)
	adminToken := loginToken(t, base, "jonas", "pass1")
	onaToken := loginToken(t, base, "ona", "pass2")

	if code, _ := doReq(t, "GET", base+"/workers", "", ""); code != 401 {
		t.Fatalf("no token: expected 401, got %d", code)
	}
	code, body := doReq(t, "GET", base+"/workers", onaToken, "")
	if code != 200 || !strings.Contains(body, "ona") || strings.Contains(body, "jonas") {
		t.Fatalf("member workers: code=%d body=%s", code, body)
	}
	if code, _ := doReq(t, "POST", base+"/logout", onaToken, `{"clientId":"jonas"}`); code != 403 {
		t.Fatalf("ona logout jonas: expected 403, got %d", code)
	}
	if code, _ := doReq(t, "POST", base+"/logout", onaToken, `{"clientId":"ona"}`); code != 200 {
		t.Fatalf("ona self-logout: expected 200, got %d", code)
	}
	if code, _ := doReq(t, "GET", base+"/workers", onaToken, ""); code != 401 {
		t.Fatalf("revoked token: expected 401, got %d", code)
	}
	if code, _ := doReq(t, "POST", base+"/logout", adminToken, `{"clientId":"jonas"}`); code != 200 {
		t.Fatalf("admin self-logout: expected 200, got %d", code)
	}
}
