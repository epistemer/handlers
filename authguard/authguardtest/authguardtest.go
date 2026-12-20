// Package authguardtest is the test every authguard.Permissions store must
// pass (A16). The guard asks one store about two kinds of caller: a session,
// through Can, and an API key's owner, through Check. An app may answer the
// two from different places (zaynpay answers sessions from its staff groups
// and keys from each device agent's own permissions), so Run checks that
// both halves refuse the same things: a permission the owner doesn't hold,
// an owner who holds nothing, a handle that isn't the declared permission,
// an empty or unverified caller, a permission taken away (no stale read),
// and a store that can't answer (an error, never allowed or refused).
//
// What a key's own record decides (revoked, expired, its scopes, a
// permission scoped to a kind, a route asking for a fresh proof) the guard
// decides before it asks the store, the same for every store; authguard's
// own tests cover it.
package authguardtest

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/epistemer/auth"
	"github.com/epistemer/auth/access"

	"github.com/epistemer/handlers/authguard"
)

// Store is a Permissions store under test and the fixture it was set up
// with. Leave Holder empty for a store that answers only keys, or KeyOwner
// empty for one that answers only sessions; at least one must be set.
type Store struct {
	// Permissions is the store under test.
	Permissions authguard.Permissions
	// Held is a declared permission that Holder and KeyOwner hold.
	Held *access.Perm
	// NotHeld is a declared permission that neither holds.
	NotHeld *access.Perm
	// Holder is a user whose verified session holds Held.
	Holder auth.UserID
	// KeyOwner is an API key owner who holds Held.
	KeyOwner auth.UserID
	// Nobody is a user and key owner who holds nothing.
	Nobody auth.UserID
	// Revoke, if set, takes Held away from Holder and KeyOwner in the
	// store's own way (leaving a group, revoking a device agent). After it,
	// the same Permissions value must refuse both: a store that caches
	// answers fails. It runs last.
	Revoke func() error
	// Unavailable, if set, returns a context in which the store cannot
	// answer (a cancelled one, for a store over a database). The answer
	// must be an error that is neither nil nor a refusal, which the guard
	// answers as 503: a store that turns an outage into "allowed" or into
	// "refused" fails.
	Unavailable func() context.Context
}

// IsRefusal says whether err is a refusal as the guard reads it: auth's
// ErrNoSession, ErrNotVerified, ErrStale or ErrForbidden. Any other error
// is the store being unavailable.
func IsRefusal(err error) bool {
	return errors.Is(err, auth.ErrNoSession) ||
		errors.Is(err, auth.ErrNotVerified) ||
		errors.Is(err, auth.ErrStale) ||
		errors.Is(err, auth.ErrForbidden)
}

// Run fails t with each of Problems(s). Call it from a test of the store.
func Run(t testing.TB, s Store) {
	t.Helper()
	for _, p := range Problems(s) {
		t.Error(p)
	}
}

// Problems checks s and says what is wrong, nothing when it passes.
func Problems(s Store) []string {
	if s.Permissions == nil || s.Held == nil || s.NotHeld == nil || s.Nobody == "" {
		return []string{"authguardtest: Store needs Permissions, Held, NotHeld and Nobody"}
	}
	if s.Holder == "" && s.KeyOwner == "" {
		return []string{"authguardtest: Store needs a Holder, a KeyOwner or both"}
	}
	if s.Held == s.NotHeld {
		return []string{"authguardtest: Held and NotHeld are the same permission"}
	}
	var out []string
	ctx := context.Background()
	// A copy of the declared permission is another handle with the same
	// key: a store must answer only the handle access.Permission returned.
	copied := *s.Held
	undeclared := &copied

	session := func(u auth.UserID, verified bool) *auth.Session {
		return &auth.Session{User: u, Verified: verified}
	}
	can := func(ctx context.Context, p *access.Perm, sess *auth.Session) error {
		return s.Permissions.Can(p).Check(ctx, sess)
	}
	allowed := func(what string, err error) {
		if err != nil {
			out = append(out, fmt.Sprintf("%s: %v, want allowed", what, err))
		}
	}
	refused := func(what string, err error) {
		if err == nil || !IsRefusal(err) {
			out = append(out, fmt.Sprintf("%s: %v, want a refusal (auth.ErrForbidden or another of auth's)", what, err))
		}
	}
	unavailable := func(what string, err error) {
		if err == nil || IsRefusal(err) {
			out = append(out, fmt.Sprintf("%s: %v, want an error that is no refusal", what, err))
		}
	}

	if s.Holder != "" {
		allowed("session: a verified holder, the held permission", can(ctx, s.Held, session(s.Holder, true)))
		refused("session: a verified holder, a permission not held", can(ctx, s.NotHeld, session(s.Holder, true)))
		refused("session: a verified holder, an undeclared handle", can(ctx, undeclared, session(s.Holder, true)))
		refused("session: a verified user who holds nothing", can(ctx, s.Held, session(s.Nobody, true)))
		refused("session: an unverified holder", can(ctx, s.Held, session(s.Holder, false)))
		refused("session: none", can(ctx, s.Held, nil))
	}
	if s.KeyOwner != "" {
		allowed("key: its owner, the held permission", s.Permissions.Check(ctx, s.KeyOwner, s.Held))
		refused("key: its owner, a permission not held", s.Permissions.Check(ctx, s.KeyOwner, s.NotHeld))
		refused("key: its owner, an undeclared handle", s.Permissions.Check(ctx, s.KeyOwner, undeclared))
		refused("key: an owner who holds nothing", s.Permissions.Check(ctx, s.Nobody, s.Held))
		refused("key: no owner", s.Permissions.Check(ctx, "", s.Held))
	}
	if s.Unavailable != nil {
		down := s.Unavailable()
		if s.Holder != "" {
			unavailable("session: while the store can't answer", can(down, s.Held, session(s.Holder, true)))
		}
		if s.KeyOwner != "" {
			unavailable("key: while the store can't answer", s.Permissions.Check(down, s.KeyOwner, s.Held))
		}
	}
	if s.Revoke != nil {
		if err := s.Revoke(); err != nil {
			return append(out, "authguardtest: Revoke: "+err.Error())
		}
		if s.Holder != "" {
			refused("session: a holder after the permission was taken away", can(ctx, s.Held, session(s.Holder, true)))
		}
		if s.KeyOwner != "" {
			refused("key: an owner after the permission was taken away", s.Permissions.Check(ctx, s.KeyOwner, s.Held))
		}
	}
	return out
}
