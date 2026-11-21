# Team Task API

REST API pentru echipe, proiecte și sarcini, construită cu Go și PostgreSQL.

## Pornire rapidă

Ai nevoie de Docker Compose sau de Go 1.23+ și PostgreSQL 15+.

```powershell
Copy-Item .env.example .env
docker compose up --build
```

API-ul ascultă pe `http://localhost:8080`. Verifică:

```powershell
Invoke-RestMethod http://localhost:8080/healthz
Invoke-RestMethod http://localhost:8080/readyz
```

Pentru a rula local fără containerul API:

```powershell
$env:DATABASE_URL = "postgres://team_task:team_task@localhost:5432/team_task?sslmode=disable"
$env:LISTEN_ADDR = ":8080"
go run ./cmd/api
```

## Structură

- `cmd/api` — punctul de pornire și ciclul de viață al serverului.
- `internal/config` — configurare din variabile de mediu.
- `internal/database` — conexiune și pool PostgreSQL.
- `internal/httpapi` — rutare HTTP și endpoint-uri.
- `migrations` — migrații SQL versionate.
- `docs` — contract OpenAPI și documentația proiectului.

## Configurare

| Variabilă | Obligatorie | Implicit | Scop |
|---|---:|---|---|
| `DATABASE_URL` | Da | — | URL-ul de conectare PostgreSQL |
| `LISTEN_ADDR` | Nu | `:8080` | Adresa HTTP de ascultare |

## Dezvoltare

```powershell
go test ./...
go vet ./...
```

Funcționalitățile și progresul fiecărei etape sunt explicate în [docs/PROJECT.md](docs/PROJECT.md).
