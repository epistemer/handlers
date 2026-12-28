package staleothercall

import (
	"net/http"

	"toy/stale_other_call/adminroutes"
)

type H struct{}

//h:key events.show
//h:method GET
//h:path /events
//h:desc Events
func (h *H) EventsShow(w http.ResponseWriter, r *http.Request) error { return nil }

func add(a, b int) int { return a + b }

func mount(h *H) (string, int) { return adminroutes.EventsShow(), add(1) }
