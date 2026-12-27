// Package keyguard is the handlers.Guard for programs that call an API with
// a key (A18). It admits an API key and nothing else: no session, no page,
// no route that asks a person to prove who they are. A key's rights come
// from its owner's own record, through Permissions, never from the groups
// staff sign in with; staff and other people come in through authguard, a
// guard of their own. Each kind of caller has its own document, its own
// routes package and its own guard, and the routes generator makes the
// document's Mount ask for a KeyGuard where its operations list an API key.
package keyguard

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"net/textproto"
	"reflect"
	"strings"
	"sync"
	"time"

	"github.com/epistemer/auth"
	"github.com/epistemer/auth/access"
	"github.com/epistemer/auth/apikey"
	"github.com/epistemer/handlers"

	errs "github.com/epistemer/errors"
)

var (
	// ErrNoKey is returned for a request to a permission route that carries
	// no API key (401).
	ErrNoKey = errs.Key("errors.keyguard.no_key", "this route needs an API key", errs.Unauthenticated)
	// ErrBothCredentials is returned for a request that carries a session
	// and an API key: it would be judged as the key's while the handler saw
	// the session's user (400). authguard's A13 refused it, and a service
	// that loads sessions in front of one mux still needs it.
	ErrBothCredentials = errs.Key("errors.keyguard.both_credentials", "send a session or an API key, not both", errs.Invalid)
	// ErrTooManyKeys is returned for a client that has sent too many wrong
	// API keys lately (429).
	ErrTooManyKeys = errs.Key("errors.keyguard.too_many_keys", "too many wrong API keys; try again later", errs.RateLimited)
	// ErrUnavailable is returned when the key store or the permissions
	// couldn't answer (503): a client retries, it doesn't give up.
	ErrUnavailable = errs.Key("errors.keyguard.unavailable", "API keys can't be checked now; try again", errs.Unavailable)
)

// Permissions says whether a key's owner holds a permission now. Its answer
// is nil (holds it), auth.ErrForbidden or another of auth's refusals (doesn't),
// or any other error (can't say now, which the guard answers as
// ErrUnavailable and never as allowed). An app answers from the owner's own
// record: a script's rights, a supplier's grants. keyguardtest.Run is the
// test every implementation must pass.
type Permissions interface {
	Check(ctx context.Context, owner auth.UserID, p *access.Perm) error
}

// maxTracked bounds the clients the limit remembers.
const maxTracked = 65536

type guard struct {
	store  *apikey.Store
	perms  Permissions
	header string

	limit  int
	per    time.Duration
	client func(*http.Request) string
	now    func() time.Time

	mu        sync.Mutex
	tries     map[string]*window
	lastSweep time.Time

	declOnce sync.Once
	declared map[*access.Perm]bool
}

type window struct {
	start time.Time
	fails int // wrong keys, which block the client at the limit
	// pending are the keys being looked at now. They count toward a burst
	// bound of burst times the limit, not toward the limit itself: a client
	// with many valid calls in flight is not a client with wrong keys.
	pending int
}

// burst is how many times the limit of wrong keys a client may have being
// looked at at once, so a flood of concurrent guesses is bounded without
// refusing valid concurrent calls from one address.
const burst = 2

// Option configures New.
type Option func(*guard)

// Limit sets how many wrong keys one client may send within per before it
// is refused with ErrTooManyKeys: 10 within a minute by default. n <= 0
// switches the limit off.
func Limit(n int, per time.Duration) Option {
	return func(g *guard) { g.limit, g.per = n, per }
}

// Client says who a request is, for the limit: the host of RemoteAddr by
// default. Behind a proxy, give the address the proxy vouches for.
func Client(f func(*http.Request) string) Option {
	return func(g *guard) { g.client = f }
}

// Clock replaces time.Now, for tests.
func Clock(now func() time.Time) Option {
	return func(g *guard) { g.now = now }
}

