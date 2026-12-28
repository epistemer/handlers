package stalerenamed

import (
	"net/http"

	"toy/stale_renamed/adminroutes"
)

type H struct{}

//h:key events.delete
//h:method POST
//h:path /events/{id}/delete
//h:desc Delete event
func (h *H) EventsDelete(w http.ResponseWriter, r *http.Request, id int64) error { return nil }

//h:key events.show
//h:method GET
//h:path /events
//h:desc Events
func (h *H) EventsShow(w http.ResponseWriter, r *http.Request) error { return nil }

type guard struct{}

func (guard) Check() error { return nil }

var _ adminroutes.Handler = (*H)(nil)

func mount(mux *http.ServeMux, h *H) { adminroutes.Register(mux, h, guard{}) }
