package authguard_test

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/epistemer/auth"
	"github.com/epistemer/auth/access"
	"github.com/epistemer/auth/apikey"
	"github.com/epistemer/errors"
	"github.com/epistemer/handlers"
	"github.com/epistemer/handlers/authguard"
	"github.com/epistemer/i18n"
	bolt "go.etcd.io/bbolt"
)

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

// A11: a route's Within window turns into auth.Within: a proof older than it
// is auth.ErrStale, and the route isn't admitted for ui's actions.
func TestWithinRefusesAStaleProof(t *testing.T) {
	env := newTestEnv(t)
	ctx := context.Background()
	grp, err := env.ac.CreateGroup(ctx, "Managers")
	if err != nil {
		t.Fatal(err)
	}
	if err := env.ac.Grant(ctx, grp.ID, permOrdersManage); err != nil {
		t.Fatal(err)
	}
	if err := env.ac.Join(ctx, "u1", grp.ID); err != nil {
		t.Fatal(err)
	}
	lbl := i18n.Key("test.within", "Route")
	routes := []handlers.Route{
		{Key: "plain", Method: "POST", Prefix: "/a", Pattern: "/plain", Surface: handlers.JSON, Auth: handlers.Permission, Permission: permOrdersManage, Label: lbl},
		{Key: "danger", Method: "POST", Prefix: "/a", Pattern: "/danger", Surface: handlers.JSON, Auth: handlers.Permission, Permission: permOrdersManage, Within: 5 * time.Minute, Label: lbl},
		{Key: "me", Method: "POST", Prefix: "/a", Pattern: "/me", Surface: handlers.JSON, Auth: handlers.Session, Within: 5 * time.Minute, Label: lbl},
	}
	g := authguard.New(env.kit.Auth, env.ac)
	mux := http.NewServeMux()
	m := handlers.NewMount(mux, routes, g, handlers.WithErrors(handlers.WriteJSON))
	for i := range routes {
		m.Handle(i, func(w http.ResponseWriter, r *http.Request) error { _, _ = io.WriteString(w, "ok"); return nil })
	}
	m.Done()
	handler := env.kit.Auth.Load(auth.Cookie())(mux)
	sara := env.signIn("sara", true)

	do := func(path string) (int, string) {
		req := httptest.NewRequest("POST", "https://shop.example/a"+path, nil)
		req.AddCookie(sara)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		return rec.Code, rec.Body.String()
	}
	admitted := func(rt handlers.Route) bool {
		req := httptest.NewRequest("POST", "https://shop.example/a", nil)
		req.AddCookie(sara)
		var ok bool
		h := env.kit.Auth.Load(auth.Cookie())(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
			admit, err := g.Admit(r)
			if err != nil {
				t.Fatal(err)
			}
			ok = admit(rt)
		}))
		h.ServeHTTP(httptest.NewRecorder(), req)
		return ok
	}

	// Fresh: every route admits.
	for _, p := range []string{"/plain", "/danger", "/me"} {
		if code, _ := do(p); code != 200 {
			t.Errorf("fresh %s = %d, want 200", p, code)
		}
	}
	if !admitted(routes[1]) || !admitted(routes[2]) {
		t.Error("a fresh proof isn't admitted for a Within route")
	}

	// Ten minutes later the proof is older than five: only routes with a
	// window refuse, with ErrStale, and aren't admitted.
	env.kit.Clock.Advance(10 * time.Minute)
	if code, _ := do("/plain"); code != 200 {
		t.Errorf("a route without a window refused an old proof: %d", code)
	}
	want := errors.Public(auth.ErrStale).K()
	for _, p := range []string{"/danger", "/me"} {
		code, body := do(p)
		if code != 403 || errorCode(t, body) != want {
			t.Errorf("stale %s = (%d, %s), want (403, %s)", p, code, body, want)
		}
	}
	if admitted(routes[1]) || admitted(routes[2]) {
		t.Error("a stale proof is admitted for a Within route")
	}
	if !admitted(routes[0]) {
		t.Error("a route without a window isn't admitted for an old proof")
	}
}

