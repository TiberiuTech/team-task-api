package httpapi

import (
	"database/sql"
	"encoding/json"
	"net/http"
)

type Server struct {
	db       *sql.DB
	tokenKey []byte
}

func New(db *sql.DB, tokenKey []byte) http.Handler {
	server := &Server{db: db, tokenKey: tokenKey}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", server.health)
	mux.HandleFunc("GET /readyz", server.ready)
	mux.HandleFunc("POST /v1/auth/register", server.register)
	mux.HandleFunc("POST /v1/auth/login", server.login)
	mux.Handle("POST /v1/teams", server.authenticate(http.HandlerFunc(server.createTeam)))
	mux.Handle("GET /v1/teams", server.authenticate(http.HandlerFunc(server.listTeams)))
	mux.Handle("POST /v1/teams/{teamID}/members", server.authenticate(http.HandlerFunc(server.addTeamMember)))
	mux.Handle("GET /v1/teams/{teamID}/projects", server.authenticate(http.HandlerFunc(server.listProjects)))
	mux.Handle("POST /v1/teams/{teamID}/projects", server.authenticate(http.HandlerFunc(server.createProject)))
	mux.Handle("GET /v1/projects/{projectID}/tasks", server.authenticate(http.HandlerFunc(server.listTasks)))
	mux.Handle("POST /v1/projects/{projectID}/tasks", server.authenticate(http.HandlerFunc(server.createTask)))
	mux.Handle("PATCH /v1/tasks/{taskID}", server.authenticate(http.HandlerFunc(server.updateTask)))
	mux.Handle("DELETE /v1/tasks/{taskID}", server.authenticate(http.HandlerFunc(server.deleteTask)))
	return mux
}

func (s *Server) health(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (s *Server) ready(w http.ResponseWriter, r *http.Request) {
	if err := s.db.PingContext(r.Context()); err != nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"status": "unavailable"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ready"})
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}
