package authguard

import (
	"context"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"net/textproto"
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
	// ErrTooManyKeys is returned for a client that has sent too many wrong
	// API keys lately (429).
	ErrTooManyKeys = errs.Key("errors.authguard.too_many_keys", "too many wrong API keys; try again later", errs.RateLimited)
	// ErrKeyUnavailable is returned when the key store or the permissions
	// couldn't answer (503): a client retries, it doesn't give up.
	ErrKeyUnavailable = errs.Key("errors.authguard.key_unavailable", "API keys can't be checked now; try again", errs.Unavailable)
	// ErrBothCredentials is returned for a request that carries a session and
	// an API key: it would be judged as the key's while the handler saw the
	// session's user (400).
	ErrBothCredentials = errs.Key("errors.authguard.both_credentials", "send a session or an API key, not both", errs.Invalid)
	// ErrNeedsPerson is returned for a key on a route that asks for a fresh
	// proof (Within): a person proves who they are, a key can't (403).
	ErrNeedsPerson = errs.Key("errors.authguard.needs_person", "this route needs a person's fresh proof, not an API key", errs.Forbidden)
)

// maxTracked bounds the clients the limit remembers.
const maxTracked = 65536

// keyGuard is the API-key half of the guard.
type keyGuard struct {
	store  *apikey.Store
	header string

	limit  int
	per    time.Duration
	client func(*http.Request) string
	now    func() time.Time

	mu        sync.Mutex
	tries     map[string]*window
	lastSweep time.Time
}

type window struct {
	start time.Time
	fails int
}

// KeyOption configures WithAPIKeys.
type KeyOption func(*keyGuard)

// KeyLimit sets how many wrong keys one client may send within per before it
// is refused with ErrTooManyKeys: 10 within a minute by default. n <= 0
// switches the limit off.
func KeyLimit(n int, per time.Duration) KeyOption {
	return func(k *keyGuard) { k.limit, k.per = n, per }
}

// KeyClient says who a request is, for the limit: the host of RemoteAddr by
// default. Behind a proxy, give the address the proxy vouches for.
func KeyClient(f func(*http.Request) string) KeyOption {
	return func(k *keyGuard) { k.client = f }
}

// KeyClock replaces time.Now, for tests.
func KeyClock(now func() time.Time) KeyOption {
	return func(k *keyGuard) { k.now = now }
}

