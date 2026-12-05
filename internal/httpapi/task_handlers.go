package httpapi

import (
	"database/sql"
	"errors"
	"log"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/TiberiuTech/team-task-api/internal/id"
)

type taskResponse struct {
	ID          string    `json:"id"`
	ProjectID   string    `json:"project_id"`
	CreatedBy   string    `json:"created_by"`
	AssignedTo  *string   `json:"assigned_to"`
	Title       string    `json:"title"`
	Description string    `json:"description"`
	Status      string    `json:"status"`
	Priority    string    `json:"priority"`
	DueDate     *string   `json:"due_date"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

type taskListResponse struct {
	Items      []taskResponse `json:"items"`
	Pagination pagination     `json:"pagination"`
}

func (s *Server) listTasks(w http.ResponseWriter, r *http.Request) {
	projectID := r.PathValue("projectID")
	if !id.Valid(projectID) {
		writeError(w, http.StatusBadRequest, "validation_error", "projectID must be a UUID")
		return
	}
	if _, ok := s.projectTeamID(w, r, projectID); !ok {
		return
	}
	page, err := parsePagination(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "validation_error", err.Error())
		return
	}
	status := r.URL.Query().Get("status")
	if status != "" && !validTaskStatus(status) {
		writeError(w, http.StatusBadRequest, "validation_error", "status must be todo, in_progress, or done")
		return
	}
	assignedTo := r.URL.Query().Get("assigned_to")
	if assignedTo != "" && !id.Valid(assignedTo) {
		writeError(w, http.StatusBadRequest, "validation_error", "assigned_to must be a UUID")
		return
	}

	where := "project_id = $1"
	args := []any{projectID}
	if status != "" {
		args = append(args, status)
		where += " AND status = $" + strconv.Itoa(len(args))
	}
	if assignedTo != "" {
		args = append(args, assignedTo)
		where += " AND assigned_to = $" + strconv.Itoa(len(args))
	}
	if err := s.db.QueryRowContext(r.Context(), "SELECT count(*) FROM tasks WHERE "+where, args...).Scan(&page.Total); err != nil {
		log.Printf("count tasks: %v", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "Could not list tasks")
		return
	}
	queryArgs := append(append([]any{}, args...), page.Limit, page.Offset)
	query := `
		SELECT id, project_id, created_by, assigned_to, title, description, status, priority, due_date, created_at, updated_at
		FROM tasks WHERE ` + where + `
		ORDER BY created_at DESC, id
		LIMIT $` + strconv.Itoa(len(args)+1) + ` OFFSET $` + strconv.Itoa(len(args)+2)
	rows, err := s.db.QueryContext(r.Context(), query, queryArgs...)
	if err != nil {
		log.Printf("query tasks: %v", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "Could not list tasks")
		return
	}
	defer rows.Close()
	items := make([]taskResponse, 0)
	for rows.Next() {
		task, err := scanTask(rows)
		if err != nil {
			log.Printf("scan task: %v", err)
			writeError(w, http.StatusInternalServerError, "internal_error", "Could not list tasks")
			return
		}
		items = append(items, task)
	}
	if err := rows.Err(); err != nil {
		log.Printf("iterate tasks: %v", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "Could not list tasks")
		return
	}
	writeJSON(w, http.StatusOK, taskListResponse{Items: items, Pagination: page})
}

func (s *Server) createTask(w http.ResponseWriter, r *http.Request) {
	projectID := r.PathValue("projectID")
	if !id.Valid(projectID) {
		writeError(w, http.StatusBadRequest, "validation_error", "projectID must be a UUID")
		return
	}
	teamID, ok := s.projectTeamID(w, r, projectID)
	if !ok {
		return
	}
	var input struct {
		Title       string  `json:"title"`
		Description string  `json:"description"`
		Status      string  `json:"status"`
		Priority    string  `json:"priority"`
		DueDate     string  `json:"due_date"`
		AssignedTo  *string `json:"assigned_to"`
	}
	if err := decodeJSON(w, r, &input); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_json", "Request body must be valid JSON with only supported fields")
		return
	}
	input.Title = strings.TrimSpace(input.Title)
	if !withinLength(input.Title, 2, 200) || !atMostLength(input.Description, 5000) {
		writeError(w, http.StatusBadRequest, "validation_error", "title must be 2-200 characters and description at most 5000 characters")
		return
	}
	if input.Status == "" {
		input.Status = "todo"
	}
	if input.Priority == "" {
		input.Priority = "medium"
	}
	if !validTaskStatus(input.Status) || !validTaskPriority(input.Priority) {
		writeError(w, http.StatusBadRequest, "validation_error", "status must be todo, in_progress, or done; priority must be low, medium, or high")
		return
	}
	dueDate, err := parseDueDate(input.DueDate)
	if err != nil {
		writeError(w, http.StatusBadRequest, "validation_error", "due_date must use YYYY-MM-DD format")
		return
	}
	if input.AssignedTo != nil {
		if !id.Valid(*input.AssignedTo) {
			writeError(w, http.StatusBadRequest, "validation_error", "assigned_to must be a UUID")
			return
		}
		var isMember bool
		err := s.db.QueryRowContext(r.Context(), `
			SELECT EXISTS (
				SELECT 1 FROM team_members WHERE team_id = $1 AND user_id = $2
			)`, teamID, *input.AssignedTo).Scan(&isMember)
		if err != nil {
			log.Printf("check task assignee membership: %v", err)
			writeError(w, http.StatusInternalServerError, "internal_error", "Could not validate task assignee")
			return
		}
		if !isMember {
			writeError(w, http.StatusBadRequest, "validation_error", "assigned_to must be a member of the project team")
			return
		}
	}
	taskID, err := id.New()
	if err != nil {
		log.Printf("generate task id: %v", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "Could not create task")
		return
	}
	task, err := scanTask(s.db.QueryRowContext(r.Context(), `
		INSERT INTO tasks (id, project_id, created_by, assigned_to, title, description, status, priority, due_date)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
		RETURNING id, project_id, created_by, assigned_to, title, description, status, priority, due_date, created_at, updated_at`,
		taskID, projectID, currentUserID(r), input.AssignedTo, input.Title, input.Description,
		input.Status, input.Priority, dueDate))
	if err != nil {
		log.Printf("insert task: %v", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "Could not create task")
		return
	}
	writeJSON(w, http.StatusCreated, task)
}

func (s *Server) updateTask(w http.ResponseWriter, r *http.Request) {
	taskID := r.PathValue("taskID")
	if !id.Valid(taskID) {
		writeError(w, http.StatusBadRequest, "validation_error", "taskID must be a UUID")
		return
	}
	teamID, projectID, ok := s.taskTeamAndProject(w, r, taskID)
	if !ok {
		return
	}
	if _, err := s.teamRole(r, teamID, currentUserID(r)); err != nil {
		s.writeAccessError(w, err)
		return
	}
	var input struct {
		Title       *string `json:"title"`
		Description *string `json:"description"`
		Status      *string `json:"status"`
		Priority    *string `json:"priority"`
		DueDate     *string `json:"due_date"`
	}
	if err := decodeJSON(w, r, &input); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_json", "Request body must be valid JSON with only supported fields")
		return
	}
	if input.Title == nil && input.Description == nil && input.Status == nil && input.Priority == nil && input.DueDate == nil {
		writeError(w, http.StatusBadRequest, "validation_error", "at least one task field must be provided")
		return
	}
	if input.Title != nil {
		*input.Title = strings.TrimSpace(*input.Title)
		if !withinLength(*input.Title, 2, 200) {
			writeError(w, http.StatusBadRequest, "validation_error", "title must be between 2 and 200 characters")
			return
		}
	}
	if input.Description != nil && !atMostLength(*input.Description, 5000) {
		writeError(w, http.StatusBadRequest, "validation_error", "description must be at most 5000 characters")
		return
	}
	if input.Status != nil && !validTaskStatus(*input.Status) {
		writeError(w, http.StatusBadRequest, "validation_error", "status must be todo, in_progress, or done")
		return
	}
	if input.Priority != nil && !validTaskPriority(*input.Priority) {
		writeError(w, http.StatusBadRequest, "validation_error", "priority must be low, medium, or high")
		return
	}
	var dueDate any
	if input.DueDate != nil {
		var dateErr error
		dueDate, dateErr = parseDueDate(*input.DueDate)
		if dateErr != nil {
			writeError(w, http.StatusBadRequest, "validation_error", "due_date must use YYYY-MM-DD format or be an empty string")
			return
		}
	}

	task, err := scanTask(s.db.QueryRowContext(r.Context(), `
		UPDATE tasks SET
			title = CASE WHEN $3 THEN $4 ELSE title END,
			description = CASE WHEN $5 THEN $6 ELSE description END,
			status = CASE WHEN $7 THEN $8 ELSE status END,
			priority = CASE WHEN $9 THEN $10 ELSE priority END,
			due_date = CASE WHEN $11 THEN $12::date ELSE due_date END,
			updated_at = now()
		WHERE id = $1 AND project_id = $2
		RETURNING id, project_id, created_by, assigned_to, title, description, status, priority, due_date, created_at, updated_at`,
		taskID, projectID,
		input.Title != nil, stringValue(input.Title),
		input.Description != nil, stringValue(input.Description),
		input.Status != nil, stringValue(input.Status),
		input.Priority != nil, stringValue(input.Priority),
		input.DueDate != nil, dueDate))
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			writeError(w, http.StatusNotFound, "not_found", "Task not found")
			return
		}
		log.Printf("update task: %v", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "Could not update task")
		return
	}
	writeJSON(w, http.StatusOK, task)
}

func (s *Server) deleteTask(w http.ResponseWriter, r *http.Request) {
	taskID := r.PathValue("taskID")
	if !id.Valid(taskID) {
		writeError(w, http.StatusBadRequest, "validation_error", "taskID must be a UUID")
		return
	}
	teamID, _, ok := s.taskTeamAndProject(w, r, taskID)
	if !ok {
		return
	}
	role, err := s.teamRole(r, teamID, currentUserID(r))
	if err != nil {
		s.writeAccessError(w, err)
		return
	}
	if role != "owner" && role != "admin" {
		writeError(w, http.StatusForbidden, "forbidden", "Only team owners and administrators can delete tasks")
		return
	}
	result, err := s.db.ExecContext(r.Context(), "DELETE FROM tasks WHERE id = $1", taskID)
	if err != nil {
		log.Printf("delete task: %v", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "Could not delete task")
		return
	}
	affected, err := result.RowsAffected()
	if err != nil {
		log.Printf("check deleted task: %v", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "Could not delete task")
		return
	}
	if affected == 0 {
		writeError(w, http.StatusNotFound, "not_found", "Task not found")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) projectTeamID(w http.ResponseWriter, r *http.Request, projectID string) (string, bool) {
	var teamID string
	err := s.db.QueryRowContext(r.Context(), "SELECT team_id FROM projects WHERE id = $1", projectID).Scan(&teamID)
	if errors.Is(err, sql.ErrNoRows) {
		writeError(w, http.StatusNotFound, "not_found", "Project not found")
		return "", false
	}
	if err != nil {
		log.Printf("find project team: %v", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "Could not verify project access")
		return "", false
	}
	if _, err := s.teamRole(r, teamID, currentUserID(r)); err != nil {
		s.writeAccessError(w, err)
		return "", false
	}
	return teamID, true
}

func (s *Server) taskTeamAndProject(w http.ResponseWriter, r *http.Request, taskID string) (string, string, bool) {
	var teamID, projectID string
	err := s.db.QueryRowContext(r.Context(), `
		SELECT p.team_id, t.project_id
		FROM tasks t JOIN projects p ON p.id = t.project_id
		WHERE t.id = $1`, taskID).Scan(&teamID, &projectID)
	if errors.Is(err, sql.ErrNoRows) {
		writeError(w, http.StatusNotFound, "not_found", "Task not found")
		return "", "", false
	}
	if err != nil {
		log.Printf("find task team: %v", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "Could not verify task access")
		return "", "", false
	}
	return teamID, projectID, true
}

func scanTask(row interface{ Scan(...any) error }) (taskResponse, error) {
	var task taskResponse
	var assignedTo sql.NullString
	var dueDate sql.NullTime
	err := row.Scan(
		&task.ID, &task.ProjectID, &task.CreatedBy, &assignedTo, &task.Title, &task.Description,
		&task.Status, &task.Priority, &dueDate, &task.CreatedAt, &task.UpdatedAt,
	)
	if err != nil {
		return taskResponse{}, err
	}
	if assignedTo.Valid {
		task.AssignedTo = &assignedTo.String
	}
	if dueDate.Valid {
		date := dueDate.Time.Format("2006-01-02")
		task.DueDate = &date
	}
	return task, nil
}

func parseDueDate(value string) (any, error) {
	if value == "" {
		return nil, nil
	}
	date, err := time.Parse("2006-01-02", value)
	if err != nil || date.Format("2006-01-02") != value {
		return nil, errors.New("invalid date")
	}
	return value, nil
}

func validTaskStatus(value string) bool {
	return value == "todo" || value == "in_progress" || value == "done"
}

func validTaskPriority(value string) bool {
	return value == "low" || value == "medium" || value == "high"
}

func stringValue(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}
