package shop

import (
	"cmp"
	"context"
	"slices"
	"strings"

	"github.com/epistemer/handlers/examples/shop/internal/models"
	"github.com/epistemer/models/column"
	"github.com/epistemer/models/listing"
)

// The store is models.Listings, the interface models generates from the
// views, so the admin's tables are declared as they would be over
// PostgreSQL.
//
// This file stands in for the database, and only because the example runs
// without one. Don't copy it: an app calls the generated
// models.New(pool).ListShopOrderView(ctx, st), which searches, filters,
// sorts and pages in SQL.
var _ models.Listings = (*Store)(nil)

var (
	pc = models.ShopProductViewColumns
	oc = models.ShopOrderViewColumns
)

// ListShopProductView lists the products src asks for, and counts the rows
// its search and filters match.
func (s *Store) ListShopProductView(_ context.Context, src listing.Source) ([]models.ShopProductView, int64, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	rows := make([]models.ShopProductView, len(s.products))
	for i, p := range s.products {
		rows[i] = models.ShopProductView{ID: int64(p.ID), Sku: p.SKU, Name: p.Name, Price: p.Price}
	}
	return list(rows, src.ListingQuery(), pc.ID, pc.Sku, pc.Name, pc.Price)
}

// ListShopOrderView is ListShopProductView for orders.
func (s *Store) ListShopOrderView(_ context.Context, src listing.Source) ([]models.ShopOrderView, int64, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	rows := make([]models.ShopOrderView, len(s.orders))
	for i, o := range s.orders {
		rows[i] = o.View()
	}
	return list(rows, src.ListingQuery(), oc.ID, oc.Number, oc.Status, oc.Total)
}

// list answers q as the generated SQL would, for the operators the shop's
// tables use.
func list[R any](rows []R, q listing.Query, cols ...column.Column[R]) ([]R, int64, error) {
	byName := make(map[string]column.Column[R], len(cols))
	for _, c := range cols {
		byName[c.Name] = c
	}
	rows = slices.DeleteFunc(rows, func(r R) bool {
		return !found(r, q, byName) || slices.ContainsFunc(q.Filters, func(f listing.Filter) bool {
			return f.Op != listing.Eq || text(byName[f.Column].Get(r)) != f.Value
		})
	})
	slices.SortStableFunc(rows, func(a, b R) int {
		for _, s := range q.Sort {
			c := byName[s.Column]
			d := compare(c.Get(a), c.Get(b))
			if s.Desc {
				d = -d
			}
			if d != 0 {
				return d
			}
		}
		return 0
	})
	total := len(rows)
	rows = rows[min(q.Offset, total):]
	if q.Limit > 0 {
		rows = rows[:min(q.Limit, len(rows))]
	}
	return rows, int64(total), nil
}

func found[R any](r R, q listing.Query, cols map[string]column.Column[R]) bool {
	return q.Search == "" || slices.ContainsFunc(q.SearchIn, func(name string) bool {
		return strings.Contains(strings.ToLower(text(cols[name].Get(r))), strings.ToLower(q.Search))
	})
}

func text(v column.Value) string {
	if v.Enum != nil {
		return v.Enum.Value()
	}
	return v.Text
}

func compare(a, b column.Value) int {
	return cmp.Or(cmp.Compare(a.Int, b.Int), cmp.Compare(a.Num, b.Num), strings.Compare(text(a), text(b)))
}
