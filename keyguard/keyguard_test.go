package keyguard_test

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/epistemer/auth"
	"github.com/epistemer/auth/access"
	"github.com/epistemer/auth/apikey"
	"github.com/epistemer/auth/authtest"
	"github.com/epistemer/errors"
	"github.com/epistemer/handlers"
	"github.com/epistemer/i18n"
	bolt "go.etcd.io/bbolt"

	"github.com/epistemer/handlers/keyguard"
	"github.com/epistemer/handlers/keyguard/keyguardtest"
)

var (
	permOrdersManage = access.Permission("orders.manage", "Manage orders")
	permOrdersCancel = access.Permission("orders.cancel", "Cancel orders")
	permScoped       = access.ScopedPermission("orders.edit_one", "Edit an order", "order")
)

// owners is a Permissions store of the kind an app writes: each owner's
// own record of what it may do, with no groups.
type owners struct {
	mu   sync.Mutex
	held map[auth.UserID]map[*access.Perm]bool
	down bool
}

func (o *owners) Check(ctx context.Context, id auth.UserID, p *access.Perm) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.down {
		return io.ErrUnexpectedEOF
	}
	if o.held[id][p] {
		return nil
	}
	return auth.ErrForbidden
}

func (o *owners) set(id auth.UserID, p *access.Perm, v bool) {
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.held[id] == nil {
		o.held[id] = map[*access.Perm]bool{}
	}
	o.held[id][p] = v
}

func newKeys(t *testing.T, opts ...apikey.Option) (*apikey.Store, *bolt.DB) {
	t.Helper()
	db, err := bolt.Open(filepath.Join(t.TempDir(), "keys.db"), 0o600, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	keys, err := apikey.New(db, opts...)
	if err != nil {
		t.Fatal(err)
	}
	return keys, db
}

func errorCode(t *testing.T, body string) string {
	t.Helper()
	var b struct {
		Code string `json:"code"`
	}
	if err := json.Unmarshal([]byte(body), &b); err != nil {
		t.Fatalf("error body %q: %v", body, err)
	}
	return b.Code
}

func code(err error) string { return errors.Public(err).K() }

func assertPanics(t *testing.T, name string, fn func()) {
	t.Helper()
	defer func() {
		if recover() == nil {
			t.Errorf("%s: no panic", name)
		}
	}()
	fn()
}

var lbl = i18n.Key("test.keyguard", "Route")

func TestKeyguardIsAKeyGuard(t *testing.T) {
	keys, _ := newKeys(t)
	var g handlers.KeyGuard = keyguard.New(keys, &owners{held: nil}, "X-API-Key")
	if g.Callers() != (handlers.Keys{}) {
		t.Fatal("Callers")
	}
}

func TestNewPanics(t *testing.T) {
	keys, _ := newKeys(t)
	var typedNil *owners
	assertPanics(t, "nil store", func() { keyguard.New(nil, &owners{}, "X-API-Key") })
	assertPanics(t, "nil permissions", func() { keyguard.New(keys, nil, "X-API-Key") })
	assertPanics(t, "typed nil permissions", func() { keyguard.New(keys, typedNil, "X-API-Key") })
	assertPanics(t, "empty header", func() { keyguard.New(keys, &owners{}, "") })
	assertPanics(t, "a header with a space", func() { keyguard.New(keys, &owners{}, "X API Key") })
	assertPanics(t, "the Authorization header", func() { keyguard.New(keys, &owners{}, "authorization") })
	assertPanics(t, "the Cookie header", func() { keyguard.New(keys, &owners{}, "Cookie") })
	assertPanics(t, "a limit without a window", func() { keyguard.New(keys, &owners{}, "X-API-Key", keyguard.Limit(3, 0)) })
	assertPanics(t, "no clock", func() { keyguard.New(keys, &owners{}, "X-API-Key", keyguard.Clock(nil)) })
}

// A18: the guard serves what a key can reach and refuses the rest at
// registration, so a document that offers a session route, a page or a
// fresh-proof window can't be mounted on it.
func TestPrepare(t *testing.T) {
	keys, _ := newKeys(t)
	g := keyguard.New(keys, &owners{}, "X-API-Key")
	ok := []handlers.Route{
		{Key: "open", Surface: handlers.JSON, Auth: handlers.Public},
		{Key: "orders", Surface: handlers.JSON, Auth: handlers.Permission, Permission: permOrdersManage},
	}
	for _, rt := range ok {
		if err := g.Prepare(rt); err != nil {
			t.Errorf("Prepare(%s) = %v", rt.Key, err)
		}
	}
	copied := *permOrdersManage
	bad := map[string]handlers.Route{
		"is a session route":     {Key: "me", Surface: handlers.JSON, Auth: handlers.Session},
		"is a page":              {Key: "page", Surface: handlers.HTML, Auth: handlers.Permission, Permission: permOrdersManage},
		"asks for a fresh proof": {Key: "danger", Surface: handlers.JSON, Auth: handlers.Permission, Permission: permOrdersManage, Within: time.Minute},
		"isn't declared":         {Key: "copy", Surface: handlers.JSON, Auth: handlers.Permission, Permission: &copied},
		"no permission":          {Key: "none", Surface: handlers.JSON, Auth: handlers.Permission},
		"invalid Within":         {Key: "open", Surface: handlers.JSON, Auth: handlers.Public, Within: time.Minute},
	}
	for want, rt := range bad {
		if err := g.Prepare(rt); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("Prepare(%s) = %v, want an error that says it %s", rt.Key, err, want)
		}
	}
	assertPanics(t, "unknown auth", func() { _ = g.Prepare(handlers.Route{Key: "x", Auth: handlers.Auth(99)}) })
}

