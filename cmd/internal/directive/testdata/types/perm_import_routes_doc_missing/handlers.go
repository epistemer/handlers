package perm_import_routes_doc_missing

import (
	"net/http"

	"toy/ext/shoproutes"
)

type H struct{}

//h:key orders.export
//h:method GET
//h:path /orders/export
//h:desc Export orders
//h:perm PermOrdersGone from shoproutes
func (h *H) Export(w http.ResponseWriter, r *http.Request) error {
	shoproutes.Ready()
	return nil
}
