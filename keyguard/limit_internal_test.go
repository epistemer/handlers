package keyguard

import (
	"net/http/httptest"
	"testing"
	"time"
)

// The limiter's own rules, with keys held in flight by not settling them.
func testLimiter(limit int, now *time.Time) *guard {
	return &guard{
		limit: limit, per: time.Minute, tries: map[string]*window{},
		now:    func() time.Time { return *now },
		client: remoteHost,
	}
}

func TestKeysInFlightAreBoundedButNotWrong(t *testing.T) {
	now := time.Unix(1000, 0)
	g := testLimiter(5, &now)
	r := httptest.NewRequest("GET", "https://shop.example/", nil)
	for i := 0; i < 5*burst; i++ {
		if _, ok := g.reserve(r); !ok {
			t.Fatalf("call %d in flight was refused with no wrong key", i+1)
		}
	}
	if _, ok := g.reserve(r); ok {
		t.Fatal("more than the burst in flight")
	}
}

// A new window used to start from an empty record: a second burst went in
// beside the first, and the first one's wrong keys were counted nowhere.
func TestANewWindowKeepsTheKeysInFlight(t *testing.T) {
	now := time.Unix(1000, 0)
	g := testLimiter(5, &now)
	r := httptest.NewRequest("GET", "https://shop.example/", nil)
	var held []*window
	for i := 0; i < 5*burst; i++ {
		w, _ := g.reserve(r)
		held = append(held, w)
	}
	now = now.Add(time.Minute)
	if _, ok := g.reserve(r); ok {
		t.Fatal("the new window let a second burst in")
	}
	for _, w := range held {
		g.settle(w, true)
	}
	if !g.blocked(r) {
		t.Fatal("the wrong keys that finished in the new window weren't counted")
	}
}

// The wrong keys finish after the window ended and before any other request.
func TestWrongKeysThatFinishLateStillCount(t *testing.T) {
	now := time.Unix(1000, 0)
	g := testLimiter(5, &now)
	r := httptest.NewRequest("GET", "https://shop.example/", nil)
	var held []*window
	for i := 0; i < 5*burst; i++ {
		w, _ := g.reserve(r)
		held = append(held, w)
	}
	now = now.Add(time.Minute + time.Second)
	for _, w := range held {
		g.settle(w, true)
	}
	if _, ok := g.reserve(r); ok {
		t.Fatal("wrong keys that finished after the window ended were forgotten")
	}
}
