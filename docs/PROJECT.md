# Ghidul proiectului

Acest document explică arhitectura și evoluția Team Task API. Se actualizează la
fiecare etapă/commit, astfel încât să poți urmări ce s-a adăugat și cum se leagă
componentele între ele.

## Scop

Team Task API este un serviciu HTTP pentru gestionarea echipelor, proiectelor și
sarcinilor. API-ul folosește Go pentru server și PostgreSQL pentru persistență.
Ținta este o aplicație simplă, modulară și ușor de testat, nu o infrastructură
distribuită.

## Etapa 1 — fundația serviciului

### Ce există acum

- `cmd/api/main.go` pornește serviciul, leagă întreruperea sistemului de
  închiderea controlată a serverului și închide conexiunea la baza de date.
- `internal/config/config.go` citește `DATABASE_URL` și `LISTEN_ADDR`. URL-ul
  bazei de date este obligatoriu; serverul folosește portul 8080 implicit.
- `internal/database/database.go` deschide un pool PostgreSQL prin driverul
  pgx, verifică conexiunea la pornire și configurează limitele pool-ului.
- `internal/httpapi/server.go` definește routerul HTTP și două endpoint-uri:
  - `GET /healthz` verifică dacă procesul HTTP răspunde.
  - `GET /readyz` verifică dacă serviciul poate comunica cu PostgreSQL.
- `docker-compose.yml` pornește PostgreSQL și API-ul, așteptând ca baza de date
  să fie sănătoasă înaintea API-ului.
- `Dockerfile` construiește binarul Go și îl rulează într-un container minimal,
  ca utilizator neprivilegiat.
- `.env.example` oferă un exemplu de configurare locală. Fișierele `.env` sunt
  ignorate de Git.

### Cum circulă o cerere

1. `main` încarcă configurația din mediul procesului.
2. Se conectează la PostgreSQL și verifică disponibilitatea bazei de date.
3. Creează routerul HTTP și pornește serverul.
4. La oprire (Ctrl+C sau SIGTERM), serverul primește până la 10 secunde pentru
   închiderea cererilor în desfășurare.

### Decizii de structură

- Codul aplicației stă în `internal`, ca să nu expună pachete interne ca API
  public al modulului.
- `database/sql` oferă un pool standard; driverul pgx asigură protocolul
  PostgreSQL.
- Endpoint-urile de health și readiness au scopuri diferite: procesul poate fi
  activ chiar dacă baza de date nu este disponibilă.

### Rulare și verificare

Pornește mediul complet cu `docker compose up --build`. Pentru verificarea
compilării și testelor folosește `go test ./...` și `go vet ./...`.

## Etape planificate

- Migrații și modele relaționale pentru utilizatori, echipe, membri, proiecte și
  sarcini.
- Autentificare și autorizare pe roluri.
- Endpoint-uri validate pentru proiecte și sarcini, cu paginare și filtrare.
- Teste unitare și teste de integrare PostgreSQL.
- Contract OpenAPI și exemple de utilizare.