// A key is admitted to a permission route as far as its scopes and its
// owner's own record both allow; a request with no key is 401, whatever
// session it may carry.
func TestKeys(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)
	keys, kdb := newKeys(t, apikey.WithClock(func() time.Time { return now }))
	store := &owners{held: map[auth.UserID]map[*access.Perm]bool{}}
	store.set("script-1", permOrdersManage, true)

	good, goodSecret, err := keys.CreateFor(ctx, "script-1", "script", []*access.Perm{permOrdersManage})
	if err != nil {
		t.Fatal(err)
	}
	_, otherSecret, err := keys.CreateFor(ctx, "script-1", "reader", []*access.Perm{permOrdersCancel})
	if err != nil {
		t.Fatal(err)
	}
	revoked, revokedSecret, err := keys.CreateFor(ctx, "script-1", "old", []*access.Perm{permOrdersManage})
	if err != nil {
		t.Fatal(err)
	}
	if err := keys.Revoke(ctx, revoked.ID); err != nil {
		t.Fatal(err)
	}
	_, nobodySecret, err := keys.CreateFor(ctx, "script-2", "nothing", []*access.Perm{permOrdersManage})
	if err != nil {
		t.Fatal(err)
	}

	routes := []handlers.Route{
		{Key: "open", Method: "GET", Prefix: "/api", Pattern: "/open", Surface: handlers.JSON, Auth: handlers.Public, Label: lbl},
		{Key: "orders", Method: "GET", Prefix: "/api", Pattern: "/orders", Surface: handlers.JSON, Auth: handlers.Permission, Permission: permOrdersManage, Label: lbl},
		{Key: "cancel", Method: "POST", Prefix: "/api", Pattern: "/cancel", Surface: handlers.JSON, Auth: handlers.Permission, Permission: permOrdersCancel, Label: lbl},
	}
	clock := now
	g := keyguard.New(keys, store, "X-API-Key", keyguard.Limit(3, time.Minute), keyguard.Clock(func() time.Time { return clock }))
	var seen auth.UserID
	mux := http.NewServeMux()
	m := handlers.NewMount(mux, routes, g, handlers.WithErrors(handlers.WriteJSON))
	for i := range routes {
		m.Handle(i, func(w http.ResponseWriter, r *http.Request) error {
			if k, ok := keyguard.KeyFrom(r.Context()); ok {
				seen = k.Owner
			}
			_, _ = io.WriteString(w, "ok")
			return nil
		})
	}
	m.Done()

	do := func(method, path string, hdr http.Header) (int, string) {
		seen = ""
		req := httptest.NewRequest(method, "https://shop.example/api"+path, nil)
		req.RemoteAddr = "203.0.113.7:4000"
		for k, vs := range hdr {
			for _, v := range vs {
				req.Header.Add(k, v)
			}
		}
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		if rec.Code >= 400 {
			return rec.Code, errorCode(t, rec.Body.String())
		}
		return rec.Code, rec.Body.String()
	}
	key := func(s string) http.Header { return http.Header{"X-Api-Key": {s}} }

	t.Run("a good key", func(t *testing.T) {
		if c, body := do("GET", "/orders", key(goodSecret)); c != 200 || body != "ok" {
			t.Fatalf("= (%d, %s), want 200", c, body)
		}
		if seen != "script-1" {
			t.Errorf("the handler's key owner = %q, want script-1", seen)
		}
		ks, err := keys.List(ctx, "script-1")
		if err != nil {
			t.Fatal(err)
		}
		used := false
		for _, k := range ks {
			if k.ID == good.ID && !k.LastUsed.IsZero() {
				used = true
			}
		}
		if !used {
			t.Error("an admitted key's use wasn't recorded")
		}
	})
	t.Run("no key is 401, a session or a bearer token changes nothing", func(t *testing.T) {
		if c, e := do("GET", "/orders", nil); c != 401 || e != code(keyguard.ErrNoKey) {
			t.Errorf("no key = (%d, %s), want 401 no key", c, e)
		}
		if c, e := do("GET", "/orders", http.Header{"Authorization": {"Bearer anything"}, "Cookie": {"session=x"}}); c != 401 || e != code(keyguard.ErrNoKey) {
			t.Errorf("a session's credentials = (%d, %s), want 401 no key", c, e)
		}
		if c, _ := do("GET", "/open", nil); c != 200 {
			t.Errorf("a public route = %d, want 200", c)
		}
	})
	t.Run("the key's scopes and its owner's record both count", func(t *testing.T) {
		if c, e := do("GET", "/orders", key(otherSecret)); c != 403 || e != code(auth.ErrForbidden) {
			t.Errorf("a key scoped to another permission = (%d, %s), want 403", c, e)
		}
		if c, e := do("POST", "/cancel", key(goodSecret)); c != 403 || e != code(auth.ErrForbidden) {
			t.Errorf("a key not scoped to the route's permission = (%d, %s), want 403", c, e)
		}
		if c, e := do("GET", "/orders", key(nobodySecret)); c != 403 || e != code(auth.ErrForbidden) {
			t.Errorf("a key whose owner holds nothing = (%d, %s), want 403", c, e)
		}
	})
	t.Run("a revoked key is 401", func(t *testing.T) {
		if c, e := do("GET", "/orders", key(revokedSecret)); c != 401 || e != code(apikey.ErrInvalid) {
			t.Errorf("revoked = (%d, %s), want 401", c, e)
		}
	})
	t.Run("a blank or repeated header is a wrong key", func(t *testing.T) {
		if c, e := do("GET", "/orders", http.Header{"X-Api-Key": {""}}); c != 401 || e != code(apikey.ErrInvalid) {
			t.Errorf("blank = (%d, %s), want 401", c, e)
		}
		if c, e := do("GET", "/orders", http.Header{"X-Api-Key": {goodSecret, goodSecret}}); c != 401 || e != code(apikey.ErrInvalid) {
			t.Errorf("two values = (%d, %s), want 401", c, e)
		}
	})
	t.Run("the owner loses the permission", func(t *testing.T) {
		clock = clock.Add(2 * time.Minute) // the earlier subtests' wrong keys are forgiven
		store.set("script-1", permOrdersManage, false)
		if c, e := do("GET", "/orders", key(goodSecret)); c != 403 || e != code(auth.ErrForbidden) {
			t.Errorf("after the owner lost it = (%d, %s), want 403", c, e)
		}
		store.set("script-1", permOrdersManage, true)
	})
	t.Run("a store that can't answer is 503", func(t *testing.T) {
		store.down = true
		if c, e := do("GET", "/orders", key(goodSecret)); c != 503 || e != code(keyguard.ErrUnavailable) {
			t.Errorf("permissions down = (%d, %s), want 503", c, e)
		}
		store.down = false
	})
	t.Run("Admit answers as the key's owner", func(t *testing.T) {
		req := httptest.NewRequest("GET", "https://shop.example/api/orders", nil)
		req.Header.Set("X-API-Key", goodSecret)
		admit, err := g.Admit(req)
		if err != nil {
			t.Fatal(err)
		}
		if !admit(routes[0]) || !admit(routes[1]) || admit(routes[2]) {
			t.Errorf("Admit = open %v, orders %v, cancel %v; want true true false", admit(routes[0]), admit(routes[1]), admit(routes[2]))
		}
		bare, _ := g.Admit(httptest.NewRequest("GET", "https://shop.example/api/orders", nil))
		if !bare(routes[0]) || bare(routes[1]) {
			t.Error("Admit without a key admits more than the public routes")
		}
	})
	t.Run("too many wrong keys are refused, then forgiven", func(t *testing.T) {
		clock = clock.Add(2 * time.Minute)
		for i := 0; i < 3; i++ {
			if c, _ := do("GET", "/orders", key("ak_aaaaaaaa_"+goodSecret[len(goodSecret)-43:])); c != 401 {
				t.Fatalf("wrong key %d = %d, want 401", i, c)
			}
		}
		if c, e := do("GET", "/orders", key(goodSecret)); c != 429 || e != code(keyguard.ErrTooManyKeys) {
			t.Fatalf("after three wrong keys = (%d, %s), want 429", c, e)
		}
		clock = clock.Add(2 * time.Minute)
		if c, _ := do("GET", "/orders", key(goodSecret)); c != 200 {
			t.Errorf("after the window = %d, want 200", c)
		}
	})
	t.Run("a key store that can't answer is 503, not 401", func(t *testing.T) {
		_ = kdb.Close()
		if c, e := do("GET", "/orders", key(goodSecret)); c != 503 || e != code(keyguard.ErrUnavailable) {
			t.Errorf("a closed store = (%d, %s), want 503", c, e)
		}
	})
}

