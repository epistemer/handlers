// Package keyguardtest is the test every keyguard.Permissions store must
// pass (A18, which takes over A16's shared store test). The guard asks the
// store one thing: does this key's owner hold this permission now. Run
// checks that the store refuses what it must: a permission the owner
// doesn't hold, an owner who holds nothing, no owner, a handle that isn't
// the declared permission, a permission taken away (no stale read), and a
// store that can't answer (an error, never allowed or refused).
//
// What a key's own record decides (revoked, its scopes, a permission scoped
// to a kind) the guard decides before it asks the store, the same for every
// store; keyguard's own tests cover it.
package keyguardtest

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/epistemer/auth"
	"github.com/epistemer/auth/access"

	"github.com/epistemer/handlers/keyguard"
)

// Store is a Permissions store under test and the fixture it was set up
// with.
type Store struct {
	// Permissions is the store under test.
	Permissions keyguard.Permissions
	// Held is a declared permission that Owner holds.
	Held *access.Perm
	// NotHeld is a declared permission that Owner doesn't hold.
	NotHeld *access.Perm
	// Owner is a key owner who holds Held.
	Owner auth.UserID
	// Nobody is a key owner who holds nothing.
	Nobody auth.UserID
	// Revoke, if set, takes Held away from Owner in the store's own way
	// (revoking a script, ending a supplier's grant). After it, the same
	// Permissions value must refuse: a store that caches answers fails. It
	// runs last.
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
	if s.Permissions == nil || s.Held == nil || s.NotHeld == nil || s.Owner == "" || s.Nobody == "" {
		return []string{"keyguardtest: Store needs Permissions, Held, NotHeld, Owner and Nobody"}
	}
	if s.Held == s.NotHeld {
		return []string{"keyguardtest: Held and NotHeld are the same permission"}
	}
	if s.Owner == s.Nobody {
		return []string{"keyguardtest: Owner and Nobody are the same owner"}
	}
	var out []string
	ctx := context.Background()
	// A copy of the declared permission is another handle with the same
	// key: a store must answer only the handle access.Permission returned.
	copied := *s.Held
	undeclared := &copied
	check := func(ctx context.Context, owner auth.UserID, p *access.Perm) error {
		return s.Permissions.Check(ctx, owner, p)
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

	allowed("its owner, the held permission", check(ctx, s.Owner, s.Held))
	refused("its owner, a permission not held", check(ctx, s.Owner, s.NotHeld))
	refused("its owner, an undeclared handle", check(ctx, s.Owner, undeclared))
	refused("an owner who holds nothing", check(ctx, s.Nobody, s.Held))
	refused("no owner", check(ctx, "", s.Held))
	if s.Unavailable != nil {
		if err := check(s.Unavailable(), s.Owner, s.Held); err == nil || IsRefusal(err) {
			out = append(out, fmt.Sprintf("while the store can't answer: %v, want an error that is no refusal", err))
		}
	}
	if s.Revoke != nil {
		if err := s.Revoke(); err != nil {
			return append(out, "keyguardtest: Revoke: "+err.Error())
		}
		refused("its owner after the permission was taken away", check(ctx, s.Owner, s.Held))
	}
	return out
}
