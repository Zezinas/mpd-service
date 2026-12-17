package main

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestSQLiteClientStore(t *testing.T) {
	store, err := OpenSQLiteStore(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()

	if err := SeedDemoClients(store); err != nil {
		t.Fatal(err)
	}
	c, ok, err := store.GetByUsername("jonas")
	if err != nil || !ok {
		t.Fatalf("get jonas: ok=%v err=%v", ok, err)
	}
	if c.Role != "admin" {
		t.Fatalf("expected admin, got %q", c.Role)
	}
	if !strings.HasPrefix(c.PasswordHash, "$2") {
		t.Fatalf("password not bcrypt-hashed: %q", c.PasswordHash)
	}
	if !CheckPassword(c.PasswordHash, "pass1") || CheckPassword(c.PasswordHash, "wrong") {
		t.Fatal("password check failed")
	}
	if _, ok, _ := store.GetByUsername("nobody"); ok {
		t.Fatal("unknown user found")
	}
	if err := store.Create(Client{Username: "jonas", PasswordHash: c.PasswordHash, Role: "member"}); err == nil {
		t.Fatal("duplicate username should fail")
	}
	if err := SeedDemoClients(store); err != nil {
		t.Fatal(err)
	}
	if n, _ := store.Count(); n != 6 {
		t.Fatalf("expected 6 clients after reseed, got %d", n)
	}
}