func TestScopedPermissionIsRefused(t *testing.T) {
	ctx := context.Background()
	keys, _ := newKeys(t)
	store := &owners{held: map[auth.UserID]map[*access.Perm]bool{"a": {permScoped: true}}}
	_, secret, err := keys.CreateFor(ctx, "a", "k", []*access.Perm{permScoped})
	if err != nil {
		t.Fatal(err)
	}
	rt := handlers.Route{Key: "edit", Method: "POST", Prefix: "/api", Pattern: "/edit", Surface: handlers.JSON, Auth: handlers.Permission, Permission: permScoped, Label: lbl}
	g := keyguard.New(keys, store, "X-API-Key")
	req := httptest.NewRequest("POST", "https://shop.example/api/edit", nil)
	req.Header.Set("X-API-Key", secret)
	if err := g.Check(req, rt); err != auth.ErrForbidden {
		t.Errorf("a key on a permission scoped to a kind = %v, want auth.ErrForbidden", err)
	}
}

func TestConcurrentWrongKeysAreBounded(t *testing.T) {
	keys, _ := newKeys(t)
	g := keyguard.New(keys, &owners{held: map[auth.UserID]map[*access.Perm]bool{}}, "X-API-Key", keyguard.Limit(5, time.Minute))
	rt := handlers.Route{Key: "orders", Method: "GET", Prefix: "/api", Pattern: "/orders", Surface: handlers.JSON, Auth: handlers.Permission, Permission: permOrdersManage, Label: lbl}
	var wg sync.WaitGroup
	var mu sync.Mutex
	codes := map[string]int{}
	for i := 0; i < 100; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			req := httptest.NewRequest("GET", "https://shop.example/api/orders", nil)
			req.RemoteAddr = "192.0.2.50:1"
			req.Header.Set("X-API-Key", "ak_nonsense_nonsense")
			err := g.Check(req, rt)
			mu.Lock()
			codes[code(err)]++
			mu.Unlock()
		}()
	}
	wg.Wait()
	// A burst may have the limit twice over being looked at at once (valid
	// concurrent calls from one address mustn't be refused), no more.
	if codes[code(apikey.ErrInvalid)] > 10 {
		t.Errorf("%d wrong keys were looked at with a limit of 5 (%v)", codes[code(apikey.ErrInvalid)], codes)
	}
	if codes[code(keyguard.ErrTooManyKeys)] < 90 {
		t.Errorf("only %d of 100 were refused as too many (%v)", codes[code(keyguard.ErrTooManyKeys)], codes)
	}
}

