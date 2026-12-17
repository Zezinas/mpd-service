package main

import (
	"database/sql"
	"errors"

	"golang.org/x/crypto/bcrypt"
	_ "modernc.org/sqlite"
)

type Client struct {
	ID           int64
	Username     string
	PasswordHash string
	Role         string // "member" or "admin"
}

type ClientStore interface {
	GetByUsername(username string) (Client, bool, error)
}

func HashPassword(pw string) (string, error) {
	b, err := bcrypt.GenerateFromPassword([]byte(pw), bcrypt.DefaultCost)
	return string(b), err
}

func CheckPassword(hash, pw string) bool {
	return bcrypt.CompareHashAndPassword([]byte(hash), []byte(pw)) == nil
}

// InMemoryStore for tests: takes plaintext demo passwords, hashes them.
type InMemoryStore struct{ clients map[string]Client }

func NewInMemoryStore(users map[string]string) *InMemoryStore {
	m := &InMemoryStore{clients: map[string]Client{}}
	for name, pw := range users {
		h, _ := HashPassword(pw)
		m.clients[name] = Client{Username: name, PasswordHash: h, Role: "member"}
	}
	return m
}

func (s *InMemoryStore) GetByUsername(username string) (Client, bool, error) {
	c, ok := s.clients[username]
	return c, ok, nil
}

// SQLiteStore for real runs.
type SQLiteStore struct{ db *sql.DB }

func OpenSQLiteStore(path string) (*SQLiteStore, error) {
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, err
	}
	if _, err := db.Exec(`CREATE TABLE IF NOT EXISTS clients (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		username TEXT NOT NULL UNIQUE,
		password_hash TEXT NOT NULL,
		role TEXT NOT NULL DEFAULT 'member' CHECK(role IN ('member','admin'))
	)`); err != nil {
		return nil, err
	}
	return &SQLiteStore{db: db}, nil
}

func (s *SQLiteStore) Close() error { return s.db.Close() }

func (s *SQLiteStore) Count() (int, error) {
	var n int
	err := s.db.QueryRow(`SELECT COUNT(*) FROM clients`).Scan(&n)
	return n, err
}

func (s *SQLiteStore) Create(c Client) error {
	_, err := s.db.Exec(`INSERT INTO clients(username, password_hash, role) VALUES(?,?,?)`,
		c.Username, c.PasswordHash, c.Role)
	return err
}

func (s *SQLiteStore) GetByUsername(username string) (Client, bool, error) {
	var c Client
	err := s.db.QueryRow(`SELECT id, username, password_hash, role FROM clients WHERE username=?`, username).
		Scan(&c.ID, &c.Username, &c.PasswordHash, &c.Role)
	if errors.Is(err, sql.ErrNoRows) {
		return Client{}, false, nil
	}
	if err != nil {
		return Client{}, false, err
	}
	return c, true, nil
}

func SeedDemoClients(s *SQLiteStore) error {
	count, err := s.Count()
	if err != nil {
		return err
	}
	if count > 0 {
		return nil
	}
	demos := []struct{ username, password, role string }{
		{"jonas", "pass1", "admin"},
		{"ona", "pass2", "member"},
		{"marius", "pass3", "member"},
		{"petras", "pass4", "member"},
		{"laura", "pass5", "member"},
		{"tomas", "pass6", "member"},
	}
	for _, d := range demos {
		h, err := HashPassword(d.password)
		if err != nil {
			return err
		}
		if err := s.Create(Client{Username: d.username, PasswordHash: h, Role: d.role}); err != nil {
			return err
		}
	}
	return nil
}