// New returns a guard that admits the API key in header (such as
// X-API-Key) on the permission routes of a JSON surface: keys.Verify (a
// wrong or revoked key is apikey.ErrInvalid, 401; a store that can't answer,
// ErrUnavailable, 503), then the key's scopes and perms.Check of its owner
// for the route's permission (auth.ErrForbidden, 403), then keys.Used. A
// request with no key is ErrNoKey (401). The key is in the handler's context
// (KeyFrom). A client that sends too many wrong keys is refused with
// ErrTooManyKeys before its next key is looked at (Limit). Prepare refuses a
// session route, a page and a route with a fresh-proof window, so a
// document that offers them can't be mounted here. It panics if keys or
// perms is nil, header isn't an HTTP header name, or an option is invalid.
func New(keys *apikey.Store, perms Permissions, header string, opts ...Option) handlers.KeyGuard {
	if keys == nil {
		panic("keyguard: nil apikey store")
	}
	if perms == nil {
		panic("keyguard: nil permissions")
	}
	if rv := reflect.ValueOf(perms); isNilKind(rv.Kind()) && rv.IsNil() {
		panic("keyguard: nil permissions")
	}
	if !validHeader(header) || strings.EqualFold(header, "Authorization") || strings.EqualFold(header, "Cookie") {
		panic("keyguard: the API key header must be an HTTP header name other than Authorization and Cookie, as X-API-Key")
	}
	g := &guard{
		store: keys, perms: perms, header: textproto.CanonicalMIMEHeaderKey(header),
		limit: 10, per: time.Minute,
		client: remoteHost, now: time.Now,
		tries: make(map[string]*window),
	}
	for _, o := range opts {
		o(g)
	}
	if g.client == nil || g.now == nil || (g.limit > 0 && g.per <= 0) {
		panic("keyguard: invalid options: a limit needs a positive window, a client and a clock")
	}
	return g
}

// Callers implements handlers.KeyGuard.
func (g *guard) Callers() handlers.Keys { return handlers.Keys{} }

func isNilKind(k reflect.Kind) bool {
	switch k {
	case reflect.Pointer, reflect.Map, reflect.Slice, reflect.Func, reflect.Chan, reflect.Interface:
		return true
	}
	return false
}

// perm returns a route's permission: the *access.Perm the route table
// carries, when access declares it.
func (g *guard) perm(v handlers.Perm) (*access.Perm, bool) {
	g.declOnce.Do(func() {
		all := access.Permissions()
		g.declared = make(map[*access.Perm]bool, len(all))
		for _, p := range all {
			g.declared[p] = true
		}
	})
	p, ok := v.(*access.Perm)
	if !ok || p == nil {
		return nil, false
	}
	return p, g.declared[p]
}

func undeclared(rt handlers.Route) error {
	switch p := rt.Permission.(type) {
	case nil:
		return fmt.Errorf("keyguard: route %q: no permission", rt.Key)
	case *access.Perm:
		if p == nil {
			return fmt.Errorf("keyguard: route %q: no permission", rt.Key)
		}
		return fmt.Errorf("keyguard: route %q: permission %q isn't declared", rt.Key, p.Key())
	default:
		// A typed nil's Key may dereference it: report the type alone.
		if v := reflect.ValueOf(p); v.Kind() == reflect.Pointer && v.IsNil() {
			return fmt.Errorf("keyguard: route %q: permission is a nil %T, not an *access.Perm", rt.Key, p)
		}
		return fmt.Errorf("keyguard: route %q: permission %q is a %T, not an *access.Perm", rt.Key, p.Key(), p)
	}
}

// mismatch is the error for a route whose Permission and Auth disagree: only
// a Permission route carries a permission (A15), and Mount panics on the
// rest. A guard reached without Mount (Table.Search's Admit) must refuse the
// same routes, as authguard does.
func mismatch(rt handlers.Route) error {
	if (rt.Auth == handlers.Permission) != (rt.Permission != nil) {
		return fmt.Errorf("keyguard: route %q: auth %v with permission %v", rt.Key, rt.Auth, rt.Permission)
	}
	return nil
}

// Prepare accepts a public route and a permission route of the JSON surface
// with a declared permission and no window. Anything else is an error, which
// makes registration panic: a key never reaches it. Unknown Auth values
// panic per interface §12.2.
func (g *guard) Prepare(rt handlers.Route) error {
	if rt.Auth == handlers.Session {
		return fmt.Errorf("keyguard: route %q is a session route: an API key reaches only permission routes; serve sessions from a document of their own, behind authguard", rt.Key)
	}
	if err := mismatch(rt); err != nil && rt.Auth == handlers.Public {
		return err
	}
	switch rt.Auth {
	case handlers.Public:
		if rt.Within != 0 {
			return fmt.Errorf("keyguard: route %q: invalid Within %v", rt.Key, rt.Within)
		}
		return nil
	case handlers.Session:
		return fmt.Errorf("keyguard: route %q is a session route: an API key reaches only permission routes; serve sessions from a document of their own, behind authguard", rt.Key)
	case handlers.Permission:
		if rt.Surface != handlers.JSON {
			return fmt.Errorf("keyguard: route %q is a page: an API key reaches only the JSON surface", rt.Key)
		}
		if rt.Within != 0 {
			return fmt.Errorf("keyguard: route %q asks for a fresh proof: a key can't prove a person was present", rt.Key)
		}
		if _, ok := g.perm(rt.Permission); !ok {
			return undeclared(rt)
		}
		return nil
	default:
		panic(fmt.Sprintf("keyguard: unknown auth %d", rt.Auth))
	}
}

