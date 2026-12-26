// Code generated from sqlc's request by github.com/epistemer/models. DO NOT EDIT.

package models

import (
	"context"

	"github.com/epistemer/models/column"
	"github.com/epistemer/models/listing"
)

var _ column.Kind // the import stays when no view has a column of a kind

// Listings is the listing methods of Queries, one per view.
type Listings interface {
	ListShopProductView(ctx context.Context, src listing.Source) ([]ShopProductView, int64, error)
	ListShopOrderView(ctx context.Context, src listing.Source) ([]ShopOrderView, int64, error)
}

var _ Listings = (*Queries)(nil)

// ListShopProductView returns the rows of shop_product_view
// that src selects, and how many rows its search and filters match (-1 when
// the query sets NoTotal).
func (q *Queries) ListShopProductView(ctx context.Context, src listing.Source) ([]ShopProductView, int64, error) {
	lq := src.ListingQuery()
	rowsSQL, countSQL, args, err := listing.Build(lq, "shop_product_view", []string{
		"id",
		"sku",
		"name",
		"price",
	})
	if err != nil {
		return nil, 0, err
	}
	rows, err := q.db.Query(ctx, rowsSQL, args...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	var items []ShopProductView
	for rows.Next() {
		var i ShopProductView
		if err := rows.Scan(
			&i.ID,
			&i.Sku,
			&i.Name,
			&i.Price,
		); err != nil {
			return nil, 0, err
		}
		items = append(items, i)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, 0, err
	}
	// A query that doesn't want the total gets -1 (A6).
	if lq.NoTotal {
		return items, -1, nil
	}
	// The rows tell the total when they end the listing.
	n := len(items)
	if (lq.Limit == 0 || n < lq.Limit) && (lq.Offset == 0 || n > 0) {
		return items, int64(lq.Offset + n), nil
	}
	var total int64
	if err := q.db.QueryRow(ctx, countSQL, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	if n > 0 && total < int64(lq.Offset+n) {
		total = int64(lq.Offset + n)
	}
	return items, total, nil
}

// ListShopOrderView returns the rows of shop_order_view
// that src selects, and how many rows its search and filters match (-1 when
// the query sets NoTotal).
func (q *Queries) ListShopOrderView(ctx context.Context, src listing.Source) ([]ShopOrderView, int64, error) {
	lq := src.ListingQuery()
	rowsSQL, countSQL, args, err := listing.Build(lq, "shop_order_view", []string{
		"id",
		"number",
		"status",
		"total",
	})
	if err != nil {
		return nil, 0, err
	}
	rows, err := q.db.Query(ctx, rowsSQL, args...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	var items []ShopOrderView
	for rows.Next() {
		var i ShopOrderView
		if err := rows.Scan(
			&i.ID,
			&i.Number,
			&i.Status,
			&i.Total,
		); err != nil {
			return nil, 0, err
		}
		items = append(items, i)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, 0, err
	}
	// A query that doesn't want the total gets -1 (A6).
	if lq.NoTotal {
		return items, -1, nil
	}
	// The rows tell the total when they end the listing.
	n := len(items)
	if (lq.Limit == 0 || n < lq.Limit) && (lq.Offset == 0 || n > 0) {
		return items, int64(lq.Offset + n), nil
	}
	var total int64
	if err := q.db.QueryRow(ctx, countSQL, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	if n > 0 && total < int64(lq.Offset+n) {
		total = int64(lq.Offset + n)
	}
	return items, total, nil
}

// ShopProductViewColumns are shop_product_view's columns, for a table package (A4).
var ShopProductViewColumns = struct {
	ID    column.Column[ShopProductView]
	Sku   column.Column[ShopProductView]
	Name  column.Column[ShopProductView]
	Price column.Column[ShopProductView]
}{
	ID: column.Column[ShopProductView]{
		Name:  "id",
		Label: L10nProductView_Id,
		Kind:  column.Integer,
		Get:   column.Field(column.Integer, func(r ShopProductView) any { return r.ID }),
	},
	Sku: column.Column[ShopProductView]{
		Name:  "sku",
		Label: L10nProductView_Sku,
		Kind:  column.Text,
		Get:   column.Field(column.Text, func(r ShopProductView) any { return r.Sku }),
	},
	Name: column.Column[ShopProductView]{
		Name:  "name",
		Label: L10nProductView_Name,
		Kind:  column.Text,
		Get:   column.Field(column.Text, func(r ShopProductView) any { return r.Name }),
	},
	Price: column.Column[ShopProductView]{
		Name:  "price",
		Label: L10nProductView_Price,
		Kind:  column.Number,
		Get:   column.Field(column.Number, func(r ShopProductView) any { return r.Price }),
	},
}

// ShopOrderViewColumns are shop_order_view's columns, for a table package (A4).
var ShopOrderViewColumns = struct {
	ID     column.Column[ShopOrderView]
	Number column.Column[ShopOrderView]
	Status column.Column[ShopOrderView]
	Total  column.Column[ShopOrderView]
}{
	ID: column.Column[ShopOrderView]{
		Name:  "id",
		Label: L10nOrderView_Id,
		Kind:  column.Integer,
		Get:   column.Field(column.Integer, func(r ShopOrderView) any { return r.ID }),
	},
	Number: column.Column[ShopOrderView]{
		Name:  "number",
		Label: L10nOrderView_Number,
		Kind:  column.Text,
		Get:   column.Field(column.Text, func(r ShopOrderView) any { return r.Number }),
	},
	Status: column.Column[ShopOrderView]{
		Name:    "status",
		Label:   L10nOrderView_Status,
		Kind:    column.Enum,
		Options: AllOrderStatusOptions(),
		Get: func(r ShopOrderView) column.Value {
			return column.Value{Enum: r.Status}
		},
	},
	Total: column.Column[ShopOrderView]{
		Name:  "total",
		Label: L10nOrderView_Total,
		Kind:  column.Number,
		Get:   column.Field(column.Number, func(r ShopOrderView) any { return r.Total }),
	},
}
