// Package store persists users in Postgres.
package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"
)

// ErrNotFound is returned when no user matches.
var ErrNotFound = errors.New("user not found")

type User struct {
	ID             int64     `json:"id"`
	Provider       string    `json:"provider"`
	ProviderUserID string    `json:"provider_user_id"`
	Login          string    `json:"login"`
	Name           string    `json:"name"`
	Email          string    `json:"email"`
	AvatarURL      string    `json:"avatar_url"`
	CreatedAt      time.Time `json:"created_at"`
	LastLoginAt    time.Time `json:"last_login_at"`
}

// Users is what the HTTP layer needs. Postgres implements it; tests use a
// map.
type Users interface {
	Upsert(ctx context.Context, u User) (User, error)
	Get(ctx context.Context, id int64) (User, error)
	Ping(ctx context.Context) error
}

type Postgres struct {
	db *sql.DB
}

const schema = `
CREATE TABLE IF NOT EXISTS users (
    id               BIGSERIAL PRIMARY KEY,
    provider         TEXT        NOT NULL,
    provider_user_id TEXT        NOT NULL,
    login            TEXT        NOT NULL DEFAULT '',
    name             TEXT        NOT NULL DEFAULT '',
    email            TEXT        NOT NULL DEFAULT '',
    avatar_url       TEXT        NOT NULL DEFAULT '',
    created_at       TIMESTAMPTZ NOT NULL DEFAULT now(),
    last_login_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (provider, provider_user_id)
)`

// Open connects to Postgres and creates the users table if needed.
func Open(ctx context.Context, url string) (*Postgres, error) {
	db, err := sql.Open("pgx", url)
	if err != nil {
		return nil, fmt.Errorf("open database: %w", err)
	}
	if err := db.PingContext(ctx); err != nil {
		db.Close()
		return nil, fmt.Errorf("connect to database: %w", err)
	}
	if _, err := db.ExecContext(ctx, schema); err != nil {
		db.Close()
		return nil, fmt.Errorf("create schema: %w", err)
	}
	return &Postgres{db: db}, nil
}

func (p *Postgres) Close() error { return p.db.Close() }

func (p *Postgres) Ping(ctx context.Context) error { return p.db.PingContext(ctx) }

const columns = `id, provider, provider_user_id, login, name, email, avatar_url, created_at, last_login_at`

// Upsert inserts the user, or updates the profile fields and last login time
// of the user with the same provider and provider user ID.
func (p *Postgres) Upsert(ctx context.Context, u User) (User, error) {
	row := p.db.QueryRowContext(ctx, `
INSERT INTO users (provider, provider_user_id, login, name, email, avatar_url)
VALUES ($1, $2, $3, $4, $5, $6)
ON CONFLICT (provider, provider_user_id) DO UPDATE SET
    login = EXCLUDED.login,
    name = EXCLUDED.name,
    email = EXCLUDED.email,
    avatar_url = EXCLUDED.avatar_url,
    last_login_at = now()
RETURNING `+columns,
		u.Provider, u.ProviderUserID, u.Login, u.Name, u.Email, u.AvatarURL)
	return scan(row)
}

func (p *Postgres) Get(ctx context.Context, id int64) (User, error) {
	return scan(p.db.QueryRowContext(ctx, `SELECT `+columns+` FROM users WHERE id = $1`, id))
}

func scan(row *sql.Row) (User, error) {
	var u User
	err := row.Scan(&u.ID, &u.Provider, &u.ProviderUserID, &u.Login, &u.Name, &u.Email, &u.AvatarURL, &u.CreatedAt, &u.LastLoginAt)
	if errors.Is(err, sql.ErrNoRows) {
		return User{}, ErrNotFound
	}
	if err != nil {
		return User{}, fmt.Errorf("scan user: %w", err)
	}
	return u, nil
}