// Check admits a request with a key that may use rt's permission, putting
// the key in the request's context: Mount hands Check a request it owns and
// uses afterwards, so the handler sees the value (interface §11.2).
func (g *guard) Check(r *http.Request, rt handlers.Route) error {
	switch rt.Auth {
	case handlers.Public:
		return errors.New("keyguard: Check called for public route")
	case handlers.Session:
		return fmt.Errorf("keyguard: route %q is a session route", rt.Key)
	case handlers.Permission:
	default:
		panic(fmt.Sprintf("keyguard: unknown auth %d", rt.Auth))
	}
	if r == nil {
		return errors.New("keyguard: nil request")
	}
	p, ok := g.perm(rt.Permission)
	if !ok {
		return undeclared(rt)
	}
	if rt.Surface != handlers.JSON || rt.Within != 0 {
		return fmt.Errorf("keyguard: route %q isn't a route for a key", rt.Key)
	}
	if len(r.Header.Values(g.header)) == 0 {
		return ErrNoKey
	}
	if _, ok := auth.From(r.Context()); ok {
		return ErrBothCredentials
	}
	key, err := g.verify(r, true)
	if err != nil {
		return err
	}
	if err := g.can(r.Context(), key, p); err != nil {
		return err
	}
	if err := g.store.Used(r.Context(), key); err != nil {
		slog.Default().Warn("keyguard: recording an API key's use", "err", err)
	}
	*r = *r.WithContext(context.WithValue(r.Context(), keyCtx{}, admitted{by: g, key: key}))
	return nil
}

// Admit returns a check for many routes: public routes pass, and a
// permission route passes when the request's key may use it. The key is
// read once, on the first route asked about, from a snapshot of the request
// (the check doesn't keep r). It counts no try and records nothing as used.
// A request that already passed Check answers from the key it was admitted
// with.
func (g *guard) Admit(r *http.Request) (func(handlers.Route) bool, error) {
	if r == nil {
		return func(rt handlers.Route) bool { return rt.Auth == handlers.Public && mismatch(rt) == nil }, nil
	}
	ctx := r.Context()
	surrogate := r.Clone(ctx)
	_, hasSession := auth.From(ctx)
	hasKey := len(surrogate.Header.Values(g.header)) > 0 && !hasSession
	var (
		once sync.Once
		key  apikey.Key
		ok   bool
	)
	return func(rt handlers.Route) bool {
		if mismatch(rt) != nil {
			return false
		}
		switch rt.Auth {
		case handlers.Public:
			return true
		case handlers.Permission:
		default:
			return false
		}
		if !hasKey || rt.Surface != handlers.JSON || rt.Within != 0 {
			return false
		}
		once.Do(func() {
			// Only a key this guard admitted answers for it: another
			// keyguard's key was judged by another store.
			if a, found := ctx.Value(keyCtx{}).(admitted); found && a.by == g {
				key, ok = a.key, true
				return
			}
			var err error
			key, err = g.verify(surrogate, false)
			ok = err == nil
		})
		if !ok {
			return false
		}
		p, found := g.perm(rt.Permission)
		return found && g.can(ctx, key, p) == nil
	}, nil
}

// keyCtx carries the key a request was admitted with, and the guard that
// admitted it.
type keyCtx struct{}

type admitted struct {
	by  *guard
	key apikey.Key
}

// KeyFrom returns the API key a request was admitted with: its owner is the
// one the key acts for. False for a request that wasn't admitted by a
// keyguard.
func KeyFrom(ctx context.Context) (apikey.Key, bool) {
	a, ok := ctx.Value(keyCtx{}).(admitted)
	return a.key, ok
}

// can asks whether key may use p; its error is what to answer: an
// unrevoked key whose scopes grant p, which isn't scoped to a kind, and
// whose owner holds p now.
func (g *guard) can(ctx context.Context, key apikey.Key, p *access.Perm) error {
	var err error
	if !key.Revoked.IsZero() || !key.Grants(p) || p.Kind() != "" {
		err = auth.ErrForbidden
	} else {
		err = g.perms.Check(ctx, key.Owner, p)
	}
	switch {
	case err == nil:
		return nil
	case isRefusal(err):
		return auth.ErrForbidden
	default:
		if ctx.Err() == nil {
			slog.Default().Error("keyguard: checking an API key's permission", "err", err)
		}
		return ErrUnavailable
	}
}

func isRefusal(err error) bool {
	return errors.Is(err, auth.ErrNoSession) ||
		errors.Is(err, auth.ErrNotVerified) ||
		errors.Is(err, auth.ErrStale) ||
		errors.Is(err, auth.ErrForbidden)
}

