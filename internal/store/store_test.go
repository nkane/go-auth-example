package store

import (
	"context"
	"errors"
	"os"
	"testing"
	"time"
)

// These tests need a real Postgres. Set TEST_DATABASE_URL to run them; make
// test-db starts one in Docker.
func openTest(t *testing.T) *Postgres {
	t.Helper()
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_URL not set")
	}
	ctx := context.Background()
	p, err := Open(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := p.db.ExecContext(ctx, `TRUNCATE users RESTART IDENTITY`); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { p.Close() })
	return p
}

func TestUpsertAndGet(t *testing.T) {
	p := openTest(t)
	ctx := context.Background()

	first, err := p.Upsert(ctx, User{Provider: "github", ProviderUserID: "1", Login: "old", Email: "a@example.com"})
	if err != nil {
		t.Fatal(err)
	}
	if first.ID == 0 || first.CreatedAt.IsZero() {
		t.Fatalf("insert: got %+v", first)
	}

	time.Sleep(10 * time.Millisecond)
	second, err := p.Upsert(ctx, User{Provider: "github", ProviderUserID: "1", Login: "new", Email: "b@example.com"})
	if err != nil {
		t.Fatal(err)
	}
	if second.ID != first.ID {
		t.Fatalf("same provider user got a new id: %d vs %d", second.ID, first.ID)
	}
	if second.Login != "new" || second.Email != "b@example.com" {
		t.Fatalf("profile not updated: %+v", second)
	}
	if !second.LastLoginAt.After(first.LastLoginAt) || !second.CreatedAt.Equal(first.CreatedAt) {
		t.Fatalf("timestamps: first %+v second %+v", first, second)
	}

	other, err := p.Upsert(ctx, User{Provider: "gitlab", ProviderUserID: "1"})
	if err != nil {
		t.Fatal(err)
	}
	if other.ID == first.ID {
		t.Fatal("different provider shared an id")
	}

	got, err := p.Get(ctx, first.ID)
	if err != nil || got.Login != "new" {
		t.Fatalf("get: %+v, %v", got, err)
	}
	if _, err := p.Get(ctx, 9999); !errors.Is(err, ErrNotFound) {
		t.Fatalf("get missing: err %v, want ErrNotFound", err)
	}
	if err := p.Ping(ctx); err != nil {
		t.Fatal(err)
	}
}

func TestOpenIsIdempotent(t *testing.T) {
	p := openTest(t)
	// Opening again must not fail on the existing table.
	q, err := Open(context.Background(), os.Getenv("TEST_DATABASE_URL"))
	if err != nil {
		t.Fatal(err)
	}
	q.Close()
	_ = p
}
