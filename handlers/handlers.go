package handlers

import (
	"encoding/json"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/osmundf/nms-game-frame-go/auth"
	"github.com/osmundf/nms-game-frame-go/db"
	"github.com/osmundf/nms-game-frame-go/models"
)

// Handler holds shared dependencies for all HTTP handlers.
type Handler struct {
	db *db.Client
}

// New creates a Handler with the given database client.
func New(dbClient *db.Client) *Handler {
	return &Handler{db: dbClient}
}

// GetMe returns the authenticated user's profile.
func (h *Handler) GetMe(w http.ResponseWriter, r *http.Request) {
	claims, _ := auth.ClaimsFromContext(r.Context())
	userID, _ := claims["user_id"].(string)

	var user models.User
	if err := h.db.Users().Get(r.Context(), userID).ScanDoc(&user); err != nil {
		writeError(w, http.StatusNotFound, "user not found")
		return
	}
	writeJSON(w, http.StatusOK, user)
}

// ListSessions returns all game sessions owned by the authenticated user.
func (h *Handler) ListSessions(w http.ResponseWriter, r *http.Request) {
	claims, _ := auth.ClaimsFromContext(r.Context())
	userID, _ := claims["user_id"].(string)

	rows := h.db.Sessions().Find(r.Context(), map[string]interface{}{
		"selector": map[string]interface{}{
			"type":    models.DocTypeSession,
			"user_id": userID,
		},
	})
	defer rows.Close()

	sessions := make([]models.GameSession, 0)
	for rows.Next() {
		var s models.GameSession
		if err := rows.ScanDoc(&s); err != nil {
			writeError(w, http.StatusInternalServerError, "failed to decode session")
			return
		}
		sessions = append(sessions, s)
	}
	if err := rows.Err(); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to list sessions")
		return
	}
	writeJSON(w, http.StatusOK, sessions)
}

// CreateSession creates a new game session for the authenticated user.
func (h *Handler) CreateSession(w http.ResponseWriter, r *http.Request) {
	claims, _ := auth.ClaimsFromContext(r.Context())
	userID, _ := claims["user_id"].(string)

	var req struct {
		Name string `json:"name"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.Name == "" {
		writeError(w, http.StatusBadRequest, "name is required")
		return
	}

	now := time.Now().UTC()
	session := models.GameSession{
		ID:        uuid.NewString(),
		Type:      models.DocTypeSession,
		UserID:    userID,
		Name:      req.Name,
		Status:    models.SessionStatusActive,
		Data:      map[string]interface{}{},
		CreatedAt: now,
		UpdatedAt: now,
	}

	rev, err := h.db.Sessions().Put(r.Context(), session.ID, session)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to create session")
		return
	}
	session.Rev = rev
	writeJSON(w, http.StatusCreated, session)
}

// GetSession returns a single game session by ID.
func (h *Handler) GetSession(w http.ResponseWriter, r *http.Request) {
	claims, _ := auth.ClaimsFromContext(r.Context())
	userID, _ := claims["user_id"].(string)

	var session models.GameSession
	if err := h.db.Sessions().Get(r.Context(), chi.URLParam(r, "id")).ScanDoc(&session); err != nil {
		writeError(w, http.StatusNotFound, "session not found")
		return
	}
	if session.UserID != userID {
		writeError(w, http.StatusForbidden, "forbidden")
		return
	}
	writeJSON(w, http.StatusOK, session)
}

// UpdateSession applies a partial update to an existing game session.
func (h *Handler) UpdateSession(w http.ResponseWriter, r *http.Request) {
	claims, _ := auth.ClaimsFromContext(r.Context())
	userID, _ := claims["user_id"].(string)
	id := chi.URLParam(r, "id")

	var session models.GameSession
	if err := h.db.Sessions().Get(r.Context(), id).ScanDoc(&session); err != nil {
		writeError(w, http.StatusNotFound, "session not found")
		return
	}
	if session.UserID != userID {
		writeError(w, http.StatusForbidden, "forbidden")
		return
	}

	var req struct {
		Name   *string                `json:"name"`
		Status *models.SessionStatus  `json:"status"`
		Data   map[string]interface{} `json:"data"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	if req.Name != nil {
		session.Name = *req.Name
	}
	if req.Status != nil {
		session.Status = *req.Status
	}
	if req.Data != nil {
		session.Data = req.Data
	}
	session.UpdatedAt = time.Now().UTC()

	rev, err := h.db.Sessions().Put(r.Context(), id, session)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to update session")
		return
	}
	session.Rev = rev
	writeJSON(w, http.StatusOK, session)
}

// DeleteSession removes a game session permanently.
func (h *Handler) DeleteSession(w http.ResponseWriter, r *http.Request) {
	claims, _ := auth.ClaimsFromContext(r.Context())
	userID, _ := claims["user_id"].(string)
	id := chi.URLParam(r, "id")

	var session models.GameSession
	if err := h.db.Sessions().Get(r.Context(), id).ScanDoc(&session); err != nil {
		writeError(w, http.StatusNotFound, "session not found")
		return
	}
	if session.UserID != userID {
		writeError(w, http.StatusForbidden, "forbidden")
		return
	}

	if _, err := h.db.Sessions().Delete(r.Context(), id, session.Rev); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to delete session")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func writeJSON(w http.ResponseWriter, status int, v interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v) //nolint:errcheck
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}
