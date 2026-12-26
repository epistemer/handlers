// Package authguard adapts github.com/epistemer/auth and
// github.com/epistemer/auth/access to handlers.Guard, for signed-in people:
// staff on the dashboard, and anyone else an app signs in. It admits a
// session and nothing else (A18). A program that calls with an API key comes
// in through handlers/keyguard, a guard of its own, so a key never reaches
// the permissions people hold through groups.
package authguard

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"reflect"
	"sync"
	"time"

	"github.com/epistemer/auth"
	"github.com/epistemer/auth/access"
	"github.com/epistemer/handlers"
)

type guard struct {
	a  *auth.Auth
	ac Permissions

	permsOnce sync.Once
	perms     map[*access.Perm]bool // access.Permissions(), the declared ones
}

// Option configures New. (A18) It has none since WithAPIKeys moved to
// handlers/keyguard; the type stays so a later option needs no new
// signature.
type Option func(*guard)

// Callers implements handlers.SessionGuard (A18).
func (g *guard) Callers() handlers.Sessions { return handlers.Sessions{} }

// Permissions is what the guard asks of the store that says who holds a
// permission (A14): a requirement for a session. auth/access's *Access is
// one; an app that keeps its groups in PostgreSQL passes auth/accesspg's
// Pooled. (A18) An API key's owner is no longer asked here: keys go through
// handlers/keyguard and its own Permissions.
type Permissions interface {
	Can(p *access.Perm) auth.Requirement
}

var _ Permissions = (*access.Access)(nil)

func isNilKind(k reflect.Kind) bool {
	switch k {
	case reflect.Pointer, reflect.Map, reflect.Slice, reflect.Func, reflect.Chan, reflect.Interface:
		return true
	}
	return false
}

// New returns a Guard over auth: session routes need a verified session
// (a.Check), permission routes a.Check with ac.Can of the declared
// permission. A route with a Within window (A11) also needs a proof made no
// longer ago than the window (auth.Within): an older proof is auth.ErrStale.
// It panics if a or ac is nil.
func New(a *auth.Auth, ac Permissions, opts ...Option) handlers.SessionGuard {
	if a == nil {
		panic("authguard: nil auth")
	}
	if ac == nil {
		panic("authguard: nil access")
	}
	// A typed nil (*access.Access, accesspg's *Pooled, a map) is a non-nil
	// interface that panics on the first request.
	if rv := reflect.ValueOf(ac); isNilKind(rv.Kind()) && rv.IsNil() {
		panic("authguard: nil access")
	}
	g := &guard{a: a, ac: ac}
	for _, o := range opts {
		o(g)
	}
	return g
}

// perm returns a route's permission (A15): the *access.Perm the route table
// carries, when access declares it. Any other value, nil included, is false.
func (g *guard) perm(v handlers.Perm) (*access.Perm, bool) {
	g.permsOnce.Do(func() {
		all := access.Permissions()
		m := make(map[*access.Perm]bool, len(all))
		for _, p := range all {
			m[p] = true
		}
		g.perms = m
	})
	p, ok := v.(*access.Perm)
	if !ok || p == nil {
		return nil, false
	}
	return p, g.perms[p]
}

// undeclared is Prepare's and Check's error for a route whose permission
// perm refuses.
func undeclared(rt handlers.Route) error {
	switch p := rt.Permission.(type) {
	case nil:
		return fmt.Errorf("authguard: route %q: no permission", rt.Key)
	case *access.Perm:
		if p == nil {
			return fmt.Errorf("authguard: route %q: no permission", rt.Key)
		}
		return fmt.Errorf("authguard: route %q: permission %q isn't declared", rt.Key, p.Key())
	default:
		// A typed nil's Key may dereference it: report the type alone.
		if v := reflect.ValueOf(p); v.Kind() == reflect.Pointer && v.IsNil() {
			return fmt.Errorf("authguard: route %q: permission is a nil %T, not an *access.Perm", rt.Key, p)
		}
		return fmt.Errorf("authguard: route %q: permission %q is a %T, not an *access.Perm", rt.Key, p.Key(), p)
	}
}

// mismatch is the error for a route whose Permission and Auth disagree: only
// a Permission route carries a permission (A15), and Mount panics on the
// rest. A guard reached without Mount (Table.Search's Admit) must refuse the
// same routes, not read Auth alone.
func mismatch(rt handlers.Route) error {
	if (rt.Auth == handlers.Permission) != (rt.Permission != nil) {
		return fmt.Errorf("authguard: route %q: auth %v with permission %v", rt.Key, rt.Auth, rt.Permission)
	}
	return nil
}

