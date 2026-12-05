package httpapi

import (
	"log"
	"net/http"
	"strings"
	"time"

	"github.com/TiberiuTech/team-task-api/internal/id"
)

type projectResponse struct {
	ID          string    `json:"id"`
	TeamID      string    `json:"team_id"`
	Name        string    `json:"name"`
	Description string    `json:"description"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

type projectListResponse struct {
	Items      []projectResponse `json:"items"`
	Pagination pagination        `json:"pagination"`
}

func (s *Server) listProjects(w http.ResponseWriter, r *http.Request) {
	teamID := r.PathValue("teamID")
	if !id.Valid(teamID) {
		writeError(w, http.StatusBadRequest, "validation_error", "teamID must be a UUID")
		return
	}
	if _, err := s.teamRole(r, teamID, currentUserID(r)); err != nil {
		s.writeAccessError(w, err)
		return
	}
	page, err := parsePagination(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "validation_error", err.Error())
		return
	}
	if err := s.listProjectsQuery(r, teamID, &page, w); err != nil {
		return
	}
}

func (s *Server) listProjectsQuery(r *http.Request, teamID string, page *pagination, w http.ResponseWriter) error {
	if err := s.db.QueryRowContext(r.Context(),
		"SELECT count(*) FROM projects WHERE team_id = $1", teamID,
	).Scan(&page.Total); err != nil {
		log.Printf("count projects: %v", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "Could not list projects")
		return err
	}
	rows, err := s.db.QueryContext(r.Context(), `
		SELECT id, team_id, name, description, created_at, updated_at
		FROM projects WHERE team_id = $1
		ORDER BY created_at DESC, id
		LIMIT $2 OFFSET $3`, teamID, page.Limit, page.Offset)
	if err != nil {
		log.Printf("query projects: %v", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "Could not list projects")
		return err
	}
	defer rows.Close()
	items := make([]projectResponse, 0)
	for rows.Next() {
		var item projectResponse
		if err := rows.Scan(&item.ID, &item.TeamID, &item.Name, &item.Description, &item.CreatedAt, &item.UpdatedAt); err != nil {
			log.Printf("scan project: %v", err)
			writeError(w, http.StatusInternalServerError, "internal_error", "Could not list projects")
			return err
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		log.Printf("iterate projects: %v", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "Could not list projects")
		return err
	}
	writeJSON(w, http.StatusOK, projectListResponse{Items: items, Pagination: *page})
	return nil
}

func (s *Server) createProject(w http.ResponseWriter, r *http.Request) {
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
	if role != "owner" && role != "admin" {
		writeError(w, http.StatusForbidden, "forbidden", "Only team owners and administrators can create projects")
		return
	}
	var input struct {
		Name        string `json:"name"`
		Description string `json:"description"`
	}
	if err := decodeJSON(w, r, &input); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_json", "Request body must be valid JSON with only supported fields")
		return
	}
	input.Name = strings.TrimSpace(input.Name)
	if !withinLength(input.Name, 2, 120) || !atMostLength(input.Description, 2000) {
		writeError(w, http.StatusBadRequest, "validation_error", "name must be 2-120 characters and description at most 2000 characters")
		return
	}
	projectID, err := id.New()
	if err != nil {
		log.Printf("generate project id: %v", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "Could not create project")
		return
	}
	var project projectResponse
	err = s.db.QueryRowContext(r.Context(), `
		INSERT INTO projects (id, team_id, created_by, name, description)
		VALUES ($1, $2, $3, $4, $5)
		RETURNING id, team_id, name, description, created_at, updated_at`,
		projectID, teamID, currentUserID(r), input.Name, input.Description,
	).Scan(&project.ID, &project.TeamID, &project.Name, &project.Description, &project.CreatedAt, &project.UpdatedAt)
	if err != nil {
		log.Printf("insert project: %v", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "Could not create project")
		return
	}
	writeJSON(w, http.StatusCreated, project)
}
