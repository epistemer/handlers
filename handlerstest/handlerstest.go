// Package handlerstest provides test helpers for packages using handlers.
package handlerstest

import (
	"fmt"
	"maps"
	"net/http"
	"slices"
	"testing"
	"time"

	"github.com/epistemer/errors"
	"github.com/epistemer/handlers"
)

// Guard is a fake: a session when Session is true, and the permissions in
// Granted, by the permission values themselves (A15). Prepare accepts every route; Check refuses with ErrNoSession or
// ErrForbidden, and (A11) with ErrStale on a route with a Within window when
// the last proof is older than it.
type Guard struct {
	Session bool
	Granted map[handlers.Perm]bool
	// ProofAge is how long ago the session's last proof was made (A11). A
	// route whose Within is shorter than it is refused with ErrStale.
	ProofAge time.Duration
}

// perm is the permission Perm returns.
type perm struct{ key string }

func (p *perm) Key() string { return p.key }

// Perm returns a new permission with this key, for route tables a test
// writes by hand (A15); a generated table carries the app's *access.Perm.
// Each call returns a distinct value, so declare it once and use the
// variable in both the table and Granted.
func Perm(key string) handlers.Perm { return &perm{key: key} }

var (
	// ErrNoSession is returned when a non-public route is accessed without a session.
	ErrNoSession = errors.Key("errors.handlerstest.no_session", "no session", errors.Unauthenticated)
	// ErrForbidden is returned when a permission route is accessed without its permission.
	ErrForbidden = errors.Key("errors.handlerstest.forbidden", "forbidden", errors.Forbidden)
	// ErrStale is returned when a route with a Within window is accessed after
	// a proof older than the window (A11).
	ErrStale = errors.Key("errors.handlerstest.stale", "the last proof is too old", errors.Forbidden)
)

// Prepare accepts every route with a known Auth value.
func (g Guard) Prepare(rt handlers.Route) error {
	if rt.Within < 0 || rt.Within > 24*time.Hour || (rt.Within != 0 && rt.Auth == handlers.Public) {
		return fmt.Errorf("handlerstest: route %q: invalid Within %v", rt.Key, rt.Within)
	}
	switch rt.Auth {
	case handlers.Public, handlers.Session, handlers.Permission:
		return nil
	default:
		panic(fmt.Sprintf("handlerstest: unknown auth %d", rt.Auth))
	}
}

// Check admits Public routes, requires Session for Session routes, and requires
// Session and Granted[rt.Permission] for Permission routes.
func (g Guard) Check(_ *http.Request, rt handlers.Route) error {
	switch rt.Auth {
	case handlers.Public:
		return nil
	case handlers.Session:
		if !g.Session {
			return ErrNoSession
		}
		return g.fresh(rt)
	case handlers.Permission:
		if !g.Session {
			return ErrNoSession
		}
		if !g.Granted[rt.Permission] {
			return ErrForbidden
		}
		return g.fresh(rt)
	default:
		panic(fmt.Sprintf("handlerstest: unknown auth %d", rt.Auth))
	}
}

// fresh refuses a proof older than rt's Within window (A11).
func (g Guard) fresh(rt handlers.Route) error {
	if rt.Within > 0 && g.ProofAge > rt.Within {
		return ErrStale
	}
	return nil
}

// Admit returns a check mirroring Guard.Check with a nil error.
func (g Guard) Admit(*http.Request) (func(handlers.Route) bool, error) {
	snap := Guard{
		Session:  g.Session,
		Granted:  maps.Clone(g.Granted),
		ProofAge: g.ProofAge,
	}
	return func(rt handlers.Route) bool {
		return snap.Check(nil, rt) == nil
	}, nil
}

// SessionGuard makes any guard, the fake Guard (or a *Guard a test changes
// as it goes) included, a handlers.SessionGuard (A17), for a routes package
// generated from an OpenAPI document whose operations list a bearer scheme.
type SessionGuard struct{ handlers.Guard }

// Callers implements handlers.SessionGuard.
func (SessionGuard) Callers() handlers.Sessions { return handlers.Sessions{} }

// KeyGuard makes any guard a handlers.KeyGuard (A17), for a routes package
// generated from an OpenAPI document whose operations list an API key. With
// the fake Guard, its Session field stands for a valid key: the fake admits
// what Guard admits.
type KeyGuard struct{ handlers.Guard }

// Callers implements handlers.KeyGuard.
func (KeyGuard) Callers() handlers.Keys { return handlers.Keys{} }

// AssertPublic fails t unless the public routes of routes are exactly keys.
func AssertPublic(t testing.TB, routes []handlers.Route, keys ...string) {
	t.Helper()
	got := make(map[string]bool)
	for _, rt := range routes {
		switch rt.Auth {
		case handlers.Public:
			got[rt.Key] = true
		case handlers.Session, handlers.Permission:
		default:
			panic(fmt.Sprintf("handlerstest: unknown auth %d", rt.Auth))
		}
	}
	want := make(map[string]bool, len(keys))
	for _, k := range keys {
		want[k] = true
	}
	var unexpected, missing []string
	for k := range got {
		if !want[k] {
			unexpected = append(unexpected, k)
		}
	}
	for k := range want {
		if !got[k] {
			missing = append(missing, k)
		}
	}
	if len(unexpected) == 0 && len(missing) == 0 {
		return
	}
	slices.Sort(unexpected)
	slices.Sort(missing)
	t.Errorf("handlerstest.AssertPublic: public routes mismatch: unexpected=%v missing=%v", unexpected, missing)
}
