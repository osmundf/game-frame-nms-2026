package auth

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"fmt"
	"net/http"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"
	"github.com/golang-jwt/jwt/v5"
	"golang.org/x/oauth2"

	"github.com/osmundf/nms-game-frame-go/config"
	"github.com/osmundf/nms-game-frame-go/db"
	"github.com/osmundf/nms-game-frame-go/models"
)

const (
	stateCookieName = "oauth_state"
	authCookieName  = "auth_token"
	jwtTTL          = 24 * time.Hour
	stateTTL        = 10 * time.Minute
)

// Provider encapsulates the OIDC/OAuth2 configuration and HTTP handlers.
type Provider struct {
	cfg      *config.Config
	verifier *oidc.IDTokenVerifier
	oauth2   *oauth2.Config
}

// NewProvider initialises an OIDC provider by fetching the discovery document
// from cfg.OAuthProviderURL.
func NewProvider(ctx context.Context, cfg *config.Config) (*Provider, error) {
	p, err := oidc.NewProvider(ctx, cfg.OAuthProviderURL)
	if err != nil {
		return nil, fmt.Errorf("oidc discovery: %w", err)
	}

	return &Provider{
		cfg: cfg,
		verifier: p.Verifier(&oidc.Config{
			ClientID: cfg.ClientID,
		}),
		oauth2: &oauth2.Config{
			ClientID:     cfg.ClientID,
			ClientSecret: cfg.ClientSecret,
			RedirectURL:  cfg.RedirectURL,
			Endpoint:     p.Endpoint(),
			Scopes:       []string{oidc.ScopeOpenID, "profile", "email"},
		},
	}, nil
}

// LoginHandler redirects the browser to the OAuth provider's authorisation page.
func (p *Provider) LoginHandler(w http.ResponseWriter, r *http.Request) {
	state, err := randomState()
	if err != nil {
		http.Error(w, `{"error":"internal server error"}`, http.StatusInternalServerError)
		return
	}

	http.SetCookie(w, &http.Cookie{
		Name:     stateCookieName,
		Value:    state,
		Path:     "/",
		MaxAge:   int(stateTTL.Seconds()),
		HttpOnly: true,
		Secure:   r.TLS != nil,
		SameSite: http.SameSiteLaxMode,
	})

	http.Redirect(w, r, p.oauth2.AuthCodeURL(state), http.StatusFound)
}

// CallbackHandler handles the OAuth redirect, exchanges the code for tokens,
// upserts the user in CouchDB, and sets a JWT auth cookie.
func (p *Provider) CallbackHandler(dbClient *db.Client) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		// CSRF: verify state
		stateCookie, err := r.Cookie(stateCookieName)
		if err != nil || r.URL.Query().Get("state") != stateCookie.Value {
			http.Error(w, `{"error":"invalid state"}`, http.StatusBadRequest)
			return
		}
		// Clear state cookie immediately
		http.SetCookie(w, &http.Cookie{
			Name:   stateCookieName,
			Value:  "",
			Path:   "/",
			MaxAge: -1,
		})

		ctx := r.Context()

		// Exchange authorisation code for tokens
		oauthToken, err := p.oauth2.Exchange(ctx, r.URL.Query().Get("code"))
		if err != nil {
			http.Error(w, `{"error":"token exchange failed"}`, http.StatusInternalServerError)
			return
		}

		// Extract and verify the ID token
		rawIDToken, ok := oauthToken.Extra("id_token").(string)
		if !ok {
			http.Error(w, `{"error":"missing id_token"}`, http.StatusInternalServerError)
			return
		}
		idToken, err := p.verifier.Verify(ctx, rawIDToken)
		if err != nil {
			http.Error(w, `{"error":"id_token verification failed"}`, http.StatusUnauthorized)
			return
		}

		// Parse standard OIDC claims
		var oidcClaims struct {
			Subject string `json:"sub"`
			Email   string `json:"email"`
			Name    string `json:"name"`
			Picture string `json:"picture"`
		}
		if err := idToken.Claims(&oidcClaims); err != nil {
			http.Error(w, `{"error":"failed to parse id_token claims"}`, http.StatusInternalServerError)
			return
		}

		// Persist user to CouchDB (create or update)
		user, err := upsertUser(ctx, dbClient, oidcClaims.Subject, oidcClaims.Email, oidcClaims.Name, oidcClaims.Picture)
		if err != nil {
			http.Error(w, `{"error":"failed to persist user"}`, http.StatusInternalServerError)
			return
		}

		// Issue JWT and set it as an HttpOnly cookie
		tokenStr, err := issueJWT(p.cfg.JWTSecret, user)
		if err != nil {
			http.Error(w, `{"error":"failed to issue token"}`, http.StatusInternalServerError)
			return
		}

		http.SetCookie(w, &http.Cookie{
			Name:     authCookieName,
			Value:    tokenStr,
			Path:     "/",
			MaxAge:   int(jwtTTL.Seconds()),
			HttpOnly: true,
			Secure:   r.TLS != nil,
			SameSite: http.SameSiteLaxMode,
		})

		http.Redirect(w, r, p.cfg.FrontendURL, http.StatusFound)
	}
}

// LogoutHandler clears the auth cookie and redirects to the frontend.
func (p *Provider) LogoutHandler(w http.ResponseWriter, r *http.Request) {
	http.SetCookie(w, &http.Cookie{
		Name:   authCookieName,
		Value:  "",
		Path:   "/",
		MaxAge: -1,
	})
	http.Redirect(w, r, p.cfg.FrontendURL, http.StatusFound)
}

// upsertUser creates or updates the User document in CouchDB.
// Document ID is "user:<subject>" so no Mango index is needed for this lookup.
func upsertUser(ctx context.Context, dbClient *db.Client, subject, email, name, picture string) (*models.User, error) {
	usersDB := dbClient.Users()
	docID := "user:" + subject
	now := time.Now().UTC()

	var user models.User
	err := usersDB.Get(ctx, docID).ScanDoc(&user)
	if err != nil {
		// Document does not exist yet — build a new one (Rev stays empty).
		user = models.User{
			ID:        docID,
			Type:      models.DocTypeUser,
			Subject:   subject,
			Email:     email,
			Name:      name,
			AvatarURL: picture,
			CreatedAt: now,
			UpdatedAt: now,
		}
	} else {
		// Update mutable fields; keep CreatedAt and Rev as-is.
		user.Email = email
		user.Name = name
		user.AvatarURL = picture
		user.UpdatedAt = now
	}

	rev, err := usersDB.Put(ctx, docID, user)
	if err != nil {
		return nil, fmt.Errorf("put user: %w", err)
	}
	user.Rev = rev
	return &user, nil
}

// issueJWT signs a JWT containing the user's identity claims.
func issueJWT(secret string, user *models.User) (string, error) {
	now := time.Now()
	claims := jwt.MapClaims{
		"sub":     user.Subject,
		"user_id": user.ID,
		"email":   user.Email,
		"iat":     now.Unix(),
		"exp":     now.Add(jwtTTL).Unix(),
	}
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	return token.SignedString([]byte(secret))
}

// randomState generates a cryptographically random URL-safe string.
func randomState() (string, error) {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return base64.URLEncoding.EncodeToString(b), nil
}