// validHeader reports whether s is an HTTP field name: RFC 9110 token bytes.
func validHeader(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		ok := c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' ||
			strings.IndexByte("!#$%&'*+-.^_`|~", c) >= 0
		if !ok {
			return false
		}
	}
	return true
}

func remoteHost(r *http.Request) string {
	if h, _, err := net.SplitHostPort(r.RemoteAddr); err == nil {
		return h
	}
	return r.RemoteAddr
}

// presented is the key a request carries: exactly one non-blank value of the
// header; anything else is "" and counts as a wrong key.
func (g *guard) presented(r *http.Request) string {
	vals := r.Header.Values(g.header)
	if len(vals) != 1 {
		return ""
	}
	return strings.TrimSpace(vals[0])
}

// reserve takes a place for a key being looked at, before it is, so a burst
// of concurrent guesses can't all pass a limit the first of them hasn't
// reached yet. It returns false when the client is out of tries or has
// too many keys being looked at. It returns the client's record, which
// settle gives the place back to.
func (g *guard) reserve(r *http.Request) (*window, bool) {
	if g.limit <= 0 {
		return nil, true
	}
	c, now := g.client(r), g.now()
	g.mu.Lock()
	defer g.mu.Unlock()
	g.forget(now)
	w := g.tries[c]
	switch {
	case w == nil:
		w = &window{start: now}
		g.tries[c] = w
	default:
		g.roll(w, now)
	}
	if w.fails >= g.limit || w.fails+w.pending >= g.limit*burst {
		return nil, false
	}
	w.pending++
	return w, true
}

// roll starts a client's next window when its current one has ended. The
// keys still being looked at stay counted: a fresh record would let a second
// burst in beside them, and would lose the wrong ones among them. Held under
// g.mu.
func (g *guard) roll(w *window, now time.Time) {
	if now.Sub(w.start) >= g.per {
		w.start, w.fails = now, 0
	}
}

// settle ends a looked-at key: wrong counts it against the client; a right
// key, or a store that was down, which isn't the client's wrong key, doesn't.
func (g *guard) settle(w *window, wrong bool) {
	if w == nil {
		return
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	if w.pending > 0 {
		w.pending--
	}
	if wrong {
		// Rolled first: counted into a window that has ended, a wrong key
		// would be forgotten by the next request.
		g.roll(w, g.now())
		w.fails++
	}
}

// blocked says the client is out of tries, without counting one.
func (g *guard) blocked(r *http.Request) bool {
	if g.limit <= 0 {
		return false
	}
	c, now := g.client(r), g.now()
	g.mu.Lock()
	defer g.mu.Unlock()
	w := g.tries[c]
	return w != nil && now.Sub(w.start) < g.per && w.fails >= g.limit
}

// forget drops the windows that have ended, at most once in a quarter
// window, and some arbitrary ones when more than maxTracked clients are
// remembered: a flood of distinct addresses costs bounded memory and an
// amortised sweep, not a scan per request. Held under g.mu.
func (g *guard) forget(now time.Time) {
	if len(g.tries) < maxTracked/2 || now.Sub(g.lastSweep) < g.per/4 {
		return
	}
	g.lastSweep = now
	// A client with keys being looked at keeps its record.
	for key, w := range g.tries {
		if w.pending == 0 && now.Sub(w.start) >= g.per {
			delete(g.tries, key)
		}
	}
	if len(g.tries) > maxTracked {
		drop := len(g.tries) - maxTracked*9/10
		for key, w := range g.tries {
			if drop <= 0 {
				break
			}
			if w.pending > 0 {
				continue
			}
			delete(g.tries, key)
			drop--
		}
	}
}

// verify reads the request's key; its error is what to answer. count is
// false for Admit, which answers a question and counts no try.
func (g *guard) verify(r *http.Request, count bool) (apikey.Key, error) {
	var w *window
	if count {
		var ok bool
		if w, ok = g.reserve(r); !ok {
			return apikey.Key{}, ErrTooManyKeys
		}
	} else if g.blocked(r) {
		return apikey.Key{}, ErrTooManyKeys
	}
	// Deferred, so a panic under Verify (which the server recovers) doesn't
	// leave the key counted as being looked at.
	wrong := false
	defer func() { g.settle(w, wrong) }()
	key, err := g.store.Verify(r.Context(), g.presented(r))
	switch {
	case err == nil:
		return key, nil
	case errors.Is(err, apikey.ErrInvalid):
		wrong = true // the try stays counted
		return apikey.Key{}, apikey.ErrInvalid
	default:
		if r.Context().Err() == nil {
			slog.Default().Error("keyguard: verifying an API key", "err", err)
		}
		return apikey.Key{}, ErrUnavailable
	}
}
