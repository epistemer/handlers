package staleparams

import (
	"net/http"

	ar "toy/stale_params/adminroutes"
)

type H struct{}

//h:key events.show
//h:method GET
//h:path /events/{id}
//h:desc Event
func (h *H) EventsShow(w http.ResponseWriter, r *http.Request, id int64) error { return nil }

type guard struct{}

func (guard) Check() error { return nil }

var _ ar.Handler = (*H)(nil)

func mount(mux *http.ServeMux, h *H) {
	ar.Register(mux, h, guard{})
	_ = ar.EventsShow(int64(1))
	_ = ar.EventsEdit(int64(1))
	_ = ar.EventsOf("one")
}