// keyguardtest: the test store passes, and one that fails each rule is
// caught.
func TestKeyguardtest(t *testing.T) {
	newStore := func() *owners {
		return &owners{held: map[auth.UserID]map[*access.Perm]bool{"a": {permOrdersManage: true}}}
	}
	good := newStore()
	cancelled, cancel := context.WithCancel(context.Background())
	cancel()
	keyguardtest.Run(t, keyguardtest.Store{
		Permissions: good, Held: permOrdersManage, NotHeld: permOrdersCancel, Owner: "a", Nobody: "b",
		Revoke:      func() error { good.set("a", permOrdersManage, false); return nil },
		Unavailable: func() context.Context { return cancelled },
	})

	allowAll := keyguard.Permissions(permFunc(func(context.Context, auth.UserID, *access.Perm) error { return nil }))
	if p := keyguardtest.Problems(keyguardtest.Store{Permissions: allowAll, Held: permOrdersManage, NotHeld: permOrdersCancel, Owner: "a", Nobody: "b"}); len(p) == 0 {
		t.Error("a store that allows everything passed")
	}
	outageRefuses := permFunc(func(ctx context.Context, id auth.UserID, p *access.Perm) error {
		if ctx.Err() != nil {
			return auth.ErrForbidden
		}
		return newStore().Check(ctx, id, p)
	})
	if p := keyguardtest.Problems(keyguardtest.Store{Permissions: outageRefuses, Held: permOrdersManage, NotHeld: permOrdersCancel, Owner: "a", Nobody: "b",
		Unavailable: func() context.Context { return cancelled }}); len(p) == 0 {
		t.Error("a store that answers an outage as a refusal passed")
	}
	stale := newStore()
	cached := permFunc(func(ctx context.Context, id auth.UserID, p *access.Perm) error {
		if id == "a" && p == permOrdersManage {
			return nil // never asks again
		}
		return stale.Check(ctx, id, p)
	})
	if p := keyguardtest.Problems(keyguardtest.Store{Permissions: cached, Held: permOrdersManage, NotHeld: permOrdersCancel, Owner: "a", Nobody: "b",
		Revoke: func() error { stale.set("a", permOrdersManage, false); return nil }}); len(p) == 0 {
		t.Error("a store that caches answers passed")
	}
	if p := keyguardtest.Problems(keyguardtest.Store{}); len(p) != 1 {
		t.Errorf("an empty Store = %v, want one problem", p)
	}
}

