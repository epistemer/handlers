package stalerealerror

import (
	"net/http"

	"toy/stale_real_error/adminroutes"
)

type H struct{}

//h:key events.show
//h:method GET
//h:path /events
//h:desc Events
func (h *H) EventsShow(w http.ResponseWriter, r *http.Request) error { return nil }

type guard struct{}

func mount(mux *http.ServeMux, h *H) { adminroutes.Register(mux, h, guard{}) }
