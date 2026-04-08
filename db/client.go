package db

import (
	"context"
	"fmt"
	"net/url"

	kivik "github.com/go-kivik/kivik/v4"

	// Register the CouchDB driver under the "couch" name.
	_ "github.com/go-kivik/kivik/v4/couchdb"
)

const (
	DBUsers    = "nms_users"
	DBSessions = "nms_sessions"
)

// Client wraps a kivik connection and exposes typed DB accessors.
type Client struct {
	kv *kivik.Client
}

// New connects to CouchDB, authenticating via the DSN, and ensures the required
// databases and indexes exist before returning.
func New(rawURL, user, pass string) (*Client, error) {
	u, err := url.Parse(rawURL)
	if err != nil {
		return nil, fmt.Errorf("parse CouchDB URL: %w", err)
	}
	u.User = url.UserPassword(user, pass)

	kv, err := kivik.New("couch", u.String())
	if err != nil {
		return nil, fmt.Errorf("connect to CouchDB: %w", err)
	}

	c := &Client{kv: kv}
	if err := c.setup(context.Background()); err != nil {
		return nil, err
	}
	return c, nil
}

// Users returns the kivik DB handle for the users database.
func (c *Client) Users() *kivik.DB {
	return c.kv.DB(DBUsers)
}

// Sessions returns the kivik DB handle for the game sessions database.
func (c *Client) Sessions() *kivik.DB {
	return c.kv.DB(DBSessions)
}

// setup ensures all required databases and Mango indexes exist.
func (c *Client) setup(ctx context.Context) error {
	for _, name := range []string{DBUsers, DBSessions} {
		exists, err := c.kv.DBExists(ctx, name)
		if err != nil {
			return fmt.Errorf("check DB %s: %w", name, err)
		}
		if !exists {
			if err := c.kv.CreateDB(ctx, name); err != nil {
				return fmt.Errorf("create DB %s: %w", name, err)
			}
		}
	}

	// Mango index on sessions so listing by user is efficient.
	err := c.kv.DB(DBSessions).CreateIndex(ctx, "by-user", "by-user-type", map[string]interface{}{
		"fields": []string{"type", "user_id"},
	})
	if err != nil {
		return fmt.Errorf("create sessions index: %w", err)
	}
	return nil
}
