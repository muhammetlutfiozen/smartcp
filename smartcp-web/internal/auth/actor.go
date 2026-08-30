package auth

import (
	"context"
	"net/http"
)

type actorKey struct{}

// Actor is the authenticated principal attached to a request.
type Actor struct {
	Scope       Scope    `json:"scope"`
	ID          uint     `json:"id"`         // user id (client scope) or admin id
	ClientID    uint     `json:"client_id"`  // active client account
	ContactID   uint     `json:"contact_id"` // set for sub-account logins
	Email       string   `json:"email"`
	Name        string   `json:"name"`
	RoleID      uint     `json:"role_id"`
	Permissions []string `json:"permissions"`
	IP          string   `json:"-"`
	APIKeyID    uint     `json:"-"`
}

// IsAdmin reports whether the actor is staff.
func (a *Actor) IsAdmin() bool { return a != nil && (a.Scope == ScopeAdmin || a.Scope == ScopeAPI) }

// IsClient reports whether the actor is a client area login.
func (a *Actor) IsClient() bool { return a != nil && a.Scope == ScopeClient }

// Can reports whether the actor holds a permission. Client actors never do.
func (a *Actor) Can(perm string) bool {
	if a == nil || !a.IsAdmin() {
		return false
	}
	for _, p := range a.Permissions {
		if p == "*" || p == perm {
			return true
		}
	}
	return false
}

// CanAny reports whether the actor holds at least one of the permissions.
func (a *Actor) CanAny(perms ...string) bool {
	for _, p := range perms {
		if a.Can(p) {
			return true
		}
	}
	return false
}

// AdminID returns the staff id, or 0 for client actors.
func (a *Actor) AdminID() uint {
	if a.IsAdmin() {
		return a.ID
	}
	return 0
}

// WithActor stores the principal on a context.
func WithActor(ctx context.Context, a *Actor) context.Context {
	return context.WithValue(ctx, actorKey{}, a)
}

// FromContext returns the request principal, or nil when unauthenticated.
func FromContext(ctx context.Context) *Actor {
	a, _ := ctx.Value(actorKey{}).(*Actor)
	return a
}

// FromRequest returns the principal attached to an HTTP request.
func FromRequest(r *http.Request) *Actor { return FromContext(r.Context()) }
