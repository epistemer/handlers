package perm_import_blank

import (
	"net/http"

	_ "toy/ext/shoproutes"
)

type H struct{}

// The handler's only use of shoproutes is the permission, so the file
// imports it blank and names it by the package's own name.
//
//h:key orders.export
//h:method GET
//h:path /orders/export
//h:desc Export orders
//h:perm PermOrdersRead from shoproutes
func (h *H) Export(w http.ResponseWriter, r *http.Request) error {
	return nil
}
