// Package admin implements the toy shop's admin pages under /admin.
//
// A page says what it shows and epistemer/ui writes the markup: a list is a
// tables.Table over a view's generated columns, a form is a forms.Form, a
// change is a declared action (tables.go, forms.go, pages.templ). There is no
// HTML in this package. The handlers here bind, call the store and answer.
//
// Route metadata lives in //h: doc comments checked by `handlers vet` and
// turned into internal/adminroutes by `handlers gen` + `genx`.
package admin

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"net/http"
	"slices"

	"github.com/a-h/templ"
	"github.com/epistemer/auth"
	"github.com/epistemer/handlers"
	_ "github.com/epistemer/handlers/examples/shop/apiroutes" // the Orders route imports its permission
	"github.com/epistemer/handlers/examples/shop/internal/adminroutes"
	"github.com/epistemer/handlers/examples/shop/internal/ids"
	"github.com/epistemer/handlers/examples/shop/internal/shop"
	"github.com/epistemer/handlers/middleware"
	"github.com/epistemer/i18n"
	"github.com/epistemer/models/listing"
	"github.com/epistemer/ui"
	"github.com/epistemer/ui/actions"
	"github.com/epistemer/ui/components"
	"github.com/epistemer/ui/tables"
	"github.com/epistemer/ui/theme"
)

// H implements adminroutes.Handler.
type H struct {
	Auth  *auth.Auth
	Store *shop.Store
	Guard handlers.Guard
	Table *handlers.Table
	Tr    *i18n.Translator
	Theme *theme.Theme
	Flash *middleware.Flash // carries a toast across a redirect
}

// Middleware runs on every admin route after the guard. It gives the request
// ui's gate, taken from the same guard, so a link or an action the user can't
// reach isn't on the page.
func (h *H) Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		next.ServeHTTP(w, h.request(r))
	})
}

func (h *H) request(r *http.Request) *http.Request {
	admit, err := h.Guard.Admit(r)
	if err != nil {
		slog.WarnContext(r.Context(), "admin: admit", "err", err)
	}
	ctx := actions.Gate.With(r.Context(), handlers.Gate(admit))
	return r.WithContext(components.Flash.With(ctx, h.Flash))
}

// ErrorPage answers handler and guard errors as a page, with errors.T in the
// request's locale and handlers.Status for the code. The error writer runs
// outside Middleware, so it asks for the gate itself. Someone who isn't signed
// in gets the way to sign in, not the app with nothing in its navigation.
func (h *H) ErrorPage(w http.ResponseWriter, r *http.Request, err error) {
	middleware.ErrorPage(func(w http.ResponseWriter, r *http.Request, status int, err error) error {
		if middleware.HTMX(r) { // the page stays, and a toast says why
			w.Header().Set("HX-Reswap", "none")
			if err := render(w, r, status, errorToast(err)); err != nil {
				w.Header().Del("HX-Reswap") // the plain answer that follows is shown
				return err
			}
			return nil
		}
		r = h.request(r)
		if _, signedIn := auth.From(r.Context()); !signedIn || status == http.StatusUnauthorized {
			return render(w, r, status, signedOutPage(h, r, status, err))
		}
		return render(w, r, status, shell(h, r, statusText(status), errorBody(err)))
	})(w, r, err)
}

