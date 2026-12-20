package handlerstest_test

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/epistemer/errors"
	"github.com/epistemer/handlers"
	"github.com/epistemer/handlers/handlerstest"
)

var (
	_ handlers.Guard = handlerstest.Guard{}
	_ handlers.Guard = (*handlerstest.Guard)(nil)
)

type recordingTB struct {
	testing.TB
	errs []string
}

func (r *recordingTB) Helper() {}

func (r *recordingTB) Errorf(format string, args ...any) {
	r.errs = append(r.errs, fmt.Sprintf(format, args...))
}

func assertPanics(t *testing.T, name string, fn func()) {
	t.Helper()
	defer func() {
		if recover() == nil {
			t.Fatalf("%s: expected panic, got none", name)
		}
	}()
	fn()
}

func TestGuardErrorsAndStatuses(t *testing.T) {
	if got := errors.Public(handlerstest.ErrNoSession).K(); got != "errors.handlerstest.no_session" {
		t.Errorf("ErrNoSession key = %q", got)
	}
	if got := errors.KindOf(handlerstest.ErrNoSession); got != errors.Unauthenticated {
		t.Errorf("ErrNoSession kind = %v, want Unauthenticated", got)
	}
	if got := handlers.Status(handlerstest.ErrNoSession); got != http.StatusUnauthorized {
		t.Errorf("ErrNoSession status = %d, want 401", got)
	}

	if got := errors.Public(handlerstest.ErrForbidden).K(); got != "errors.handlerstest.forbidden" {
		t.Errorf("ErrForbidden key = %q", got)
	}
	if got := errors.KindOf(handlerstest.ErrForbidden); got != errors.Forbidden {
		t.Errorf("ErrForbidden kind = %v, want Forbidden", got)
	}
	if got := handlers.Status(handlerstest.ErrForbidden); got != http.StatusForbidden {
		t.Errorf("ErrForbidden status = %d, want 403", got)
	}
}

func TestGuardPrepareCheckAdmit(t *testing.T) {
	pub := handlers.Route{Key: "home", Auth: handlers.Public}
	sess := handlers.Route{Key: "orders.list", Auth: handlers.Session}
	perm := handlers.Route{Key: "orders.detail", Auth: handlers.Permission, Permission: permOf("orders.manage")}
	otherPerm := handlers.Route{Key: "users.edit", Auth: handlers.Permission, Permission: permOf("users.manage")}
	bad := handlers.Route{Key: "bad", Auth: handlers.Auth(99)}

	req := httptest.NewRequest("GET", "/", nil)

	t.Run("no session", func(t *testing.T) {
		g := handlerstest.Guard{Granted: map[handlers.Perm]bool{permOf("orders.manage"): true}}
		for _, rt := range []handlers.Route{pub, sess, perm} {
			if err := g.Prepare(rt); err != nil {
				t.Errorf("Prepare(%s) = %v", rt.Key, err)
			}
		}
		if err := g.Check(req, pub); err != nil {
			t.Errorf("Check(pub) = %v", err)
		}
		if err := g.Check(req, sess); !errors.Is(err, handlerstest.ErrNoSession) {
			t.Errorf("Check(sess) = %v, want ErrNoSession", err)
		}
		if err := g.Check(req, perm); !errors.Is(err, handlerstest.ErrNoSession) {
			t.Errorf("Check(perm) = %v, want ErrNoSession", err)
		}

		admit, err := g.Admit(req)
		if err != nil {
			t.Fatalf("Admit err = %v", err)
		}
		if !admit(pub) || admit(sess) || admit(perm) {
			t.Errorf("Admit results = (%v, %v, %v), want (true, false, false)", admit(pub), admit(sess), admit(perm))
		}
	})

	t.Run("session with partial permissions", func(t *testing.T) {
		g := handlerstest.Guard{
			Session: true,
			Granted: map[handlers.Perm]bool{permOf("orders.manage"): true},
		}
		if err := g.Check(req, sess); err != nil {
			t.Errorf("Check(sess) = %v", err)
		}
		if err := g.Check(req, perm); err != nil {
			t.Errorf("Check(perm) = %v", err)
		}
		if err := g.Check(req, otherPerm); !errors.Is(err, handlerstest.ErrForbidden) {
			t.Errorf("Check(otherPerm) = %v, want ErrForbidden", err)
		}

		admit, err := g.Admit(req)
		if err != nil {
			t.Fatalf("Admit err = %v", err)
		}
		if !admit(pub) || !admit(sess) || !admit(perm) || admit(otherPerm) {
			t.Errorf("Admit results = (%v, %v, %v, %v)", admit(pub), admit(sess), admit(perm), admit(otherPerm))
		}
	})

	t.Run("unknown auth panics per §12.2", func(t *testing.T) {
		g := handlerstest.Guard{Session: true}
		assertPanics(t, "Prepare unknown auth", func() { _ = g.Prepare(bad) })
		assertPanics(t, "Check unknown auth", func() { _ = g.Check(req, bad) })
		admit, err := g.Admit(req)
		if err != nil {
			t.Fatalf("Admit err = %v", err)
		}
		assertPanics(t, "Admit unknown auth", func() { _ = admit(bad) })
	})
}

