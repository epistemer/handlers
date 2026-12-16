package perm_import_own_routes

import (
	"net/http"

	"toy/perm_import_own_routes/ownroutes"
)

type H struct{}

//h:key orders.list
//h:method GET
//h:path /orders
//h:desc List orders
//h:perm PermOrdersList from ownroutes
func (h *H) List(w http.ResponseWriter, r *http.Request) error {
	_ = ownroutes.PermOrdersList
	return nil
}
