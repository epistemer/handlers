package authguard_test

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/epistemer/auth"
	"github.com/epistemer/errors"
	"github.com/epistemer/handlers"
	"github.com/epistemer/handlers/authguard"
	"github.com/epistemer/i18n"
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
