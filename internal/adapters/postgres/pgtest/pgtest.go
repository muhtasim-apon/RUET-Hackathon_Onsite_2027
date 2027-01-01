// Package pgtest gives each test its own empty schema in a real PostgreSQL.
package pgtest

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"net/url"
	"os"
	"testing"

	"github.com/jackc/pgx/v5"

	"goldenhour/internal/adapters/postgres"
)

const defaultURL = "postgres://golden:golden@localhost:5434/golden_test?sslmode=disable"

// DB is a migrated database for one test, with a direct connection for checks.
type DB struct {
	*postgres.Store
	URL  string
	conn *pgx.Conn
}

// New creates the schema and removes it after the test.
func New(t *testing.T) *DB {
	t.Helper()
	base := os.Getenv("TEST_DATABASE_URL")
	if base == "" {
		base = defaultURL
	}
	ctx := context.Background()
	admin, err := pgx.Connect(ctx, base)
	if err != nil {
		t.Fatalf("these tests need PostgreSQL, start it with `docker compose up -d`: %v", err)
	}
	random := make([]byte, 6)
	_, _ = rand.Read(random)
	schema := "test_" + hex.EncodeToString(random)
	if _, err := admin.Exec(ctx, "CREATE SCHEMA "+schema); err != nil {
		t.Fatal(err)
	}
	if _, err := admin.Exec(ctx, "SET search_path TO "+schema); err != nil {
		t.Fatal(err)
	}
	parsed, err := url.Parse(base)
	if err != nil {
		t.Fatal(err)
	}
	query := parsed.Query()
	query.Set("search_path", schema)
	query.Set("pool_max_conns", "6")
	parsed.RawQuery = query.Encode()

	store, err := postgres.Open(ctx, parsed.String())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		store.Close()
		if _, err := admin.Exec(ctx, "DROP SCHEMA "+schema+" CASCADE"); err != nil {
			t.Logf("drop %s: %v", schema, err)
		}
		_ = admin.Close(ctx)
	})
	return &DB{Store: store, URL: parsed.String(), conn: admin}
}

// Int runs a query that returns one number.
func (db *DB) Int(t *testing.T, sql string, args ...any) int {
	t.Helper()
	var n int
	if err := db.conn.QueryRow(context.Background(), sql, args...).Scan(&n); err != nil {
		t.Fatalf("%s: %v", sql, err)
	}
	return n
}

// Exec changes rows directly, to set up a situation.
func (db *DB) Exec(t *testing.T, sql string, args ...any) {
	t.Helper()
	if _, err := db.conn.Exec(context.Background(), sql, args...); err != nil {
		t.Fatalf("%s: %v", sql, err)
	}
}