// reqs are the requirements a request must meet besides its permission:
// a fresh enough proof when the route asks for one (A11).
func reqs(rt handlers.Route, rest ...auth.Requirement) []auth.Requirement {
	if rt.Within > 0 {
		rest = append(rest, auth.Within(rt.Within))
	}
	return rest
}

// Prepare verifies that rt's permission, if any, is an *access.Perm that
// access declares (A15).
// Unknown Auth values panic per interface §12.2.
func (g *guard) Prepare(rt handlers.Route) error {
	if err := mismatch(rt); err != nil {
		return err
	}
	if rt.Within < 0 || (rt.Within != 0 && rt.Auth == handlers.Public) {
		return fmt.Errorf("authguard: route %q: invalid Within %v", rt.Key, rt.Within)
	}
	switch rt.Auth {
	case handlers.Public, handlers.Session:
		return nil
	case handlers.Permission:
		if _, ok := g.perm(rt.Permission); !ok {
			return undeclared(rt)
		}
		return nil
	default:
		panic(fmt.Sprintf("authguard: unknown auth %d", rt.Auth))
	}
}

// Check verifies the request's session and permission for rt, returning auth's
// own refusal error. Public routes fail closed with an error; unknown Auth
// values panic per interface §12.2.
//
// (A18) An API key header is ignored: the request is judged by its session
// alone.
func (g *guard) Check(r *http.Request, rt handlers.Route) error {
	if err := mismatch(rt); err != nil && rt.Auth != handlers.Public {
		return err
	}
	switch rt.Auth {
	case handlers.Public:
		return errors.New("authguard: Check called for public route")
	case handlers.Session:
		if r == nil {
			return errors.New("authguard: nil request")
		}
		return g.a.Check(r.Context(), reqs(rt)...)
	case handlers.Permission:
		p, ok := g.perm(rt.Permission)
		if !ok {
			return undeclared(rt)
		}
		if r == nil {
			return errors.New("authguard: nil request")
		}
		return g.a.Check(r.Context(), reqs(rt, g.ac.Can(p))...)
	default:
		panic(fmt.Sprintf("authguard: unknown auth %d", rt.Auth))
	}
}

// Admit returns a thread-safe check for many routes, reading the request's
// session once via auth.From and memoizing Session and per-permission checks.
// Admit returns a nil error in this version because the session is read lazily
// from the request context and permissions are checked lazily on demand;
// unexpected errors (other than auth's four refusals) are logged once with
// slog.Default at warn level and treated as refusals. A route with a Within
// window that the session's last proof is too old for isn't admitted (A11),
// so ui's actions can hide it or ask for the proof; the route's own Check
// answers auth.ErrStale.
func (g *guard) Admit(r *http.Request) (func(handlers.Route) bool, error) {
	var ctx context.Context
	var hasSession bool
	if r != nil {
		ctx = r.Context()
		_, hasSession = auth.From(ctx)
	}

	var (
		mu        sync.Mutex
		sessOK    = make(map[time.Duration]bool)
		permOK    = make(map[permMemo]bool)
		loggedErr bool
	)

	checkErr := func(rt handlers.Route, err error) bool {
		if err == nil {
			return true
		}
		if !isRefusal(err) && !loggedErr {
			loggedErr = true
			slog.Default().Warn("authguard: admit check failed", "route", rt.Key, "err", err)
		}
		return false
	}

	return func(rt handlers.Route) bool {
		if mismatch(rt) != nil {
			return false
		}
		switch rt.Auth {
		case handlers.Public:
			return true
		case handlers.Session:
			if !hasSession {
				return false
			}
			mu.Lock()
			defer mu.Unlock()
			ok, cached := sessOK[rt.Within]
			if !cached {
				ok = checkErr(rt, g.a.Check(ctx, reqs(rt)...))
				sessOK[rt.Within] = ok
			}
			return ok
		case handlers.Permission:
			if !hasSession {
				return false
			}
			p, ok := g.perm(rt.Permission)
			if !ok {
				return false
			}
			mu.Lock()
			defer mu.Unlock()
			memo := permMemo{p, rt.Within}
			if allowed, cached := permOK[memo]; cached {
				return allowed
			}
			allowed := checkErr(rt, g.a.Check(ctx, reqs(rt, g.ac.Can(p))...))
			permOK[memo] = allowed
			return allowed
		default:
			panic(fmt.Sprintf("authguard: unknown auth %d", rt.Auth))
		}
	}, nil
}

// permMemo keys Admit's memo: one answer per permission and window.
type permMemo struct {
	p      *access.Perm
	within time.Duration
}

func isRefusal(err error) bool {
	return errors.Is(err, auth.ErrNoSession) ||
		errors.Is(err, auth.ErrNotVerified) ||
		errors.Is(err, auth.ErrStale) ||
		errors.Is(err, auth.ErrForbidden)
}
