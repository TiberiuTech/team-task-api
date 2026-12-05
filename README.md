# Team Task API

A REST API for managing teams, projects, and tasks, built with Go and PostgreSQL.

## Quick start

You need Docker Compose, or Go 1.23+ and PostgreSQL 15+.

```powershell
Copy-Item .env.example .env
```

Replace the example `JWT_SECRET` in `.env` with a random secret of at least 32
characters. Do not use the example secret in production.

```powershell
docker compose up --build
```

The API listens on `http://localhost:8080`. Check its health and readiness:

```powershell
Invoke-RestMethod http://localhost:8080/healthz
Invoke-RestMethod http://localhost:8080/readyz
```

To run the API locally without its container, start PostgreSQL first:

```powershell
docker compose up -d db
$env:DATABASE_URL = "postgres://team_task:team_task@localhost:5432/team_task?sslmode=disable"
$env:LISTEN_ADDR = ":8080"
$env:JWT_SECRET = "replace-with-a-random-secret-of-at-least-32-characters"
go run ./cmd/api
```

## Project structure

- `cmd/api` — application entry point and server lifecycle.
- `internal/config` — configuration loaded from environment variables.
- `internal/database` — PostgreSQL connection pool and migration runner.
- `internal/database/migrations` — versioned SQL migrations.
- `internal/httpapi` — HTTP routing, middleware, validation, and handlers.
- `internal/auth` — JWT token creation and validation.
- `internal/id` — UUID generation and validation.
- `docs` — OpenAPI contract and project documentation.

## Configuration

| Variable | Required | Default | Description |
|---|---:|---|---|
| `DATABASE_URL` | Yes | — | PostgreSQL connection URL |
| `LISTEN_ADDR` | No | `:8080` | HTTP listen address |
| `JWT_SECRET` | Yes | — | HMAC key for tokens; must be at least 32 characters |

## API

Data endpoints require `Authorization: Bearer <token>`. Registration and login
return a JWT that is valid for 24 hours.

- `POST /v1/auth/register`, `POST /v1/auth/login`
- `GET|POST /v1/teams`, `POST /v1/teams/{teamID}/members`
- `GET|POST /v1/teams/{teamID}/projects`
- `GET|POST /v1/projects/{projectID}/tasks`
- `PATCH|DELETE /v1/tasks/{taskID}`

List endpoints accept `limit` (default 20, maximum 100) and `offset`. Tasks can
be filtered by `status` (`todo`, `in_progress`, `done`) and `assigned_to`. Team
roles are `owner`, `admin`, and `member`; only owners and admins can create
projects or delete tasks. See the [OpenAPI specification](docs/openapi.yaml)
for the complete API contract.

## Development and tests

```powershell
go test ./...
go vet ./...
```

PostgreSQL integration tests require a test database and are skipped when
`TEST_DATABASE_URL` is not set:

```powershell
$env:TEST_DATABASE_URL = "postgres://team_task:team_task@localhost:5432/team_task?sslmode=disable"
go test ./internal/httpapi -run TestTeamTaskWorkflow -v
```

For the architecture and implementation walkthrough, see
[docs/PROJECT.md](docs/PROJECT.md).
