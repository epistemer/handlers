// Package biz declares permissions the way business code does (A14).
package biz

import "github.com/epistemer/auth/access"

var Refund = access.Permission("orders.refund", "Refund orders")

var NotPerm = "orders.refund"

func Undo() {}
