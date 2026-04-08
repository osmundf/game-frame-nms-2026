package models

import "time"

// CouchDB document type discriminators.
const (
	DocTypeUser    = "user"
	DocTypeSession = "game_session"
)

// User represents a player profile stored in CouchDB.
// The document ID is "user:<oidc-subject>" for O(1) lookup without a Mango index.
type User struct {
	ID        string    `json:"_id"`
	Rev       string    `json:"_rev,omitempty"`
	Type      string    `json:"type"`
	Subject   string    `json:"subject"` // OIDC subject claim
	Email     string    `json:"email"`
	Name      string    `json:"name"`
	AvatarURL string    `json:"avatar_url,omitempty"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

// GameSession represents a single saved game session belonging to a User.
type GameSession struct {
	ID        string                 `json:"_id"`
	Rev       string                 `json:"_rev,omitempty"`
	Type      string                 `json:"type"`
	UserID    string                 `json:"user_id"`
	Name      string                 `json:"name"`
	Status    SessionStatus          `json:"status"`
	Data      map[string]interface{} `json:"data,omitempty"`
	CreatedAt time.Time              `json:"created_at"`
	UpdatedAt time.Time              `json:"updated_at"`
}

type SessionStatus string

const (
	SessionStatusActive    SessionStatus = "active"
	SessionStatusPaused    SessionStatus = "paused"
	SessionStatusCompleted SessionStatus = "completed"
)
