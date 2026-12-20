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
