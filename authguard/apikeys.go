package authguard

import (
	"context"
	"errors"
	"log/slog"
	"net"
	"net/http"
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
	// ErrNeedsPerson is returned for a key on a route that asks for a fresh
	// proof (Within): a person proves who they are, a key can't (403).
	ErrNeedsPerson = errs.Key("errors.authguard.needs_person", "this route needs a person's fresh proof, not an API key", errs.Forbidden)
)

// keyGuard is the API-key half of the guard.
type keyGuard struct {
	store  *apikey.Store
	header string

	limit  int
	per    time.Duration
	client func(*http.Request) string
	now    func() time.Time

	mu    sync.Mutex
	tries map[string]*window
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
	if header == "" {
		panic("authguard: empty API key header")
	}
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
		g.keys = k
	}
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
		strings.TrimSpace(r.Header.Get(k.header)) != ""
}

// blocked says the client has sent its share of wrong keys.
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

// fail counts a wrong key against the client.
func (k *keyGuard) fail(r *http.Request) {
	if k.limit <= 0 {
		return
	}
	c, now := k.client(r), k.now()
	k.mu.Lock()
	defer k.mu.Unlock()
	if len(k.tries) > 4096 { // forget windows that have ended
		for key, w := range k.tries {
			if now.Sub(w.start) >= k.per {
				delete(k.tries, key)
			}
		}
	}
	w := k.tries[c]
	if w == nil || now.Sub(w.start) >= k.per {
		w = &window{start: now}
		k.tries[c] = w
	}
	w.fails++
}

// verify reads the request's key; its error is what to answer.
func (k *keyGuard) verify(r *http.Request) (apikey.Key, error) {
	if k.blocked(r) {
		return apikey.Key{}, ErrTooManyKeys
	}
	key, err := k.store.Verify(r.Context(), strings.TrimSpace(r.Header.Get(k.header)))
	switch {
	case err == nil:
		return key, nil
	case errors.Is(err, apikey.ErrInvalid):
		k.fail(r)
		return apikey.Key{}, apikey.ErrInvalid
	default:
		slog.Default().Error("authguard: verifying an API key", "err", err)
		return apikey.Key{}, ErrKeyUnavailable
	}
}

// can asks whether key may use p; its error is what to answer.
func can(ctx context.Context, key apikey.Key, ac *access.Access, p *access.Perm) error {
	err := key.Can(ctx, ac, p)
	switch {
	case err == nil:
		return nil
	case errors.Is(err, auth.ErrForbidden):
		return auth.ErrForbidden
	default:
		slog.Default().Error("authguard: checking an API key's permission", "err", err)
		return ErrKeyUnavailable
	}
}

// check admits a request as a key's, putting the key in the request's
// context: Mount hands Check a request it owns and uses it afterwards, so
// the handler sees the value (interface §11.2).
func (k *keyGuard) check(r *http.Request, rt handlers.Route, p *access.Perm, ac *access.Access) error {
	key, err := k.verify(r)
	if err != nil {
		return err
	}
	if rt.Within > 0 {
		return ErrNeedsPerson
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
// once, on the first route asked about. It records nothing as used.
func (k *keyGuard) admit(r *http.Request, ac *access.Access, perm func(string) (*access.Perm, bool)) func(handlers.Route) bool {
	var (
		once sync.Once
		key  apikey.Key
		ok   bool
	)
	return func(rt handlers.Route) bool {
		if !k.applies(r, rt) {
			return false
		}
		once.Do(func() {
			var err error
			key, err = k.verify(r)
			ok = err == nil
		})
		if !ok || rt.Within > 0 {
			return false
		}
		p, found := perm(rt.Permission)
		return found && can(r.Context(), key, ac, p) == nil
	}
}
