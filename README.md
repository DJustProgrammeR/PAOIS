# ISS Flight Metrics

A small Go service that collects ISS telemetry from Where The ISS At, stores it in MySQL, and serves an authenticated dashboard with configurable time-range charts.

## Run with Docker Compose

1. Copy `.env.example` to `.env`.
2. Set strong, unique values for `MYSQL_PASSWORD`, `MYSQL_ROOT_PASSWORD`, `DATA_ENCRYPTION_KEY`, and `SESSION_KEY`. The encryption and session keys must each be at least 32 characters. Keep `.env` private and back up the encryption key separately; encrypted measurements cannot be read without it.
3. Set `DOMAIN` to `localhost` for local use, or to a public DNS name pointing at this server for public HTTPS.
4. Start the services:

```sh
docker compose up --build -d
```

Open [https://localhost](https://localhost). For local use, Caddy creates a local certificate authority; trust Caddy's local root certificate in your browser/operating system to remove the browser warning. A public domain gets an automatically managed public HTTPS certificate when DNS and ports 80/443 are configured.

The MySQL port is not published to the host. The Go service connects on the private Compose network with the configured application database account. The database volume is persistent.

## Configuration

| Variable | Default | Purpose |
| --- | --- | --- |
| `DOMAIN` | `localhost` | Caddy site name |
| `MYSQL_PASSWORD` | required | MySQL application account password |
| `MYSQL_ROOT_PASSWORD` | required | MySQL root password |
| `DATA_ENCRYPTION_KEY` | required | Key material for AES-256-GCM measurement encryption |
| `SESSION_KEY` | required | HMAC key for signed session cookies |
| `COLLECT_INTERVAL` | `2s` | Background collection interval; keep at least one second to respect the upstream rate limit |
| `ISS_API_URL` | upstream ISS endpoint | Override the telemetry endpoint |

The app reads the corresponding database and key settings from its environment. Sessions are HTTP-only, SameSite strict, signed, and expire after 24 hours. Passwords use PBKDF2-HMAC-SHA256 with a per-user random salt.

## Data and API

- `GET /api/measurements?from=<RFC3339>&to=<RFC3339>` returns measurements for an authenticated session. The default range is the last 24 hours; requests can span up to 366 days.
- `GET /api/me` returns the signed-in account name.
- `POST /api/register` and `POST /api/login` accept JSON: `{"name":"...","password":"..."}`.
- `POST /api/logout` ends the current session.

Measurement values (both raw and processed) are encrypted individually with AES-GCM before they reach MySQL. Timestamp values remain unencrypted for time-range indexing. When the upstream response omits a measurement, the collector estimates that field from the latest 20 stored processed values and stores a null raw value alongside the encrypted estimate. The API timestamp and a plausible-value check are required for a record to be accepted.

The schema is in `migrations/001_initial.sql`; the app also creates these tables on startup for convenience.

## Local Go development

Install Go 1.23 or later and MySQL 8.4. Create a database and application account, apply the migration, then export `DATABASE_DSN`, `DATA_ENCRYPTION_KEY`, and `SESSION_KEY` before running:

```sh
go mod download
go run .
```

Use `DATABASE_DSN=user:password@tcp(127.0.0.1:3306)/iss?parseTime=true`. The default app address is `:8080`; for local development set `COOKIE_SECURE=false` and visit `http://localhost:8080`.