// render writes c, buffered so that a render error can still become an
// error page.
func render(w http.ResponseWriter, r *http.Request, status int, c templ.Component) error {
	var b bytes.Buffer
	if err := c.Render(r.Context(), &b); err != nil {
		return err
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	_, err := w.Write(b.Bytes())
	return err
}

// page renders body in the shell.
func (h *H) page(w http.ResponseWriter, r *http.Request, title i18n.Ter, body templ.Component) error {
	return render(w, r, http.StatusOK, shell(h, r, title, body))
}

// serveList answers a list page: the table's own part under htmx, the whole
// page otherwise.
func serveList[R any](h *H, w http.ResponseWriter, r *http.Request, title i18n.Ter, tv *components.TableView[R], t *tables.Table[R], list func(context.Context, listing.Source) ([]R, int64, error)) error {
	st := t.Bind(r)
	v := st.Rejected()
	if st.Valid() {
		rows, total, err := list(r.Context(), st)
		if err != nil {
			return err
		}
		v = st.Page(rows, total)
	}
	status := st.Answer(w, r)
	if tables.Targeted(r, t) {
		return render(w, r, status, tv.Page(v))
	}
	return render(w, r, status, shell(h, r, title, tv.Page(v)))
}

//h:key sign_in
//h:method GET
//h:path /sign-in
//h:desc Sign in
//h:auth public
//h:view
func (h *H) SignInPage(w http.ResponseWriter, r *http.Request) error {
	return render(w, r, http.StatusOK, signInPage(h, r, newSignInForm()))
}

//h:key sign_in.submit
//h:method POST
//h:path /sign-in
//h:desc Submit sign-in
//h:auth public
func (h *H) SignInSubmit(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	f := newSignInForm()
	if !f.Submit(ctx, r) {
		return render(w, r, http.StatusUnprocessableEntity, signInPage(h, r, f))
	}
	flow, err := h.Auth.SignIn(ctx, f.Login.Value(), auth.Cookie())
	if err == nil {
		flow, err = h.Auth.Prove(ctx, flow.Token, auth.Password(f.Password.Value()))
	}
	if err != nil {
		if handlers.Status(err) >= http.StatusInternalServerError {
			return err // logged, and not the person's to correct
		}
		// A wrong password and an unknown login answer alike.
		f.Fail(err)
		return render(w, r, handlers.Status(err), signInPage(h, r, f))
	}
	if !flow.Verified && slices.Contains(flow.Offers, auth.MethodEmailCode) {
		ch, err := h.Auth.Challenge(ctx, flow.Token, auth.MethodEmailCode)
		if err != nil {
			return err
		}
		flow.Write(w)
		return render(w, r, http.StatusOK, codePage(h, r, newCodeForm(i18n.Static(l10nSentTo.T(ctx, ch.SentTo)))))
	}
	return h.finish(w, r, flow.Token)
}

//h:key sign_in.code
//h:method POST
//h:path /sign-in/code
//h:desc Verify sign-in code
//h:auth public
func (h *H) SignInCode(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	tok, ok := auth.FlowToken(ctx)
	if !ok {
		return h.startOver(w, r, auth.ErrFlowExpired)
	}
	f := newCodeForm(nil)
	if !f.Submit(ctx, r) {
		return render(w, r, http.StatusUnprocessableEntity, codePage(h, r, f))
	}
	flow, err := h.Auth.Prove(ctx, tok, auth.EmailCode(f.Code.Value()))
	if errors.Is(err, auth.ErrFlowExpired) {
		return h.startOver(w, r, err)
	}
	if err != nil {
		if handlers.Status(err) >= http.StatusInternalServerError {
			return err
		}
		f.Code.Fail(err)
		return render(w, r, handlers.Status(err), codePage(h, r, f))
	}
	return h.finish(w, r, flow.Token)
}

// startOver shows the sign-in form again with why: no code can finish a
// sign-in that has expired.
func (h *H) startOver(w http.ResponseWriter, r *http.Request, err error) error {
	f := newSignInForm()
	f.Fail(err)
	return render(w, r, handlers.Status(err), signInPage(h, r, f))
}

func (h *H) finish(w http.ResponseWriter, r *http.Request, flow string) error {
	res, err := h.Auth.Finish(r.Context(), flow)
	if err != nil {
		return err
	}
	res.Write(w)
	return middleware.Redirect(w, r, adminroutes.Dashboard())
}

//h:key dashboard
//h:method GET
//h:path /
//h:desc Dashboard
//h:auth session
//h:view
//h:search
func (h *H) Dashboard(w http.ResponseWriter, r *http.Request) error {
	return h.page(w, r, adminroutes.L10nDashboard, dashboardBody())
}

//h:key products.list
//h:method GET
//h:path /products
//h:desc Products
//h:auth session
//h:view
//h:search
func (h *H) Products(w http.ResponseWriter, r *http.Request) error {
	return serveList(h, w, r, adminroutes.L10nProducts, productsView, productsTable, h.Store.ListShopProductView)
}

//h:key products.profile
//h:method GET
//h:path /products/{id}
//h:desc Product profile
//h:auth session
//h:view
//h:param id from products.list label Product ID
func (h *H) Product(w http.ResponseWriter, r *http.Request, id ids.ProductID) error {
	p, err := h.Store.Product(id)
	if err != nil {
		return err
	}
	return h.page(w, r, i18n.Static(p.Name), productBody(p))
}

//h:key orders.list
//h:method GET
//h:path /orders
//h:desc Orders
//h:perm PermOrdersRead from apiroutes
//h:view
//h:search
func (h *H) Orders(w http.ResponseWriter, r *http.Request) error {
	return serveList(h, w, r, adminroutes.L10nOrders, ordersView, ordersTable, h.Store.ListShopOrderView)
}

//h:key orders.detail
//h:method GET
//h:path /orders/{id}
//h:desc Order detail
//h:view
//h:param id from orders.list label Order ID
func (h *H) Order(w http.ResponseWriter, r *http.Request, id ids.OrderID) error {
	o, err := h.Store.Order(id)
	if err != nil {
		return err
	}
	return h.page(w, r, i18n.Static(o.Number), orderBody(o.View(), orderActions(r.Context(), o.View())))
}

//h:key orders.cancel
//h:method POST
//h:path /orders/{id}/cancel
//h:desc Cancel order
//h:perm CancelOrders from shop
//h:body 20MiB
//h:param id label Order ID
func (h *H) OrderCancel(w http.ResponseWriter, r *http.Request, id ids.OrderID) error {
	if _, err := h.Store.CancelOrder(id); err != nil {
		return err
	}
	return components.Reply(w, r).Success(l10nOrderCancelled).Go(adminroutes.Order(id))
}

//h:key search
//h:method GET
//h:path /search
//h:desc Search
//h:auth session
func (h *H) Search(w http.ResponseWriter, r *http.Request) error {
	f := newSearchForm()
	f.Submit(r.Context(), r) // no rule can refuse it
	hits, err := h.Table.Search(r, h.Guard, h.Tr, handlers.Query{
		Text: f.Query.Value(),
		Only: func(rt handlers.Route) bool { return rt.Searchable },
	})
	if err != nil {
		return err
	}
	pages := make([]found, len(hits))
	for i, hit := range hits {
		pages[i] = found{To: hit.Link, Text: hit.Text}
	}
	return h.page(w, r, adminroutes.L10nSearch, searchBody(f, pages))
}

// found is a page the search found.
type found struct {
	To   ui.Link
	Text string
}