func TestAssertPublic(t *testing.T) {
	routes := []handlers.Route{
		{Key: "home", Auth: handlers.Public},
		{Key: "orders.list", Auth: handlers.Session},
		{Key: "health", Auth: handlers.Public},
		{Key: "orders.edit", Auth: handlers.Permission, Permission: permOf("orders.manage")},
	}

	t.Run("exact match in any order", func(t *testing.T) {
		rec := &recordingTB{TB: t}
		handlerstest.AssertPublic(rec, routes, "health", "home")
		if len(rec.errs) != 0 {
			t.Errorf("unexpected errors: %v", rec.errs)
		}
	})

	t.Run("empty match", func(t *testing.T) {
		rec := &recordingTB{TB: t}
		handlerstest.AssertPublic(rec, []handlers.Route{{Key: "orders.list", Auth: handlers.Session}})
		if len(rec.errs) != 0 {
			t.Errorf("unexpected errors: %v", rec.errs)
		}
	})

	t.Run("unexpected and missing public routes", func(t *testing.T) {
		rec := &recordingTB{TB: t}
		handlerstest.AssertPublic(rec, routes, "home", "admin.secret")
		if len(rec.errs) != 1 {
			t.Fatalf("expected 1 error, got %v", rec.errs)
		}
		msg := rec.errs[0]
		if !strings.Contains(msg, "health") || !strings.Contains(msg, "admin.secret") {
			t.Errorf("error message %q did not list both unexpected (health) and missing (admin.secret)", msg)
		}
	})

	t.Run("unknown auth panics per §12.2", func(t *testing.T) {
		assertPanics(t, "AssertPublic unknown auth", func() {
			handlerstest.AssertPublic(&recordingTB{TB: t}, []handlers.Route{{Key: "x", Auth: handlers.Auth(99)}})
		})
	})
}

// A11: a route with a Within window refuses a proof older than it, as
// authguard does with auth.handlerstest.ErrStale.
func TestGuardWithin(t *testing.T) {
	rt := handlers.Route{Key: "danger", Auth: handlers.Permission, Permission: permOf("danger"), Within: 5 * time.Minute}
	plain := handlers.Route{Key: "plain", Auth: handlers.Permission, Permission: permOf("danger")}
	g := handlerstest.Guard{Session: true, Granted: map[handlers.Perm]bool{permOf("danger"): true}, ProofAge: time.Minute}
	if err := g.Check(nil, rt); err != nil {
		t.Fatalf("a fresh proof: %v", err)
	}
	g.ProofAge = 10 * time.Minute
	if err := g.Check(nil, rt); !errors.Is(err, handlerstest.ErrStale) {
		t.Fatalf("a stale proof = %v, want handlerstest.ErrStale", err)
	}
	if got := errors.KindOf(handlerstest.ErrStale); got != errors.Forbidden {
		t.Errorf("handlerstest.ErrStale kind = %v, want forbidden", got)
	}
	if err := g.Check(nil, plain); err != nil {
		t.Fatalf("a route without a window asks no freshness: %v", err)
	}
	admit, err := g.Admit(nil)
	if err != nil || admit(rt) || !admit(plain) {
		t.Fatalf("Admit = (%v, %v), want the windowed route refused", admit(rt), err)
	}
	g.Session = false
	if err := g.Check(nil, rt); !errors.Is(err, handlerstest.ErrNoSession) {
		t.Fatalf("no session = %v, want handlerstest.ErrNoSession first", err)
	}
}

// A11: the fake refuses, at Prepare, a window no real guard would judge.
func TestGuardPrepareRefusesAnInvalidWithin(t *testing.T) {
	g := handlerstest.Guard{Session: true}
	for name, rt := range map[string]handlers.Route{
		"negative":  {Key: "k", Auth: handlers.Session, Within: -time.Second},
		"too long":  {Key: "k", Auth: handlers.Session, Within: 25 * time.Hour},
		"on public": {Key: "k", Auth: handlers.Public, Within: time.Minute},
	} {
		if err := g.Prepare(rt); err == nil {
			t.Errorf("%s: Prepare accepted %+v", name, rt)
		}
	}
	if err := g.Prepare(handlers.Route{Key: "k", Auth: handlers.Session, Within: time.Minute}); err != nil {
		t.Errorf("a valid window: %v", err)
	}
}

// perms holds one permission per key, so a route table and Granted written
// by hand share the value (A15).
var (
	permsMu sync.Mutex
	perms   = map[string]handlers.Perm{}
)

func permOf(key string) handlers.Perm {
	permsMu.Lock()
	defer permsMu.Unlock()
	p, ok := perms[key]
	if !ok {
		p = handlerstest.Perm(key)
		perms[key] = p
	}
	return p
}
