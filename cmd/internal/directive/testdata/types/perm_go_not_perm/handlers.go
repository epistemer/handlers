package perm_go_not_perm

import (
	"net/http"
	"toy/ext/biz"
)

type H struct{}

//h:key orders.refund
//h:method POST
//h:path /orders/{id}/refund
//h:desc Refund order
//h:perm biz.NotPerm
func (h *H) Refund(w http.ResponseWriter, r *http.Request, id int64) error {
	biz.Undo()
	return nil
}
