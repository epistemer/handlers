package authguard_test

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"github.com/epistemer/auth"
	"github.com/epistemer/auth/access"
	"github.com/epistemer/auth/apikey"
	"github.com/epistemer/handlers"
	"github.com/epistemer/handlers/authguard"
	"github.com/epistemer/i18n"
	bolt "go.etcd.io/bbolt"
)

// held is a permission store that isn't auth/access's, as auth/accesspg's
// Pooled isn't: who holds what, by user ID.
type held map[auth.UserID]map[*access.Perm]bool

func (h held) Check(_ context.Context, id auth.UserID, p *access.Perm) error {
	if h[id][p] {
		return nil
	}
	return auth.ErrForbidden
}

type heldReq struct {
	h held
	p *access.Perm
}

func (r heldReq) Check(ctx context.Context, s *auth.Session) error {
	if s == nil {
		return auth.ErrNoSession
	}
	if !s.Verified {
		return auth.ErrNotVerified
	}
	return r.h.Check(ctx, s.User, r.p)
}

func (h held) Can(p *access.Perm) auth.Requirement { return heldReq{h, p} }

// A14: the guard asks any Permissions, for a session and for a key's owner.
func TestAnotherPermissionStore(t *testing.T) {
	env := newTestEnv(t)
	ctx := context.Background()
	store := held{"u1": {permOrdersManage: true}}

	kdb, err := bolt.Open(filepath.Join(t.TempDir(), "keys.db"), 0o600, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = kdb.Close() })
	keys, err := apikey.New(kdb)
	if err != nil {
		t.Fatal(err)
	}
	_, saraKey, err := keys.CreateFor(ctx, "u1", "sara's", []*access.Perm{permOrdersManage})
	if err != nil {
		t.Fatal(err)
	}
	_, omarKey, err := keys.CreateFor(ctx, "u2", "omar's", []*access.Perm{permOrdersManage})
	if err != nil {
		t.Fatal(err)
	}

	lbl := i18n.Key("test.store", "Route")
	routes := []handlers.Route{
		{Key: "orders", Method: "GET", Prefix: "/api", Pattern: "/orders", Surface: handlers.JSON, Auth: handlers.Permission, Permission: permOrdersManage, Label: lbl},
	}
	g := authguard.New(env.kit.Auth, store, authguard.WithAPIKeys(keys, "X-API-Key"))
	mux := http.NewServeMux()
	m := handlers.NewMount(mux, routes, g, handlers.WithErrors(handlers.WriteJSON))
	m.Handle(0, func(w http.ResponseWriter, r *http.Request) error {
		_, _ = io.WriteString(w, "ok")
		return nil
	})
	m.Done()
	handler := env.kit.Auth.Load(auth.Cookie())(mux)

	do := func(key string, c *http.Cookie) int {
		req := httptest.NewRequest("GET", "https://shop.example/api/orders", nil)
		if key != "" {
			req.Header.Set("X-API-Key", key)
		}
		if c != nil {
			req.AddCookie(c)
		}
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		return rec.Code
	}
	if code := do(saraKey, nil); code != http.StatusOK {
		t.Errorf("a key whose owner the store says holds it: %d", code)
	}
	if code := do(omarKey, nil); code != http.StatusForbidden {
		t.Errorf("a key whose owner the store says doesn't: %d", code)
	}
	if code := do("", env.signIn("sara", true)); code != http.StatusOK {
		t.Errorf("a verified session of a holder: %d", code)
	}
	if code := do("", env.signIn("omar", true)); code != http.StatusForbidden {
		t.Errorf("a verified session of someone else: %d", code)
	}
}

// ptrStore is a permission store a pointer stands for, as accesspg's is.
type ptrStore struct{ held }

func TestNewPanicsOnATypedNilAccess(t *testing.T) {
	env := newTestEnv(t)
	var ac *access.Access
	assertPanics(t, "typed nil access", func() { authguard.New(env.kit.Auth, ac) })
	var ps *ptrStore
	assertPanics(t, "typed nil of another store", func() { authguard.New(env.kit.Auth, ps) })
	var m held
	assertPanics(t, "nil map store", func() { authguard.New(env.kit.Auth, m) })
}

// nilKey is a handlers.Perm whose Key dereferences its receiver.
type nilKey struct{ key string }

func (n *nilKey) Key() string { return n.key }

// A route that Mount would stop at (a permission on a session or public
// route, or none on a permission route) is refused by the guard too: Admit
// is reached by Table.Search without Mount. Review of A15.
func TestGuardRefusesWhatMountPanicsOn(t *testing.T) {
	env := newTestEnv(t)
	g := authguard.New(env.kit.Auth, held{"u1": {permOrdersManage: true}})
	lbl := i18n.Key("test.mismatch", "Route")
	bad := []handlers.Route{
		{Key: "a", Method: "GET", Prefix: "/x", Pattern: "/a", Surface: handlers.HTML, Auth: handlers.Session, Permission: permOrdersManage, Label: lbl},
		{Key: "b", Method: "GET", Prefix: "/x", Pattern: "/b", Surface: handlers.HTML, Auth: handlers.Public, Permission: permOrdersManage, Label: lbl},
		{Key: "c", Method: "GET", Prefix: "/x", Pattern: "/c", Surface: handlers.HTML, Auth: handlers.Permission, Label: lbl},
	}
	req := httptest.NewRequest("GET", "https://shop.example/x/a", nil)
	req.AddCookie(env.signIn("sara", true))
	var admitted func(handlers.Route) bool
	handler := env.kit.Auth.Load(auth.Cookie())(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		admitted, _ = g.Admit(r)
	}))
	handler.ServeHTTP(httptest.NewRecorder(), req)
	for _, rt := range bad {
		if err := g.Prepare(rt); err == nil {
			t.Errorf("Prepare took route %s", rt.Key)
		}
		if rt.Auth != handlers.Public {
			if err := g.Check(req, rt); err == nil {
				t.Errorf("Check admitted route %s", rt.Key)
			}
		}
		if admitted != nil && admitted(rt) {
			t.Errorf("Admit admitted route %s", rt.Key)
		}
	}
}

// A typed nil of another Perm type is refused, not dereferenced.
func TestGuardRefusesATypedNilOfAnotherPermType(t *testing.T) {
	env := newTestEnv(t)
	g := authguard.New(env.kit.Auth, held{})
	rt := handlers.Route{Key: "n", Method: "GET", Prefix: "/x", Pattern: "/n", Surface: handlers.HTML, Auth: handlers.Permission, Permission: (*nilKey)(nil), Label: i18n.Key("test.nilkey", "Route")}
	if err := g.Prepare(rt); err == nil {
		t.Fatal("Prepare took a typed nil permission")
	}
}
