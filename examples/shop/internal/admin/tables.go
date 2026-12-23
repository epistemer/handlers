package admin

import (
	"context"
	"errors"

	"github.com/epistemer/handlers/examples/shop/internal/adminroutes"
	"github.com/epistemer/handlers/examples/shop/internal/ids"
	"github.com/epistemer/handlers/examples/shop/internal/models"
	"github.com/epistemer/handlers/examples/shop/internal/shop"
	"github.com/epistemer/i18n"
	"github.com/epistemer/ui"
	"github.com/epistemer/ui/actions"
	"github.com/epistemer/ui/components"
	"github.com/epistemer/ui/elements"
	"github.com/epistemer/ui/tables"
)

// The columns models generates from the views: names, labels, kinds and an
// enum's choices, so a table names a column by identifier and says only what
// the page does with it.
var (
	pc = models.ShopProductViewColumns
	oc = models.ShopOrderViewColumns
)

var productsTable = tables.New("products", pc.ID,
	tables.Col(pc.Sku).Searchable().Sortable(),
	tables.Col(pc.Name).Searchable().Sortable().
		Link(func(p models.ShopProductView) ui.Link { return adminroutes.Product(ids.ProductID(p.ID)) }),
	tables.Col(pc.Price).Sortable(),
).
	Label(adminroutes.L10nProducts).
	RowLabel(pc.Name)

var ordersTable = tables.New("orders", oc.ID,
	tables.Col(oc.Number).Searchable().Sortable().
		Link(func(o models.ShopOrderView) ui.Link { return adminroutes.Order(ids.OrderID(o.ID)) }),
	tables.Col(oc.Status).Filter(),
	tables.Col(oc.Total).Sortable(),
).
	Label(adminroutes.L10nOrders).
	RowLabel(oc.Number).
	Sort(oc.Number, tables.Desc).
	Actions(orderActions)

var (
	productsView = components.TableOf(productsTable)
	ordersView   = components.TableOf(ordersTable).Cell(oc.Status, statusBadge)
)

// Check reports a mistake in a table's declaration.
func Check() error { return errors.Join(productsTable.Check(), ordersTable.Check()) }

var (
	l10nCancelQuestion = i18n.Key("page.orders.cancel_question", "Cancel this order?")
	l10nOrderCancelled = i18n.Key("page.orders.cancelled", "The order was cancelled.")
)

// cancelOrder is declared once: the list's row menu and the order's page show
// it, and neither does when the guard would refuse the route.
var cancelOrder = actions.New(adminroutes.L10nOrderCancel).Danger().Confirm(l10nCancelQuestion)

func orderActions(ctx context.Context, o models.ShopOrderView) []actions.Item {
	return actions.Resolve(ctx,
		cancelOrder.To(adminroutes.OrderCancel(ids.OrderID(o.ID))).Unless(shop.CanCancel(o.Status)),
	)
}

func statusTone(s models.OrderStatus) elements.Tone {
	switch s {
	case models.OrderStatusPaid, models.OrderStatusShipped:
		return elements.Success
	case models.OrderStatusPending:
		return elements.Warning
	}
	return elements.Neutral
}
