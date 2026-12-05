package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"github.com/TiberiuTech/team-task-api/internal/database"
	"github.com/TiberiuTech/team-task-api/internal/id"
)

func TestTeamProjectTaskWorkflow(t *testing.T) {
	connectionString := os.Getenv("TEST_DATABASE_URL")
	if connectionString == "" {
		t.Skip("set TEST_DATABASE_URL to run PostgreSQL integration tests")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	db, err := database.Open(ctx, connectionString)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err := database.Migrate(ctx, db); err != nil {
		t.Fatal(err)
	}

	handler := New(db, []byte("integration-test-secret-at-least-32-characters"))
	ownerEmail := uniqueEmail(t)
	memberEmail := uniqueEmail(t)
	ownerToken, ownerID := registerTestUser(t, handler, ownerEmail)
	var teamID string
	var memberID string
	t.Cleanup(func() {
		if teamID != "" {
			_, _ = db.Exec("DELETE FROM teams WHERE id = $1", teamID)
		}
		_, _ = db.Exec("DELETE FROM users WHERE id IN ($1, $2)", ownerID, memberID)
	})
	memberToken, memberID := registerTestUser(t, handler, memberEmail)

	login := performRequest(t, handler, http.MethodPost, "/v1/auth/login", "", map[string]string{
		"email": ownerEmail, "password": "a-strong-integration-password",
	})
	if login.Code != http.StatusOK {
		t.Fatalf("login status = %d, body = %s", login.Code, login.Body)
	}
	var loginResult authResponse
	if err := json.Unmarshal(login.Body.Bytes(), &loginResult); err != nil {
		t.Fatal(err)
	}
	ownerToken = loginResult.Token

	invalidTeam := performRequest(t, handler, http.MethodPost, "/v1/teams", ownerToken, map[string]string{"name": " "})
	if invalidTeam.Code != http.StatusBadRequest {
		t.Fatalf("invalid team status = %d, want 400", invalidTeam.Code)
	}

	team := performRequest(t, handler, http.MethodPost, "/v1/teams", ownerToken, map[string]string{"name": "Integration team"})
	if team.Code != http.StatusCreated {
		t.Fatalf("create team status = %d, body = %s", team.Code, team.Body)
	}
	teamID = responseID(t, team)

	teams := performRequest(t, handler, http.MethodGet, "/v1/teams?limit=5", ownerToken, nil)
	if teams.Code != http.StatusOK {
		t.Fatalf("list teams status = %d, body = %s", teams.Code, teams.Body)
	}
	var teamList teamListResponse
	if err := json.Unmarshal(teams.Body.Bytes(), &teamList); err != nil {
		t.Fatal(err)
	}
	if len(teamList.Items) != 1 || teamList.Items[0].Role != "owner" {
		t.Fatalf("unexpected team list: %+v", teamList)
	}

	project := performRequest(t, handler, http.MethodPost, "/v1/teams/"+teamID+"/projects", ownerToken,
		map[string]string{"name": "Integration project", "description": "Workflow test"})
	if project.Code != http.StatusCreated {
		t.Fatalf("create project status = %d, body = %s", project.Code, project.Body)
	}
	projectID := responseID(t, project)

	outsiderRead := performRequest(t, handler, http.MethodGet, "/v1/projects/"+projectID+"/tasks", memberToken, nil)
	if outsiderRead.Code != http.StatusForbidden {
		t.Fatalf("non-member list status = %d, want 403", outsiderRead.Code)
	}

	addMember := performRequest(t, handler, http.MethodPost, "/v1/teams/"+teamID+"/members", ownerToken,
		map[string]string{"email": memberEmail, "role": "member"})
	if addMember.Code != http.StatusCreated {
		t.Fatalf("add member status = %d, body = %s", addMember.Code, addMember.Body)
	}
	task := performRequest(t, handler, http.MethodPost, "/v1/projects/"+projectID+"/tasks", ownerToken,
		map[string]any{"title": "Integration task", "assigned_to": memberID, "due_date": "2027-01-15"})
	if task.Code != http.StatusCreated {
		t.Fatalf("create task status = %d, body = %s", task.Code, task.Body)
	}
	taskID := responseID(t, task)
	memberProject := performRequest(t, handler, http.MethodPost, "/v1/teams/"+teamID+"/projects", memberToken,
		map[string]string{"name": "Not allowed"})
	if memberProject.Code != http.StatusForbidden {
		t.Fatalf("member create project status = %d, want 403", memberProject.Code)
	}
	memberDelete := performRequest(t, handler, http.MethodDelete, "/v1/tasks/"+taskID, memberToken, nil)
	if memberDelete.Code != http.StatusForbidden {
		t.Fatalf("member delete task status = %d, want 403", memberDelete.Code)
	}
	memberAddAdmin := performRequest(t, handler, http.MethodPost, "/v1/teams/"+teamID+"/members", memberToken,
		map[string]string{"email": ownerEmail, "role": "admin"})
	if memberAddAdmin.Code != http.StatusForbidden {
		t.Fatalf("member add admin status = %d, want 403", memberAddAdmin.Code)
	}

	list := performRequest(t, handler, http.MethodGet, "/v1/projects/"+projectID+"/tasks?status=todo&limit=1", ownerToken, nil)
	if list.Code != http.StatusOK {
		t.Fatalf("list tasks status = %d, body = %s", list.Code, list.Body)
	}
	var response taskListResponse
	if err := json.Unmarshal(list.Body.Bytes(), &response); err != nil {
		t.Fatal(err)
	}
	if len(response.Items) != 1 || response.Pagination.Total != 1 || response.Items[0].AssignedTo == nil || *response.Items[0].AssignedTo != memberID {
		t.Fatalf("unexpected filtered task response: %+v", response)
	}

	updated := performRequest(t, handler, http.MethodPatch, "/v1/tasks/"+taskID, ownerToken,
		map[string]string{"status": "done", "due_date": ""})
	if updated.Code != http.StatusOK {
		t.Fatalf("update task status = %d, body = %s", updated.Code, updated.Body)
	}
	var updatedTask taskResponse
	if err := json.Unmarshal(updated.Body.Bytes(), &updatedTask); err != nil {
		t.Fatal(err)
	}
	if updatedTask.Status != "done" || updatedTask.DueDate != nil {
		t.Fatalf("unexpected updated task: %+v", updatedTask)
	}

	invalidFilter := performRequest(t, handler, http.MethodGet, "/v1/projects/"+projectID+"/tasks?status=unknown", ownerToken, nil)
	if invalidFilter.Code != http.StatusBadRequest {
		t.Fatalf("invalid task filter status = %d, want 400", invalidFilter.Code)
	}
}

func registerTestUser(t *testing.T, handler http.Handler, email string) (string, string) {
	t.Helper()
	response := performRequest(t, handler, http.MethodPost, "/v1/auth/register", "", map[string]string{
		"email": email, "password": "a-strong-integration-password", "display_name": "Integration User",
	})
	if response.Code != http.StatusCreated {
		t.Fatalf("register status = %d, body = %s", response.Code, response.Body)
	}
	var result struct {
		Token string       `json:"token"`
		User  userResponse `json:"user"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	return result.Token, result.User.ID
}

func performRequest(t *testing.T, handler http.Handler, method, path, token string, body any) *httptest.ResponseRecorder {
	t.Helper()
	var content bytes.Buffer
	if body != nil {
		if err := json.NewEncoder(&content).Encode(body); err != nil {
			t.Fatal(err)
		}
	}
	request := httptest.NewRequest(method, path, &content)
	if token != "" {
		request.Header.Set("Authorization", "Bearer "+token)
	}
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	return response
}

func responseID(t *testing.T, response *httptest.ResponseRecorder) string {
	t.Helper()
	var result struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	return result.ID
}

func uniqueEmail(t *testing.T) string {
	t.Helper()
	randomID, err := id.New()
	if err != nil {
		t.Fatal(err)
	}
	return fmt.Sprintf("%s@example.test", randomID)
}
