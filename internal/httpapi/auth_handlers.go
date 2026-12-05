package httpapi

import (
	"database/sql"
	"errors"
	"log"
	"net/http"
	"net/mail"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/TiberiuTech/team-task-api/internal/auth"
	"github.com/TiberiuTech/team-task-api/internal/id"
	"golang.org/x/crypto/bcrypt"
)

type userResponse struct {
	ID          string    `json:"id"`
	Email       string    `json:"email"`
	DisplayName string    `json:"display_name"`
	CreatedAt   time.Time `json:"created_at"`
}

type authResponse struct {
	Token string       `json:"token"`
	User  userResponse `json:"user"`
}

func (s *Server) register(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Email       string `json:"email"`
		Password    string `json:"password"`
		DisplayName string `json:"display_name"`
	}
	if err := decodeJSON(w, r, &input); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_json", "Request body must be valid JSON with only supported fields")
		return
	}
	input.Email = strings.ToLower(strings.TrimSpace(input.Email))
	input.DisplayName = strings.TrimSpace(input.DisplayName)
	address, err := mail.ParseAddress(input.Email)
	if err != nil || address.Address != input.Email || len(input.Email) > 254 {
		writeError(w, http.StatusBadRequest, "validation_error", "email must be a valid email address")
		return
	}
	if utf8.RuneCountInString(input.DisplayName) < 2 || utf8.RuneCountInString(input.DisplayName) > 80 {
		writeError(w, http.StatusBadRequest, "validation_error", "display_name must be between 2 and 80 characters")
		return
	}
	if len(input.Password) < 10 || len(input.Password) > 72 {
		writeError(w, http.StatusBadRequest, "validation_error", "password must be between 10 and 72 bytes")
		return
	}

	passwordHash, err := bcrypt.GenerateFromPassword([]byte(input.Password), bcrypt.DefaultCost)
	if err != nil {
		log.Printf("hash password: %v", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "Could not create account")
		return
	}
	userID, err := id.New()
	if err != nil {
		log.Printf("generate user id: %v", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "Could not create account")
		return
	}
	var user userResponse
	err = s.db.QueryRowContext(r.Context(), `
		INSERT INTO users (id, email, display_name, password_hash)
		VALUES ($1, $2, $3, $4)
		RETURNING id, email, display_name, created_at`,
		userID, input.Email, input.DisplayName, string(passwordHash),
	).Scan(&user.ID, &user.Email, &user.DisplayName, &user.CreatedAt)
	if err != nil {
		if isUniqueViolation(err) {
			writeError(w, http.StatusConflict, "email_in_use", "An account with this email already exists")
			return
		}
		log.Printf("insert user: %v", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "Could not create account")
		return
	}
	s.writeAuthResponse(w, http.StatusCreated, user)
}

func (s *Server) login(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	if err := decodeJSON(w, r, &input); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_json", "Request body must be valid JSON with only supported fields")
		return
	}
	email := strings.ToLower(strings.TrimSpace(input.Email))
	if email == "" || input.Password == "" {
		writeError(w, http.StatusBadRequest, "validation_error", "email and password are required")
		return
	}

	var user userResponse
	var passwordHash string
	err := s.db.QueryRowContext(r.Context(), `
		SELECT id, email, display_name, created_at, password_hash
		FROM users WHERE lower(email) = $1`, email,
	).Scan(&user.ID, &user.Email, &user.DisplayName, &user.CreatedAt, &passwordHash)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && bcrypt.CompareHashAndPassword([]byte(passwordHash), []byte(input.Password)) != nil) {
		writeError(w, http.StatusUnauthorized, "invalid_credentials", "Email or password is incorrect")
		return
	}
	if err != nil {
		log.Printf("find login user: %v", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "Could not sign in")
		return
	}
	s.writeAuthResponse(w, http.StatusOK, user)
}

func (s *Server) writeAuthResponse(w http.ResponseWriter, status int, user userResponse) {
	token, err := auth.Issue(user.ID, s.tokenKey, time.Now())
	if err != nil {
		log.Printf("issue access token: %v", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "Could not create access token")
		return
	}
	writeJSON(w, status, authResponse{Token: token, User: user})
}

func isUniqueViolation(err error) bool {
	type sqlStateError interface {
		SQLState() string
	}
	var stateErr sqlStateError
	return errors.As(err, &stateErr) && stateErr.SQLState() == "23505"
}
