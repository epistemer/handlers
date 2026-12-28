package adminroutes

import "net/http"

type Handler interface {
	EventsRemove(w http.ResponseWriter, r *http.Request, id int64) error
	EventsShow(w http.ResponseWriter, r *http.Request) error
}

type Guard interface{ Check() error }

func Register(mux *http.ServeMux, h Handler, g Guard) {}

func EventsShow() string { return "/events" }

func EventsEdit(id int64, tab string) string { return "/events/edit" }

func EventsOf(id int64) string { return "/events/of" }
