package authguard_test

import (
	"context"
	"strings"
	"testing"

	"github.com/epistemer/auth"
	"github.com/epistemer/auth/access"

	"github.com/epistemer/handlers/authguard/authguardtest"
)

// A16: auth/access's own store passes the shared store test.
func TestAccessPassesTheStoreTest(t *testing.T) {
	env := newTestEnv(t)
	ctx := context.Background()
	g, err := env.ac.CreateGroup(ctx, "Order desk")
	if err != nil {
		t.Fatal(err)
	}
	if err := env.ac.Grant(ctx, g.ID, permOrdersManage); err != nil {
		t.Fatal(err)
	}
	for _, u := range []auth.UserID{"u1", "key:1"} {
		if err := env.ac.Join(ctx, u, g.ID); err != nil {
			t.Fatal(err)
		}
	}
	authguardtest.Run(t, authguardtest.Store{
		Permissions: env.ac,
		Held:        permOrdersManage,
		NotHeld:     permOrdersCancel,
		Holder:      "u1",
		KeyOwner:    "key:1",
		Nobody:      "u2",
		Revoke: func() error {
			for _, u := range []auth.UserID{"u1", "key:1"} {
				if err := env.ac.Leave(ctx, u, g.ID); err != nil {
					return err
				}
			}
			return nil
		},
	})
}

// A16: a store that answers sessions and keys from two places passes it
// too, as zaynpay's does.
func TestTwoPlaceStorePassesTheStoreTest(t *testing.T) {
	sessions := held{"u1": {permOrdersManage: true}}
	keys := held{"agent:1": {permOrdersManage: true}}
	authguardtest.Run(t, authguardtest.Store{
		Permissions: twoPlaces{sessions: sessions, keys: keys},
		Held:        permOrdersManage,
		NotHeld:     permOrdersCancel,
		Holder:      "u1",
		KeyOwner:    "agent:1",
		Nobody:      "u2",
		Revoke: func() error {
			delete(sessions, "u1")
			delete(keys, "agent:1")
			return nil
		},
		Unavailable: func() context.Context {
			ctx, cancel := context.WithCancel(context.Background())
			cancel()
			return ctx
		},
	})
}

// twoPlaces answers sessions from one map and keys from another, and a
// cancelled context as a database would.
type twoPlaces struct{ sessions, keys held }

func (s twoPlaces) Can(p *access.Perm) auth.Requirement { return downReq{heldReq{s.sessions, p}} }

func (s twoPlaces) Check(ctx context.Context, id auth.UserID, p *access.Perm) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	return s.keys.Check(ctx, id, p)
}

type downReq struct{ heldReq }

func (r downReq) Check(ctx context.Context, sess *auth.Session) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	return r.heldReq.Check(ctx, sess)
}

// The shared test fails a store that answers an undeclared handle, one that
// keeps a taken-away permission, and one that turns an outage into a
// refusal or an allowance: each case of Problems is reached.
func TestStoreTestCatchesBadStores(t *testing.T) {
	for _, tc := range []struct {
		name, want string
		store      authguardtest.Store
	}{
		{"answers by key", "key: its owner, an undeclared handle", authguardtest.Store{
			Permissions: byKey{held{"u1": {permOrdersManage: true}}}, Held: permOrdersManage, NotHeld: permOrdersCancel,
			KeyOwner: "u1", Nobody: "u2",
		}},
		{"stale", "key: an owner after the permission was taken away", authguardtest.Store{
			Permissions: held{"u1": {permOrdersManage: true}}, Held: permOrdersManage, NotHeld: permOrdersCancel,
			KeyOwner: "u1", Nobody: "u2", Revoke: func() error { return nil },
		}},
		{"outage as allowed", "key: while the store can't answer", authguardtest.Store{
			Permissions: held{"u1": {permOrdersManage: true}}, Held: permOrdersManage, NotHeld: permOrdersCancel,
			KeyOwner: "u1", Nobody: "u2",
			Unavailable: func() context.Context {
				ctx, cancel := context.WithCancel(context.Background())
				cancel()
				return ctx
			},
		}},
	} {
		ps := authguardtest.Problems(tc.store)
		if len(ps) != 1 || !strings.HasPrefix(ps[0], tc.want) {
			t.Errorf("%s: the store test found %q, want only %q", tc.name, ps, tc.want)
		}
	}
}

// byKey answers by the permission's key, so a copied handle passes.
type byKey struct{ h held }

func (b byKey) Can(p *access.Perm) auth.Requirement { return heldReq{b.h, p} }

func (b byKey) Check(_ context.Context, id auth.UserID, p *access.Perm) error {
	for q := range b.h[id] {
		if q.Key() == p.Key() {
			return nil
		}
	}
	return auth.ErrForbidden
}
