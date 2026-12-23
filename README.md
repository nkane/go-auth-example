# go-auth-example

[![ci](https://github.com/nkane/go-auth-example/actions/workflows/ci.yml/badge.svg)](https://github.com/nkane/go-auth-example/actions/workflows/ci.yml)

A small, complete example of "Sign in with GitHub" in Go: OAuth login with [goth](https://github.com/markbates/goth), users stored in Postgres, a signed session cookie, and a React client.

## What it does

1. The client links to `/auth/github`. The server redirects to GitHub with a random `state` value, kept in a short-lived signed cookie.
2. GitHub sends the browser back to `/auth/github/callback`. The server checks `state`, exchanges the code for the user's profile, and upserts the user in Postgres.
3. The server sets a `session` cookie holding only the user's ID, then redirects to the client.
4. The client calls `/api/me` to show who's signed in, and `POST /logout` to sign out.

## Security choices

- **Session cookies are signed, HttpOnly and SameSite=Lax**, and marked Secure when `BASE_URL` is https. JavaScript can't read them, and a tampered cookie is rejected.
- **No token is logged or stored.** The app only needs the profile at login, so GitHub's access token is dropped after the callback.
- **The signing key comes from the environment.** The server won't start if `SESSION_SECRET` is missing or shorter than 32 bytes.
- **Logout is POST-only.** With SameSite=Lax cookies, another site can't sign a user out with a link or image.
- **Failed logins don't leak detail.** A forged `state`, a bad code or a provider error is logged on the server, and the browser just gets `?error=login_failed`.

## API

| Route | Description |
|---|---|
| `GET /auth/{provider}` | Start login (`github`). Unknown providers return 404. |
| `GET /auth/{provider}/callback` | OAuth callback. Redirects to `CLIENT_URL`. |
| `GET /api/me` | The signed-in user as JSON, or 401 |
| `POST /logout` | Clear the session. Returns 204. |
| `GET /health` | 200 when the database answers, 503 when it doesn't |

## Running it locally

Requirements: Go 1.24+, Node 20+, Docker.

1. **Create a GitHub OAuth app** at [github.com/settings/developers](https://github.com/settings/developers) → *OAuth Apps* → *New OAuth App*:
   - Homepage URL: `http://localhost:5173`
   - Authorization callback URL: `http://localhost:3000/auth/github/callback`
2. **Configure:**
   ```sh
   cp .env.example .env
   # set GITHUB_CLIENT_ID and GITHUB_CLIENT_SECRET from the app
   # set SESSION_SECRET to the output of: openssl rand -hex 32
   ```
3. **Start everything**, each in its own terminal:
   ```sh
   make db-up        # Postgres in Docker
   make run          # API on :3000
   make dev-client   # React client on :5173
   ```
4. Open [localhost:5173](http://localhost:5173) and sign in.

In development the Vite server proxies `/api`, `/auth`, `/logout` and `/health` to the API, so the client and API share an origin and no CORS setup is needed.

## Configuration

| Variable | Default | |
|---|---|---|
| `PORT` | `3000` | API port |
| `BASE_URL` | `http://localhost:3000` | Public URL of the API; used for the OAuth callback |
| `CLIENT_URL` | `http://localhost:5173` | Where to send the browser after login |
| `DATABASE_URL` | required | Postgres connection string |
| `SESSION_SECRET` | required | At least 32 bytes; signs cookies |
| `GITHUB_CLIENT_ID`, `GITHUB_CLIENT_SECRET` | required | From your GitHub OAuth app |

## Tests

```sh
make test      # unit tests, no database needed
make test-db   # also runs the Postgres store tests (starts Postgres in Docker)
make lint
```

The server tests run the whole login flow against a fake OAuth provider. They cover a successful login, repeat logins updating the same user, logout, forged `state`, bad codes, unknown providers, tampered cookies and the health check.

## Layout

```
cmd/api            entry point: config, database, graceful shutdown
internal/config    environment and .env loading
internal/auth      goth provider setup and cookie stores
internal/server    routes and handlers
internal/store     Postgres user store
client/            React + Vite client
```