type permFunc func(context.Context, auth.UserID, *access.Perm) error

func (f permFunc) Check(ctx context.Context, id auth.UserID, p *access.Perm) error {
	return f(ctx, id, p)
}

// nilKey is a handlers.Perm whose Key dereferences its receiver.
type nilKey struct{ key string }

func (n *nilKey) Key() string { return n.key }

// A route that Mount would stop at (a permission on a public route, or none
// on a permission route) is refused by the guard too: Table.Search reaches
// Admit without Mount. The same review finding as authguard's (A15 review).
func TestGuardRefusesWhatMountPanicsOn(t *testing.T) {
	ctx := context.Background()
	keys, _ := newKeys(t)
	store := &owners{held: map[auth.UserID]map[*access.Perm]bool{}}
	store.set("script-1", permOrdersManage, true)
	_, secret, err := keys.CreateFor(ctx, "script-1", "script", []*access.Perm{permOrdersManage})
	if err != nil {
		t.Fatal(err)
	}
	g := keyguard.New(keys, store, "X-API-Key")
	bad := []handlers.Route{
		{Key: "b", Method: "GET", Prefix: "/x", Pattern: "/b", Surface: handlers.JSON, Auth: handlers.Public, Permission: permOrdersManage, Label: lbl},
		{Key: "c", Method: "GET", Prefix: "/x", Pattern: "/c", Surface: handlers.JSON, Auth: handlers.Permission, Label: lbl},
	}
	req := httptest.NewRequest("GET", "https://shop.example/x/b", nil)
	req.Header.Set("X-API-Key", secret)
	admitted, err := g.Admit(req)
	if err != nil {
		t.Fatal(err)
	}
	none, _ := g.Admit(nil)
	for _, rt := range bad {
		if err := g.Prepare(rt); err == nil {
			t.Errorf("Prepare took route %s", rt.Key)
		}
		if rt.Auth != handlers.Public {
			if err := g.Check(req, rt); err == nil {
				t.Errorf("Check admitted route %s", rt.Key)
			}
		}
		if admitted(rt) {
			t.Errorf("Admit admitted route %s", rt.Key)
		}
		if none(rt) {
			t.Errorf("Admit(nil) admitted route %s", rt.Key)
		}
	}
	// The same key still reaches a route that is right.
	ok := handlers.Route{Key: "a", Method: "GET", Prefix: "/x", Pattern: "/a", Surface: handlers.JSON, Auth: handlers.Permission, Permission: permOrdersManage, Label: lbl}
	if !admitted(ok) {
		t.Error("Admit refused a route the key may use")
	}
}

