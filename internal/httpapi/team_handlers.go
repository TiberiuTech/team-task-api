package httpapi

import (
	"database/sql"
	"errors"
	"log"
	"net/http"
	"net/mail"
	"strings"
	"time"

	"github.com/TiberiuTech/team-task-api/internal/id"
)

type teamResponse struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	Role      string    `json:"role"`
	CreatedAt time.Time `json:"created_at"`
}

type teamListResponse struct {
	Items      []teamResponse `json:"items"`
	Pagination pagination     `json:"pagination"`
}

func (s *Server) listTeams(w http.ResponseWriter, r *http.Request) {
	page, err := parsePagination(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "validation_error", err.Error())
		return
	}
	userID := currentUserID(r)
	if err := s.db.QueryRowContext(r.Context(),
		"SELECT count(*) FROM team_members WHERE user_id = $1", userID,
	).Scan(&page.Total); err != nil {
		log.Printf("count teams: %v", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "Could not list teams")
		return
	}
	rows, err := s.db.QueryContext(r.Context(), `
		SELECT t.id, t.name, tm.role, t.created_at
		FROM teams t JOIN team_members tm ON tm.team_id = t.id
		WHERE tm.user_id = $1
		ORDER BY tm.added_at DESC, t.id
		LIMIT $2 OFFSET $3`, userID, page.Limit, page.Offset)
	if err != nil {
		log.Printf("query teams: %v", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "Could not list teams")
		return
	}
	defer rows.Close()
	items := make([]teamResponse, 0)
	for rows.Next() {
		var team teamResponse
		if err := rows.Scan(&team.ID, &team.Name, &team.Role, &team.CreatedAt); err != nil {
			log.Printf("scan team: %v", err)
			writeError(w, http.StatusInternalServerError, "internal_error", "Could not list teams")
			return
		}
		items = append(items, team)
	}
	if err := rows.Err(); err != nil {
		log.Printf("iterate teams: %v", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "Could not list teams")
		return
	}
	writeJSON(w, http.StatusOK, teamListResponse{Items: items, Pagination: page})
}

func (s *Server) createTeam(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Name string `json:"name"`
	}
	if err := decodeJSON(w, r, &input); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_json", "Request body must be valid JSON with only supported fields")
		return
	}
	input.Name = strings.TrimSpace(input.Name)
	if !withinLength(input.Name, 2, 100) {
		writeError(w, http.StatusBadRequest, "validation_error", "name must be between 2 and 100 characters")
		return
	}
	teamID, err := id.New()
	if err != nil {
		log.Printf("generate team id: %v", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "Could not create team")
		return
	}
	tx, err := s.db.BeginTx(r.Context(), nil)
	if err != nil {
		log.Printf("begin create team: %v", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "Could not create team")
		return
	}
	defer tx.Rollback()

	var team teamResponse
	if err := tx.QueryRowContext(r.Context(), `
		INSERT INTO teams (id, name, created_by)
		VALUES ($1, $2, $3)
		RETURNING id, name, created_at`, teamID, input.Name, currentUserID(r),
	).Scan(&team.ID, &team.Name, &team.CreatedAt); err != nil {
		log.Printf("insert team: %v", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "Could not create team")
		return
	}
	if _, err := tx.ExecContext(r.Context(), `
		INSERT INTO team_members (team_id, user_id, role) VALUES ($1, $2, 'owner')`,
		teamID, currentUserID(r)); err != nil {
		log.Printf("add team owner: %v", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "Could not create team")
		return
	}
	if err := tx.Commit(); err != nil {
		log.Printf("commit team creation: %v", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "Could not create team")
		return
	}
	team.Role = "owner"
	writeJSON(w, http.StatusCreated, team)
}

func (s *Server) addTeamMember(w http.ResponseWriter, r *http.Request) {
	teamID := r.PathValue("teamID")
	if !id.Valid(teamID) {
		writeError(w, http.StatusBadRequest, "validation_error", "teamID must be a UUID")
		return
	}
	role, err := s.teamRole(r, teamID, currentUserID(r))
	if err != nil {
		s.writeAccessError(w, err)
		return
	}
	var input struct {
		Email string `json:"email"`
		Role  string `json:"role"`
	}
	if err := decodeJSON(w, r, &input); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_json", "Request body must be valid JSON with only supported fields")
		return
	}
	input.Email = strings.ToLower(strings.TrimSpace(input.Email))
	address, emailErr := mail.ParseAddress(input.Email)
	if emailErr != nil || address.Address != input.Email || len(input.Email) > 254 {
		writeError(w, http.StatusBadRequest, "validation_error", "email must be a valid email address")
		return
	}
	if input.Role != "member" && input.Role != "admin" {
		writeError(w, http.StatusBadRequest, "validation_error", "email is required and role must be member or admin")
		return
	}
	if role != "owner" && input.Role != "member" {
		writeError(w, http.StatusForbidden, "forbidden", "Only a team owner can add administrators")
		return
	}
	var userID string
	err = s.db.QueryRowContext(r.Context(), "SELECT id FROM users WHERE lower(email) = $1", input.Email).Scan(&userID)
	if errors.Is(err, sql.ErrNoRows) {
		writeError(w, http.StatusNotFound, "user_not_found", "No account exists for this email")
		return
	}
	if err != nil {
		log.Printf("find team member: %v", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "Could not add team member")
		return
	}
	_, err = s.db.ExecContext(r.Context(), `
		INSERT INTO team_members (team_id, user_id, role) VALUES ($1, $2, $3)`,
		teamID, userID, input.Role)
	if isUniqueViolation(err) {
		writeError(w, http.StatusConflict, "already_a_member", "This user is already a team member")
		return
	}
	if err != nil {
		log.Printf("insert team member: %v", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "Could not add team member")
		return
	}
	writeJSON(w, http.StatusCreated, map[string]string{"user_id": userID, "role": input.Role})
}

func (s *Server) teamRole(r *http.Request, teamID, userID string) (string, error) {
	var role string
	err := s.db.QueryRowContext(r.Context(), `
		SELECT role FROM team_members WHERE team_id = $1 AND user_id = $2`,
		teamID, userID).Scan(&role)
	return role, err
}

func (s *Server) writeAccessError(w http.ResponseWriter, err error) {
	if errors.Is(err, sql.ErrNoRows) {
		writeError(w, http.StatusForbidden, "forbidden", "You are not a member of this team")
		return
	}
	log.Printf("check team membership: %v", err)
	writeError(w, http.StatusInternalServerError, "internal_error", "Could not verify team access")
}
