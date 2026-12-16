package handlers_test

import (
	"net/http"
	"testing"
	"time"

	"github.com/epistemer/handlers"
	"github.com/epistemer/handlers/handlerstest"
)

// A11: a route table asking for a freshness no guard can judge is stopped at
// registration, never quietly dropped.
func TestMountRefusesAnInvalidWithin(t *testing.T) {
	for name, rt := range map[string]handlers.Route{
		"negative":  {Key: "k", Method: "POST", Pattern: "/k", Auth: handlers.Session, Within: -time.Second},
		"too long":  {Key: "k", Method: "POST", Pattern: "/k", Auth: handlers.Session, Within: 25 * time.Hour},
		"fraction":  {Key: "k", Method: "POST", Pattern: "/k", Auth: handlers.Session, Within: 1500 * time.Millisecond},
		"on public": {Key: "k", Method: "POST", Pattern: "/k", Auth: handlers.Public, Within: time.Minute},
	} {
		t.Run(name, func(t *testing.T) {
			defer func() {
				if recover() == nil {
					t.Fatal("registration didn't panic")
				}
			}()
			m := handlers.NewMount(http.NewServeMux(), []handlers.Route{rt}, handlerstest.Guard{})
			m.Handle(0, func(http.ResponseWriter, *http.Request) error { return nil })
		})
	}
}

// A14: a Permission route carries its permission, and no other route
// carries one; a table that breaks this is stopped at registration.
func TestMountRefusesAMissingOrStrayPermission(t *testing.T) {
	p := permOf("orders.manage")
	for name, rt := range map[string]handlers.Route{
		"permission without one": {Key: "k", Method: "GET", Pattern: "/k", Auth: handlers.Permission},
		"session with one":       {Key: "k", Method: "GET", Pattern: "/k", Auth: handlers.Session, Permission: p},
		"public with one":        {Key: "k", Method: "GET", Pattern: "/k", Auth: handlers.Public, Permission: p},
	} {
		t.Run(name, func(t *testing.T) {
			defer func() {
				if recover() == nil {
					t.Fatal("registration didn't panic")
				}
			}()
			m := handlers.NewMount(http.NewServeMux(), []handlers.Route{rt}, handlerstest.Guard{})
			m.Handle(0, func(http.ResponseWriter, *http.Request) error { return nil })
		})
	}
}