// A typed nil of another Perm type is refused, not dereferenced.
func TestGuardRefusesATypedNilOfAnotherPermType(t *testing.T) {
	keys, _ := newKeys(t)
	g := keyguard.New(keys, &owners{}, "X-API-Key")
	rt := handlers.Route{Key: "n", Method: "GET", Prefix: "/x", Pattern: "/n", Surface: handlers.JSON, Auth: handlers.Permission, Permission: (*nilKey)(nil), Label: lbl}
	if err := g.Prepare(rt); err == nil {
		t.Fatal("Prepare took a typed nil permission")
	}
}

// Valid calls in flight from one address aren't wrong keys: a supplier behind
// one address with more concurrent calls than the limit is not refused.
// Review of A18: reserve counted the calls being looked at as wrong tries.
func TestConcurrentValidKeysAreNotRefused(t *testing.T) {
	keys, _ := newKeys(t)
	store := &owners{held: map[auth.UserID]map[*access.Perm]bool{}}
	store.set("u1", permOrdersManage, true)
	_, secret, err := keys.CreateFor(context.Background(), "u1", "supplier", []*access.Perm{permOrdersManage})
	if err != nil {
		t.Fatal(err)
	}
	g := keyguard.New(keys, store, "X-API-Key", keyguard.Limit(10, time.Minute))
	rt := handlers.Route{Key: "orders", Method: "GET", Prefix: "/api", Pattern: "/orders", Surface: handlers.JSON, Auth: handlers.Permission, Permission: permOrdersManage, Label: lbl}
	var wg sync.WaitGroup
	var mu sync.Mutex
	refused := 0
	for i := 0; i < 19; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			req := httptest.NewRequest("GET", "https://shop.example/api/orders", nil)
			req.RemoteAddr = "192.0.2.60:1"
			req.Header.Set("X-API-Key", secret)
			if err := g.Check(req, rt); err != nil {
				mu.Lock()
				refused++
				mu.Unlock()
			}
		}()
	}
	wg.Wait()
	if refused != 0 {
		t.Errorf("%d of 19 concurrent calls with a valid key were refused", refused)
	}
}