// WithAPIKeys makes New's guard admit API keys (A13). A request to a
// permission route of the JSON surface that carries header (such as
// X-API-Key) is judged as the key's: keys.Verify (a wrong or revoked key is
// apikey.ErrInvalid, 401; a store that can't answer, ErrKeyUnavailable,
// 503), then key.Can for the route's permission (auth.ErrForbidden, 403),
// then keys.Used. The key's owner holds the permission or the key doesn't.
// The key is in the handler's context (KeyFrom). A key never reaches a
// session route, a route of the HTML surface, or a route with a Within
// window (ErrNeedsPerson): the header is ignored on the first two, and the
// route answers as it would a request with no session. A client that sends
// too many wrong keys is refused with ErrTooManyKeys before its next key is
// looked at (KeyLimit). It panics if keys is nil or header is empty.
func WithAPIKeys(keys *apikey.Store, header string, opts ...KeyOption) Option {
	if keys == nil {
		panic("authguard: nil apikey store")
	}
	if !validHeader(header) {
		panic("authguard: the API key header must be an HTTP header name, as X-API-Key")
	}
	header = textproto.CanonicalMIMEHeaderKey(header)
	return func(g *guard) {
		k := &keyGuard{
			store: keys, header: header,
			limit: 10, per: time.Minute,
			client: remoteHost, now: time.Now,
			tries: make(map[string]*window),
		}
		for _, o := range opts {
			o(k)
		}
		if k.client == nil || k.now == nil || (k.limit > 0 && k.per <= 0) {
			panic("authguard: invalid API key options: a limit needs a positive window, a client and a clock")
		}
		g.keys = k
	}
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

// applies says a request is to be judged as a key's.
func (k *keyGuard) applies(r *http.Request, rt handlers.Route) bool {
	return rt.Auth == handlers.Permission && rt.Surface == handlers.JSON &&
		len(r.Header.Values(k.header)) > 0
}

// presented is the key a request carries: exactly one non-blank value of the
// header; anything else is "" and counts as a wrong key.
func (k *keyGuard) presented(r *http.Request) string {
	vals := r.Header.Values(k.header)
	if len(vals) != 1 {
		return ""
	}
	return strings.TrimSpace(vals[0])
}

// reserve counts a try against the client before its key is looked at, so
// a burst of concurrent requests can't all pass a limit the first of them
// hasn't reached yet. It returns false when the client is out of tries.
func (k *keyGuard) reserve(r *http.Request) bool {
	if k.limit <= 0 {
		return true
	}
	c, now := k.client(r), k.now()
	k.mu.Lock()
	defer k.mu.Unlock()
	k.forget(now)
	w := k.tries[c]
	if w == nil || now.Sub(w.start) >= k.per {
		w = &window{start: now}
		k.tries[c] = w
	}
	if w.fails >= k.limit {
		return false
	}
	w.fails++
	return true
}

// release gives a try back: the key was right, or the store was down, which
// isn't the client's wrong key.
func (k *keyGuard) release(r *http.Request) {
	if k.limit <= 0 {
		return
	}
	c := k.client(r)
	k.mu.Lock()
	defer k.mu.Unlock()
	if w := k.tries[c]; w != nil && w.fails > 0 {
		w.fails--
	}
}

// blocked says the client is out of tries, without counting one.
func (k *keyGuard) blocked(r *http.Request) bool {
	if k.limit <= 0 {
		return false
	}
	c, now := k.client(r), k.now()
	k.mu.Lock()
	defer k.mu.Unlock()
	w := k.tries[c]
	return w != nil && now.Sub(w.start) < k.per && w.fails >= k.limit
}

// forget drops the windows that have ended, at most once in a quarter
// window, and some arbitrary ones when more than maxTracked clients are
// remembered: a flood of distinct addresses costs bounded memory and an
// amortised sweep, not a scan per request. Held under k.mu.
func (k *keyGuard) forget(now time.Time) {
	if len(k.tries) < maxTracked/2 || now.Sub(k.lastSweep) < k.per/4 {
		return
	}
	k.lastSweep = now
	for key, w := range k.tries {
		if now.Sub(w.start) >= k.per {
			delete(k.tries, key)
		}
	}
	if len(k.tries) > maxTracked {
		drop := len(k.tries) - maxTracked*9/10
		for key := range k.tries {
			if drop <= 0 {
				break
			}
			delete(k.tries, key)
			drop--
		}
	}
}

// verify reads the request's key; its error is what to answer. count is
// false for Admit, which answers a question and counts no try.
func (k *keyGuard) verify(r *http.Request, count bool) (apikey.Key, error) {
	if count {
		if !k.reserve(r) {
			return apikey.Key{}, ErrTooManyKeys
		}
	} else if k.blocked(r) {
		return apikey.Key{}, ErrTooManyKeys
	}
	key, err := k.store.Verify(r.Context(), k.presented(r))
	switch {
	case err == nil:
		if count {
			k.release(r)
		}
		return key, nil
	case errors.Is(err, apikey.ErrInvalid):
		return apikey.Key{}, apikey.ErrInvalid // the try stays counted
	default:
		if count {
			k.release(r)
		}
		if r.Context().Err() == nil {
			slog.Default().Error("authguard: verifying an API key", "err", err)
		}
		return apikey.Key{}, ErrKeyUnavailable
	}
}

// can asks whether key may use p; its error is what to answer. It is
// apikey's Key.Can over Permissions (A14): an unrevoked key whose scopes
// grant p, which isn't scoped to a kind, and whose owner holds p.
func can(ctx context.Context, key apikey.Key, ac Permissions, p *access.Perm) error {
	var err error
	if !key.Revoked.IsZero() || !key.Grants(p) || p.Kind() != "" {
		err = auth.ErrForbidden
	} else {
		err = ac.Check(ctx, key.Owner, p)
	}
	switch {
	case err == nil:
		return nil
	case isRefusal(err):
		return auth.ErrForbidden
	default:
		if ctx.Err() == nil {
			slog.Default().Error("authguard: checking an API key's permission", "err", err)
		}
		return ErrKeyUnavailable
	}
}

// check admits a request as a key's, putting the key in the request's
// context: Mount hands Check a request it owns and uses it afterwards, so
// the handler sees the value (interface §11.2).
func (k *keyGuard) check(r *http.Request, rt handlers.Route, p *access.Perm, ac Permissions) error {
	// A route that asks for a person's proof is no route for a key, and
	// saying so before the key is looked at lets nobody probe keys there.
	if rt.Within > 0 {
		return ErrNeedsPerson
	}
	// A request that is a session's and a key's would be judged as the key's
	// while the handler saw the session's user: ask for one.
	if _, ok := auth.From(r.Context()); ok {
		return ErrBothCredentials
	}
	key, err := k.verify(r, true)
	if err != nil {
		return err
	}
	if err := can(r.Context(), key, ac, p); err != nil {
		return err
	}
	if err := k.store.Used(r.Context(), key); err != nil {
		slog.Default().Warn("authguard: recording an API key's use", "err", err)
	}
	*r = *r.WithContext(context.WithValue(r.Context(), keyCtx{}, key))
	return nil
}

// admit is Admit's check for a request that carries a key: the key is read
// once, on the first route asked about, from a snapshot of the request (the
// closure doesn't keep r). It counts no try and records nothing as used. A
// request that already passed Check answers from the key it was admitted
// with.
func (k *keyGuard) admit(r *http.Request, ac Permissions, perm func(handlers.Perm) (*access.Perm, bool)) func(handlers.Route) bool {
	ctx := r.Context()
	_, hasSession := auth.From(ctx)
	surrogate := r.Clone(ctx) // headers and client, for the closure to use without r
	var (
		once sync.Once
		key  apikey.Key
		ok   bool
	)
	return func(rt handlers.Route) bool {
		if !k.applies(surrogate, rt) || hasSession || rt.Within > 0 {
			return false
		}
		once.Do(func() {
			if kk, found := KeyFrom(ctx); found {
				key, ok = kk, true
				return
			}
			var err error
			key, err = k.verify(surrogate, false)
			ok = err == nil
		})
		if !ok {
			return false
		}
		p, found := perm(rt.Permission)
		return found && can(ctx, key, ac, p) == nil
	}
}