// A13: an API key admits a request to a permission route of the JSON surface,
// as its owner's permission and the key's scope both allow, and never
// anywhere else.
func TestAPIKeys(t *testing.T) {
	env := newTestEnv(t)
	ctx := context.Background()
	grp, err := env.ac.CreateGroup(ctx, "Managers")
	if err != nil {
		t.Fatal(err)
	}
	if err := env.ac.Grant(ctx, grp.ID, permOrdersManage); err != nil {
		t.Fatal(err)
	}
	if err := env.ac.Join(ctx, "u1", grp.ID); err != nil {
		t.Fatal(err)
	}
	kdb, err := bolt.Open(filepath.Join(t.TempDir(), "keys.db"), 0o600, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = kdb.Close() })
	now := time.Date(2026, 12, 2, 12, 0, 0, 0, time.UTC)
	keys, err := apikey.New(kdb, apikey.WithClock(func() time.Time { return now }))
	if err != nil {
		t.Fatal(err)
	}
	good, goodSecret, err := keys.CreateFor(ctx, "u1", "partner", []*access.Perm{permOrdersManage})
	if err != nil {
		t.Fatal(err)
	}
	_, otherSecret, err := keys.CreateFor(ctx, "u1", "reader", []*access.Perm{permOrdersCancel})
	if err != nil {
		t.Fatal(err)
	}
	revoked, revokedSecret, err := keys.CreateFor(ctx, "u1", "old", []*access.Perm{permOrdersManage})
	if err != nil {
		t.Fatal(err)
	}
	if err := keys.Revoke(ctx, revoked.ID); err != nil {
		t.Fatal(err)
	}
	// omar holds nothing: his key is worth nothing.
	_, omarSecret, err := keys.CreateFor(ctx, "u2", "omar's", []*access.Perm{permOrdersManage})
	if err != nil {
		t.Fatal(err)
	}

	lbl := i18n.Key("test.keys", "Route")
	routes := []handlers.Route{
		{Key: "open", Method: "GET", Prefix: "/api", Pattern: "/open", Surface: handlers.JSON, Auth: handlers.Public, Label: lbl},
		{Key: "me", Method: "GET", Prefix: "/api", Pattern: "/me", Surface: handlers.JSON, Auth: handlers.Session, Label: lbl},
		{Key: "orders", Method: "GET", Prefix: "/api", Pattern: "/orders", Surface: handlers.JSON, Auth: handlers.Permission, Permission: permOrdersManage, Label: lbl},
		{Key: "html.orders", Method: "GET", Prefix: "/api", Pattern: "/html-orders", Surface: handlers.HTML, Auth: handlers.Permission, Permission: permOrdersManage, Label: lbl},
		{Key: "danger", Method: "POST", Prefix: "/api", Pattern: "/danger", Surface: handlers.JSON, Auth: handlers.Permission, Permission: permOrdersManage, Within: time.Minute, Label: lbl},
	}
	clock := now
	g := authguard.New(env.kit.Auth, env.ac, authguard.WithAPIKeys(keys, "X-API-Key",
		authguard.KeyLimit(3, time.Minute), authguard.KeyClock(func() time.Time { return clock })))
	var seen auth.UserID
	mux := http.NewServeMux()
	m := handlers.NewMount(mux, routes, g, handlers.WithErrors(handlers.WriteJSON))
	for i := range routes {
		m.Handle(i, func(w http.ResponseWriter, r *http.Request) error {
			if k, ok := authguard.KeyFrom(r.Context()); ok {
				seen = k.Owner
			}
			_, _ = io.WriteString(w, "ok")
			return nil
		})
	}
	m.Done()
	handler := env.kit.Auth.Load(auth.Cookie())(mux)

	do := func(method, path, key string) (int, string) {
		seen = ""
		req := httptest.NewRequest(method, "https://shop.example/api"+path, nil)
		req.RemoteAddr = "203.0.113.7:4000"
		if key != "" {
			req.Header.Set("X-API-Key", key)
		}
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code >= 400 {
			return rec.Code, errorCode(t, rec.Body.String())
		}
		return rec.Code, rec.Body.String()
	}
	code := func(err error) string { return errors.Public(err).K() }

	t.Run("a good key", func(t *testing.T) {
		if c, body := do("GET", "/orders", goodSecret); c != 200 || body != "ok" {
			t.Fatalf("= (%d, %s), want 200", c, body)
		}
		if seen != "u1" {
			t.Errorf("the handler's key owner = %q, want u1", seen)
		}
		ks, err := keys.List(context.Background(), "u1")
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
	t.Run("a key's scope and its owner's permission both count", func(t *testing.T) {
		if c, e := do("GET", "/orders", otherSecret); c != 403 || e != code(auth.ErrForbidden) {
			t.Errorf("a key scoped to another permission = (%d, %s), want 403", c, e)
		}
		if c, e := do("GET", "/orders", omarSecret); c != 403 || e != code(auth.ErrForbidden) {
			t.Errorf("a key whose owner lacks the permission = (%d, %s), want 403", c, e)
		}
	})
	t.Run("a revoked or unknown key is 401", func(t *testing.T) {
		if c, e := do("GET", "/orders", revokedSecret); c != 401 || e != code(apikey.ErrInvalid) {
			t.Errorf("revoked = (%d, %s), want 401", c, e)
		}
	})
	t.Run("a key never reaches a session route, a page, or a window", func(t *testing.T) {
		if c, e := do("GET", "/me", goodSecret); c != 401 || e != code(auth.ErrNoSession) {
			t.Errorf("a key on a session route = (%d, %s), want 401 no session", c, e)
		}
		if c, e := do("GET", "/html-orders", goodSecret); c != 401 || e != code(auth.ErrNoSession) {
			t.Errorf("a key on a page = (%d, %s), want 401 no session", c, e)
		}
		if c, e := do("POST", "/danger", goodSecret); c != 403 || e != code(authguard.ErrNeedsPerson) {
			t.Errorf("a key on a route with a window = (%d, %s), want 403 needs a person", c, e)
		}
		if c, _ := do("GET", "/open", goodSecret); c != 200 {
			t.Errorf("a key sent to a public route = %d, want it ignored (200)", c)
		}
	})
	t.Run("the owner loses the permission", func(t *testing.T) {
		if err := env.ac.Leave(ctx, "u1", grp.ID); err != nil {
			t.Fatal(err)
		}
		if c, e := do("GET", "/orders", goodSecret); c != 403 || e != code(auth.ErrForbidden) {
			t.Errorf("after the owner lost it = (%d, %s), want 403", c, e)
		}
		if err := env.ac.Join(ctx, "u1", grp.ID); err != nil {
			t.Fatal(err)
		}
	})
	t.Run("Admit answers as the key's owner", func(t *testing.T) {
		req := httptest.NewRequest("GET", "https://shop.example/api/orders", nil)
		req.Header.Set("X-API-Key", goodSecret)
		admit, err := g.Admit(req)
		if err != nil {
			t.Fatal(err)
		}
		if !admit(routes[2]) || admit(routes[1]) || admit(routes[3]) || admit(routes[4]) {
			t.Errorf("Admit = orders %v, me %v, page %v, window %v; want true false false false",
				admit(routes[2]), admit(routes[1]), admit(routes[3]), admit(routes[4]))
		}
	})
	t.Run("too many wrong keys are refused, then forgiven", func(t *testing.T) {
		clock = clock.Add(2 * time.Minute) // the earlier subtests' wrong keys are forgiven
		for i := 0; i < 3; i++ {
			if c, _ := do("GET", "/orders", "ak_aaaaaaaa_"+goodSecret[len(goodSecret)-43:]); c != 401 {
				t.Fatalf("wrong key %d = %d, want 401", i, c)
			}
		}
		// The client is out of tries: even the right key is refused.
		if c, e := do("GET", "/orders", goodSecret); c != 429 || e != code(authguard.ErrTooManyKeys) {
			t.Fatalf("after three wrong keys = (%d, %s), want 429", c, e)
		}
		// Another client is unaffected.
		req := httptest.NewRequest("GET", "https://shop.example/api/orders", nil)
		req.RemoteAddr = "198.51.100.9:1234"
		req.Header.Set("X-API-Key", goodSecret)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code != 200 {
			t.Errorf("another client = %d, want 200", rec.Code)
		}
		clock = clock.Add(2 * time.Minute)
		if c, _ := do("GET", "/orders", goodSecret); c != 200 {
			t.Errorf("after the window = %d, want 200", c)
		}
	})
	t.Run("a store that can't answer is 503, not 401", func(t *testing.T) {
		_ = kdb.Close()
		if c, e := do("GET", "/orders", goodSecret); c != 503 || e != code(authguard.ErrKeyUnavailable) {
			t.Errorf("a closed store = (%d, %s), want 503", c, e)
		}
	})
}

func TestWithAPIKeysPanicsOnNil(t *testing.T) {
	assertPanics(t, "nil store", func() { authguard.WithAPIKeys(nil, "X-API-Key") })
	assertPanics(t, "empty header", func() { authguard.WithAPIKeys(&apikey.Store{}, "") })
}

// Review 0014: the key guard's edges.
func TestAPIKeyEdges(t *testing.T) {
	env := newTestEnv(t)
	ctx := context.Background()
	grp, err := env.ac.CreateGroup(ctx, "Managers")
	if err != nil {
		t.Fatal(err)
	}
	if err := env.ac.Grant(ctx, grp.ID, permOrdersManage); err != nil {
		t.Fatal(err)
	}
	if err := env.ac.Join(ctx, "u1", grp.ID); err != nil {
		t.Fatal(err)
	}
	kdb, err := bolt.Open(filepath.Join(t.TempDir(), "keys.db"), 0o600, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = kdb.Close() })
	keys, err := apikey.New(kdb)
	if err != nil {
		t.Fatal(err)
	}
	_, secret, err := keys.CreateFor(ctx, "u1", "partner", []*access.Perm{permOrdersManage})
	if err != nil {
		t.Fatal(err)
	}
	lbl := i18n.Key("test.edges", "Route")
	routes := []handlers.Route{
		{Key: "orders", Method: "GET", Prefix: "/api", Pattern: "/orders", Surface: handlers.JSON, Auth: handlers.Permission, Permission: permOrdersManage, Label: lbl},
		{Key: "danger", Method: "POST", Prefix: "/api", Pattern: "/danger", Surface: handlers.JSON, Auth: handlers.Permission, Permission: permOrdersManage, Within: time.Minute, Label: lbl},
	}
	g := authguard.New(env.kit.Auth, env.ac, authguard.WithAPIKeys(keys, "x-api-key", authguard.KeyLimit(5, time.Minute)))
	mux := http.NewServeMux()
	m := handlers.NewMount(mux, routes, g, handlers.WithErrors(handlers.WriteJSON))
	for i := range routes {
		m.Handle(i, func(w http.ResponseWriter, r *http.Request) error { _, _ = io.WriteString(w, "ok"); return nil })
	}
	m.Done()
	handler := env.kit.Auth.Load(auth.Cookie())(mux)
	code := func(err error) string { return errors.Public(err).K() }
	do := func(method, path, remote string, hdr http.Header, c *http.Cookie) (int, string) {
		req := httptest.NewRequest(method, "https://shop.example/api"+path, nil)
		req.RemoteAddr = remote
		for k, vs := range hdr {
			for _, v := range vs {
				req.Header.Add(k, v)
			}
		}
		if c != nil {
			req.AddCookie(c)
		}
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code >= 400 {
			return rec.Code, errorCode(t, rec.Body.String())
		}
		return rec.Code, rec.Body.String()
	}

	t.Run("a session and a key together are refused", func(t *testing.T) {
		sara := env.signIn("sara", true)
		if c, e := do("GET", "/orders", "192.0.2.1:1", http.Header{"X-Api-Key": {secret}}, sara); c != 400 || e != code(authguard.ErrBothCredentials) {
			t.Errorf("= (%d, %s), want 400 both credentials", c, e)
		}
	})
	t.Run("a blank or repeated header is a wrong key, not a fallback to a session", func(t *testing.T) {
		sara := env.signIn("sara", true)
		if c, e := do("GET", "/orders", "192.0.2.2:1", http.Header{"X-Api-Key": {""}}, nil); c != 401 || e != code(apikey.ErrInvalid) {
			t.Errorf("blank = (%d, %s), want 401", c, e)
		}
		if c, e := do("GET", "/orders", "192.0.2.3:1", http.Header{"X-Api-Key": {secret, secret}}, nil); c != 401 || e != code(apikey.ErrInvalid) {
			t.Errorf("two values = (%d, %s), want 401", c, e)
		}
		// The session alone still works: the header is what makes it a key's request.
		if c, _ := do("GET", "/orders", "192.0.2.4:1", nil, sara); c != 200 {
			t.Errorf("a session alone = %d, want 200", c)
		}
	})
	t.Run("a route with a window says so before it looks at the key", func(t *testing.T) {
		if c, e := do("POST", "/danger", "192.0.2.5:1", http.Header{"X-Api-Key": {"ak_nonsense"}}, nil); c != 403 || e != code(authguard.ErrNeedsPerson) {
			t.Errorf("a wrong key on a window route = (%d, %s), want 403 needs a person: no probing there", c, e)
		}
	})
	t.Run("a burst of concurrent wrong keys is bounded by the limit", func(t *testing.T) {
		var wg sync.WaitGroup
		var mu sync.Mutex
		codes := map[int]int{}
		for i := 0; i < 100; i++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				c, _ := do("GET", "/orders", "192.0.2.50:1", http.Header{"X-Api-Key": {"ak_nonsense_nonsense"}}, nil)
				mu.Lock()
				codes[c]++
				mu.Unlock()
			}()
		}
		wg.Wait()
		if codes[401] > 5 {
			t.Errorf("%d wrong keys were looked at with a limit of 5 (codes %v)", codes[401], codes)
		}
		if codes[429] < 95 {
			t.Errorf("only %d of 100 were refused as too many (codes %v)", codes[429], codes)
		}
	})
	t.Run("a bad window is refused at Prepare", func(t *testing.T) {
		for _, rt := range []handlers.Route{
			{Key: "k", Auth: handlers.Session, Within: -time.Second},
			{Key: "k", Auth: handlers.Public, Within: time.Minute},
		} {
			if err := g.Prepare(rt); err == nil {
				t.Errorf("Prepare accepted %+v", rt)
			}
		}
	})
	t.Run("options are validated when the guard is built", func(t *testing.T) {
		assertPanics(t, "a limit without a window", func() {
			authguard.WithAPIKeys(keys, "X-API-Key", authguard.KeyLimit(3, 0))(nil)
		})
		assertPanics(t, "a header with a space", func() { authguard.WithAPIKeys(keys, "X API Key") })
		assertPanics(t, "a header with a newline", func() { authguard.WithAPIKeys(keys, "X-API-Key\n") })
	})
}