// A request carrying a session and a key is refused: it would be judged as
// the key's while the handler saw the session's user (A13, dropped by A18).
func TestASessionAndAKeyTogetherAreRefused(t *testing.T) {
	keys, _ := newKeys(t)
	store := &owners{held: map[auth.UserID]map[*access.Perm]bool{}}
	store.set("u1", permOrdersManage, true)
	_, secret, err := keys.CreateFor(context.Background(), "u1", "supplier", []*access.Perm{permOrdersManage})
	if err != nil {
		t.Fatal(err)
	}
	g := keyguard.New(keys, store, "X-API-Key")
	rt := handlers.Route{Key: "orders", Method: "GET", Prefix: "/api", Pattern: "/orders", Surface: handlers.JSON, Auth: handlers.Permission, Permission: permOrdersManage, Label: lbl}

	kit := authtest.New(t, auth.WithPolicy(func(context.Context, auth.User) auth.Policy { return auth.Policy{AllowUnverified: true} }))
	kit.AddUser("sara", auth.User{ID: "u2", Name: "sara"}, "sara@toyshop.example")
	pw := "orange tiger juggles 47 lamps"
	if err := kit.Auth.SetPassword(context.Background(), "u2", pw); err != nil {
		t.Fatal(err)
	}
	f, err := kit.Auth.SignIn(context.Background(), "sara", auth.Cookie())
	if err != nil {
		t.Fatal(err)
	}
	if f, err = kit.Auth.Prove(context.Background(), f.Token, auth.Password(pw)); err != nil {
		t.Fatal(err)
	}
	res, err := kit.Auth.Finish(context.Background(), f.Token)
	if err != nil {
		t.Fatal(err)
	}
	rec := httptest.NewRecorder()
	res.Write(rec)
	var cookie *http.Cookie
	for _, c := range rec.Result().Cookies() {
		if c.Name == "__Host-session" {
			cookie = c
		}
	}
	if cookie == nil {
		t.Fatal("no session cookie")
	}

	var checked error
	var admitted bool
	handler := kit.Auth.Load(auth.Cookie())(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		checked = g.Check(r, rt)
		admit, _ := g.Admit(r)
		admitted = admit(rt)
	}))
	call := func(withSession bool) {
		req := httptest.NewRequest("GET", "https://shop.example/api/orders", nil)
		req.Header.Set("X-API-Key", secret)
		if withSession {
			req.AddCookie(cookie)
		}
		handler.ServeHTTP(httptest.NewRecorder(), req)
	}
	call(false)
	if checked != nil || !admitted {
		t.Fatalf("a key alone: check %v, admit %v", checked, admitted)
	}
	call(true)
	if code(checked) != code(keyguard.ErrBothCredentials) || admitted {
		t.Fatalf("a key and a session: check %v, admit %v", checked, admitted)
	}
}

// A key one keyguard admitted doesn't answer for another keyguard's Admit:
// the other's store never judged it.
func TestAnotherGuardsKeyDoesNotAnswerAdmit(t *testing.T) {
	keysA, _ := newKeys(t)
	keysB, _ := newKeys(t)
	store := &owners{held: map[auth.UserID]map[*access.Perm]bool{}}
	store.set("u1", permOrdersManage, true)
	_, secret, err := keysA.CreateFor(context.Background(), "u1", "script", []*access.Perm{permOrdersManage})
	if err != nil {
		t.Fatal(err)
	}
	ga := keyguard.New(keysA, store, "X-API-Key")
	gb := keyguard.New(keysB, store, "X-API-Key")
	rt := handlers.Route{Key: "orders", Method: "GET", Prefix: "/api", Pattern: "/orders", Surface: handlers.JSON, Auth: handlers.Permission, Permission: permOrdersManage, Label: lbl}
	req := httptest.NewRequest("GET", "https://shop.example/api/orders", nil)
	req.Header.Set("X-API-Key", secret)
	if err := ga.Check(req, rt); err != nil {
		t.Fatal(err)
	}
	admit, _ := gb.Admit(req)
	if admit(rt) {
		t.Fatal("a key from another guard's store was admitted")
	}
	admitA, _ := ga.Admit(req)
	if !admitA(rt) {
		t.Fatal("the guard's own key wasn't admitted")
	}
}
