package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/epistemer/auth"
	"github.com/epistemer/auth/access"
	"github.com/epistemer/auth/authtest"
	"github.com/epistemer/genx/genxtest"
	"github.com/epistemer/handlers"
	"github.com/epistemer/handlers/examples/shop/apiroutes"
	"github.com/epistemer/handlers/examples/shop/internal/admin"
	"github.com/epistemer/handlers/examples/shop/internal/adminroutes"
	"github.com/epistemer/handlers/examples/shop/internal/models"
	"github.com/epistemer/handlers/examples/shop/internal/settings"
	"github.com/epistemer/handlers/examples/shop/internal/shop"
	"github.com/epistemer/handlers/handlerstest"
	"github.com/epistemer/i18n"
	"github.com/epistemer/i18n/i18ntest"
	"github.com/epistemer/models/listing"
	bolt "go.etcd.io/bbolt"
)

const testPassword = "orange tiger juggles 47 lamps"

func TestGenerated(t *testing.T) {
	genxtest.AssertGenerated(t)
}

func TestPublicRoutes(t *testing.T) {
	handlerstest.AssertPublic(t, adminroutes.Routes, "sign_in", "sign_in.submit", "sign_in.code")
	handlerstest.AssertPublic(t, apiroutes.Routes, "api.sign_in", "api.sign_in_code")
}

// TestTemplGenerated is TestGenerated for templ, which genx doesn't run.
func TestTemplGenerated(t *testing.T) {
	cmd := exec.Command("go", "tool", "templ", "generate", "-check")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("templ generate -check: %v\n%s\nrun go generate ./...", err, out)
	}
}

var htmlTag = regexp.MustCompile(`</?[a-z][a-z0-9-]*[\s/>]`)

// TestAdminHasNoHTML keeps the example an example: a page says what it shows
// and ui writes the markup, so no file the app writes holds an element.
func TestAdminHasNoHTML(t *testing.T) {
	files, err := filepath.Glob("internal/admin/*")
	if err != nil {
		t.Fatal(err)
	}
	checked := 0
	for _, f := range files {
		if strings.HasSuffix(f, "_templ.go") {
			continue
		}
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		checked++
		for i, line := range strings.Split(string(b), "\n") {
			if tag := htmlTag.FindString(line); tag != "" || strings.Contains(line, `"html/template"`) {
				t.Errorf("%s:%d: hand-written HTML: %s", f, i+1, strings.TrimSpace(line))
			}
		}
	}
	if checked == 0 {
		t.Error("no file checked")
	}
}

func TestVet(t *testing.T) {
	cmd := exec.Command("go", "tool", "handlers", "vet", "-strict", "./...")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("handlers vet -strict ./...: %v\n%s", err, out)
	}
}

type testWorld struct {
	t     *testing.T
	kit   *authtest.Kit
	ac    *access.Access
	tr    *i18n.Translator
	store *shop.Store
	pages *admin.H
	srv   *httptest.Server
}

func newTestWorld(t *testing.T) *testWorld {
	t.Helper()

	tr := i18ntest.New(t, sourceLocale)
	if err := tr.CreateLocale(i18n.Locale{Code: "fr", NativeName: "Fran\u00e7ais"}); err != nil {
		t.Fatal(err)
	}

	db, err := bolt.Open(filepath.Join(t.TempDir(), "access.db"), 0o600, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })

	ac, err := access.New(db)
	if err != nil {
		t.Fatal(err)
	}

	// As run wires it: what auth itself refuses gets the staff's error page.
	var pages *admin.H
	kit := authtest.New(t, auth.WithReject(func(w http.ResponseWriter, r *http.Request, err error) { pages.ErrorPage(w, r, err) }))
	// Align the fake clock with wall time so http.CookieJar does not drop
	// flow/session cookies whose MaxAge/Expires come from the test clock.
	kit.Clock.Advance(time.Since(kit.Clock.Now()))
	ctx := context.Background()

	// Sara is a shop manager holding orders.detail, orders.read and orders.cancel.
	// Omar is a verified customer with no admin/order permissions.
	// Tariq holds only orders.read (the API permission, imported by /admin/orders).
	kit.AddUser("sara@toyshop.example", auth.User{ID: "u1", Name: "Sara"}, "sara@toyshop.example")
	kit.AddUser("omar@toyshop.example", auth.User{ID: "u2", Name: "Omar"}, "omar@toyshop.example")
	kit.AddUser("tariq@toyshop.example", auth.User{ID: "u3", Name: "Tariq"}, "tariq@toyshop.example")
	for _, uid := range []auth.UserID{"u1", "u2", "u3"} {
		if err := kit.Auth.SetPassword(ctx, uid, testPassword); err != nil {
			t.Fatal(err)
		}
	}

	managers, err := ac.CreateGroup(ctx, "Managers")
	if err != nil {
		t.Fatal(err)
	}
	if err := ac.Grant(ctx, managers.ID, adminroutes.PermOrdersDetail); err != nil {
		t.Fatal(err)
	}
	if err := ac.Grant(ctx, managers.ID, apiroutes.PermOrdersRead); err != nil {
		t.Fatal(err)
	}
	if err := ac.Grant(ctx, managers.ID, shop.CancelOrders); err != nil {
		t.Fatal(err)
	}
	if err := ac.Join(ctx, "u1", managers.ID); err != nil {
		t.Fatal(err)
	}

	readers, err := ac.CreateGroup(ctx, "Readers")
	if err != nil {
		t.Fatal(err)
	}
	if err := ac.Grant(ctx, readers.ID, apiroutes.PermOrdersRead); err != nil {
		t.Fatal(err)
	}
	if err := ac.Join(ctx, "u3", readers.ID); err != nil {
		t.Fatal(err)
	}

	store := shop.NewStore()
	pages, err = newAdmin(tr, store)
	if err != nil {
		t.Fatal(err)
	}
	h, err := newHandler(pages, kit.Auth, ac)
	if err != nil {
		t.Fatal(err)
	}

	srv := httptest.NewTLSServer(h)
	t.Cleanup(srv.Close)

	return &testWorld{
		t:     t,
		kit:   kit,
		ac:    ac,
		tr:    tr,
		store: store,
		pages: pages,
		srv:   srv,
	}
}

func (w *testWorld) browser() *http.Client {
	jar, _ := cookiejar.New(nil)
	c := w.srv.Client()
	c.Jar = jar
	return c
}

func (w *testWorld) signInAdmin(c *http.Client, email string) {
	w.t.Helper()
	resp, err := c.PostForm(w.srv.URL+adminroutes.SignInSubmit().URL(), url.Values{
		"login":    {email},
		"password": {testPassword},
	})
	if err != nil {
		w.t.Fatal(err)
	}
	_, _ = io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		w.t.Fatalf("sign-in submit status = %d, want 200", resp.StatusCode)
	}

	w.kit.Clock.Advance(time.Second)
	msg, ok := w.kit.LastMessage(email)
	if !ok || msg.Code == "" {
		w.t.Fatalf("no verification code sent to %s", email)
	}

	resp, err = c.PostForm(w.srv.URL+adminroutes.SignInCode().URL(), url.Values{
		"code": {msg.Code},
	})
	if err != nil {
		w.t.Fatal(err)
	}
	_, _ = io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		w.t.Fatalf("sign-in code status = %d, want 200", resp.StatusCode)
	}
}

func (w *testWorld) signInAPI(email string) string {
	w.t.Helper()
	client := w.srv.Client()

	body1, _ := json.Marshal(map[string]string{
		"email":    email,
		"password": testPassword,
	})
	resp, err := client.Post(w.srv.URL+apiroutes.SignIn().URL(), "application/json", bytes.NewReader(body1))
	if err != nil {
		w.t.Fatal(err)
	}
	var step1 struct {
		Next   string `json:"next"`
		Flow   string `json:"flow"`
		Access string `json:"access"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&step1); err != nil {
		resp.Body.Close()
		w.t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		w.t.Fatalf("API sign-in status = %d, want 200", resp.StatusCode)
	}
	if step1.Access != "" {
		return step1.Access
	}
	if step1.Next != "code" || step1.Flow == "" {
		w.t.Fatalf("unexpected API sign-in step: %+v", step1)
	}

	w.kit.Clock.Advance(time.Second)
	msg, ok := w.kit.LastMessage(email)
	if !ok || msg.Code == "" {
		w.t.Fatalf("no verification code sent to %s", email)
	}

	body2, _ := json.Marshal(map[string]string{
		"flow": step1.Flow,
		"code": msg.Code,
	})
	resp, err = client.Post(w.srv.URL+apiroutes.SignInCode().URL(), "application/json", bytes.NewReader(body2))
	if err != nil {
		w.t.Fatal(err)
	}
	var step2 struct {
		Access string `json:"access"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&step2); err != nil {
		resp.Body.Close()
		w.t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK || step2.Access == "" {
		w.t.Fatalf("API sign-in code failed: status=%d access=%q", resp.StatusCode, step2.Access)
	}
	return step2.Access
}

func readBody(t *testing.T, resp *http.Response) string {
	t.Helper()
	defer resp.Body.Close()
	b, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestAdminPagesAndAuth(t *testing.T) {
	w := newTestWorld(t)

	if err := w.tr.Set("fr", "route_param.orders.cancel.id", "ID commande"); err != nil {
		t.Fatal(err)
	}
	if err := w.tr.Set("fr", "enum.order_status.paid", "pay\u00e9e"); err != nil {
		t.Fatal(err)
	}

	// Unauthenticated request -> 401 through ErrorPage.
	anon := w.browser()
	resp, err := anon.Get(w.srv.URL + adminroutes.Order(1).URL())
	if err != nil {
		t.Fatal(err)
	}
	body := readBody(t, resp)
	if resp.StatusCode != http.StatusUnauthorized {
		t.Errorf("anon status = %d, want 401", resp.StatusCode)
	}
	if ct := resp.Header.Get("Content-Type"); !strings.HasPrefix(ct, "text/html") {
		t.Errorf("anon Content-Type = %q, want text/html", ct)
	}
	if !strings.Contains(body, "401 Unauthorized") || !strings.Contains(body, `href="`+adminroutes.SignInPage().URL()+`"`) {
		t.Errorf("anon error page doesn't say 401 and offer the sign-in: %q", body)
	}
	if strings.Contains(body, `href="`+adminroutes.Dashboard().URL()+`"`) {
		t.Errorf("anon error page offers the dashboard: %q", body)
	}

	// Public sign-in page is accessible without a session.
	resp, err = anon.Get(w.srv.URL + adminroutes.SignInPage().URL())
	if err != nil {
		t.Fatal(err)
	}
	_ = readBody(t, resp)
	if resp.StatusCode != http.StatusOK {
		t.Errorf("public sign-in page status = %d, want 200", resp.StatusCode)
	}

	// Verified user without orders.detail or orders.read -> 403 on orders page, 200 on products.
	omar := w.browser()
	w.signInAdmin(omar, "omar@toyshop.example")

	resp, err = omar.Get(w.srv.URL + adminroutes.Orders().URL())
	if err != nil {
		t.Fatal(err)
	}
	body = readBody(t, resp)
	if resp.StatusCode != http.StatusForbidden || !strings.Contains(body, "403 Forbidden") {
		t.Errorf("omar orders list = (%d, %q), want 403 error page", resp.StatusCode, body)
	}

	resp, err = omar.Get(w.srv.URL + adminroutes.Order(1).URL())
	if err != nil {
		t.Fatal(err)
	}
	body = readBody(t, resp)
	if resp.StatusCode != http.StatusForbidden || !strings.Contains(body, "403 Forbidden") {
		t.Errorf("omar order detail = (%d, %q), want 403 error page", resp.StatusCode, body)
	}

	// Verified user granted ONLY the API's permission (apiroutes.PermOrdersRead):
	// can open /admin/orders (imports PermOrdersRead from apiroutes), but 403 on /admin/orders/1 (orders.detail).
	tariq := w.browser()
	w.signInAdmin(tariq, "tariq@toyshop.example")

	resp, err = tariq.Get(w.srv.URL + adminroutes.Orders().URL())
	if err != nil {
		t.Fatal(err)
	}
	body = readBody(t, resp)
	if resp.StatusCode != http.StatusOK || !strings.Contains(body, "Orders") {
		t.Errorf("tariq orders list = (%d, %q), want 200", resp.StatusCode, body)
	}

	resp, err = tariq.Get(w.srv.URL + adminroutes.Order(1).URL())
	if err != nil {
		t.Fatal(err)
	}
	body = readBody(t, resp)
	if resp.StatusCode != http.StatusForbidden || !strings.Contains(body, "403 Forbidden") {
		t.Errorf("tariq order detail = (%d, %q), want 403 error page", resp.StatusCode, body)
	}

	resp, err = omar.Get(w.srv.URL + adminroutes.Product(1).URL())
	if err != nil {
		t.Fatal(err)
	}
	body = readBody(t, resp)
	if resp.StatusCode != http.StatusOK || !strings.Contains(body, "Wooden Train") {
		t.Errorf("omar product profile = (%d, %q)", resp.StatusCode, body)
	}

	// Unknown product -> 404 declared error.
	resp, err = omar.Get(w.srv.URL + adminroutes.Product(999).URL())
	if err != nil {
		t.Fatal(err)
	}
	body = readBody(t, resp)
	if resp.StatusCode != http.StatusNotFound || !strings.Contains(body, "product not found") {
		t.Errorf("missing product = (%d, %q)", resp.StatusCode, body)
	}

	// Verified user holding orders.detail -> 200 on order detail (translated in French).
	sara := w.browser()
	w.signInAdmin(sara, "sara@toyshop.example")

	req, _ := http.NewRequest("GET", w.srv.URL+adminroutes.Order(1).URL(), nil)
	req.Header.Set("Accept-Language", "fr")
	resp, err = sara.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	body = readBody(t, resp)
	if resp.StatusCode != http.StatusOK || !strings.Contains(body, "pay\u00e9e") {
		t.Errorf("sara order detail fr = (%d, %q)", resp.StatusCode, body)
	}

	// Cancel action with bad ID in French -> 400 with translated parameter label.
	badReq, _ := http.NewRequest("POST", w.srv.URL+adminroutes.Prefix+"/orders/notanint/cancel", nil)
	badReq.Header.Set("Accept-Language", "fr")
	resp, err = sara.Do(badReq)
	if err != nil {
		t.Fatal(err)
	}
	body = readBody(t, resp)
	if resp.StatusCode != http.StatusBadRequest || !strings.Contains(body, "ID commande is not valid") {
		t.Errorf("bad cancel id fr = (%d, %q), want 400 with 'ID commande is not valid'", resp.StatusCode, body)
	}

	// Valid cancel -> succeeds and transitions order to cancelled; second cancel -> 409 Conflict.
	resp, err = sara.Post(w.srv.URL+adminroutes.OrderCancel(1).URL(), "", nil)
	if err != nil {
		t.Fatal(err)
	}
	body = readBody(t, resp)
	if resp.StatusCode != http.StatusOK || !strings.Contains(body, "The order was cancelled.") {
		t.Errorf("cancel order 1 = (%d, %q)", resp.StatusCode, body)
	}

	resp, err = sara.Post(w.srv.URL+adminroutes.OrderCancel(1).URL(), "", nil)
	if err != nil {
		t.Fatal(err)
	}
	body = readBody(t, resp)
	if resp.StatusCode != http.StatusConflict || !strings.Contains(body, "order already cancelled") {
		t.Errorf("double cancel = (%d, %q), want 409 'order already cancelled'", resp.StatusCode, body)
	}
}

// The lists are declared tables: the address carries the search and the
// filters, and a row's actions follow the guard and the order's state.
func TestAdminLists(t *testing.T) {
	w := newTestWorld(t)
	get := func(c *http.Client, path string) string {
		t.Helper()
		resp, err := c.Get(w.srv.URL + path)
		if err != nil {
			t.Fatal(err)
		}
		body := readBody(t, resp)
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("GET %s = %d", path, resp.StatusCode)
		}
		return body
	}
	link := func(l handlers.Link) string { return `"` + l.URL() + `"` }

	sara := w.browser()
	w.signInAdmin(sara, "sara@toyshop.example")
	all := get(sara, adminroutes.Orders().URL())
	if !strings.Contains(all, link(adminroutes.Order(1))) || !strings.Contains(all, link(adminroutes.Order(2))) {
		t.Error("the list doesn't link both orders")
	}
	if !strings.Contains(all, link(adminroutes.OrderCancel(1))) {
		t.Error("sara may cancel orders, but the list has no cancel action")
	}
	paid := get(sara, adminroutes.Orders().URL()+"?status="+string(models.OrderStatusPaid))
	if !strings.Contains(paid, link(adminroutes.Order(1))) || strings.Contains(paid, link(adminroutes.Order(2))) {
		t.Error("status=paid should list order 1 and not order 2")
	}
	toys := get(sara, adminroutes.Products().URL()+"?q=TRAIN")
	// By their links: the search's words are marked inside a name.
	if !strings.Contains(toys, link(adminroutes.Product(1))) || strings.Contains(toys, link(adminroutes.Product(2))) {
		t.Error("q=TRAIN should list the train alone")
	}

	// Tariq may read orders and nothing else: the same declaration shows no
	// cancel action.
	tariq := w.browser()
	w.signInAdmin(tariq, "tariq@toyshop.example")
	if body := get(tariq, adminroutes.Orders().URL()); strings.Contains(body, adminroutes.OrderCancel(1).URL()) {
		t.Error("tariq may not cancel orders, but the list offers it")
	}
}

// A refused sign-in shows the form again with the reason, not an error page.
func TestSignInRefused(t *testing.T) {
	w := newTestWorld(t)
	for _, tt := range []struct {
		login, password string
		status          int
	}{
		{"sara@toyshop.example", "not the password", http.StatusUnauthorized},
		{"", "", http.StatusUnprocessableEntity},
	} {
		resp, err := w.browser().PostForm(w.srv.URL+adminroutes.SignInSubmit().URL(), url.Values{
			"login": {tt.login}, "password": {tt.password},
		})
		if err != nil {
			t.Fatal(err)
		}
		body := readBody(t, resp)
		if resp.StatusCode != tt.status || !strings.Contains(body, `name="login"`) {
			t.Errorf("sign in as %q = (%d, %q), want %d and the form", tt.login, resp.StatusCode, body, tt.status)
		}
		if tt.password != "" && strings.Contains(body, tt.password) {
			t.Error("the page shows the password")
		}
	}
}

// A code can't finish a sign-in that has expired: the page starts it over.
func TestSignInExpired(t *testing.T) {
	w := newTestWorld(t)
	c := w.browser()
	post := func(path string, form url.Values) (int, string) {
		t.Helper()
		resp, err := c.PostForm(w.srv.URL+path, form)
		if err != nil {
			t.Fatal(err)
		}
		return resp.StatusCode, readBody(t, resp)
	}
	if code, body := post(adminroutes.SignInSubmit().URL(), url.Values{"login": {"sara@toyshop.example"}, "password": {testPassword}}); code != http.StatusOK || !strings.Contains(body, `name="code"`) {
		t.Fatalf("sign in = (%d, %q), want the code form", code, body)
	}
	w.kit.Clock.Advance(24 * time.Hour)
	if code, body := post(adminroutes.SignInCode().URL(), url.Values{"code": {"123456"}}); code != handlers.Status(auth.ErrFlowExpired) || !strings.Contains(body, `name="login"`) {
		t.Errorf("code after expiry = (%d, %q), want the sign-in form", code, body)
	}
}

// The store stands in for the generated SQL, so it refuses what that would.
func TestStoreListing(t *testing.T) {
	s := shop.NewStore()
	for name, q := range map[string]listing.Query{
		"unknown search column": {Search: "x", SearchIn: []string{"nope"}},
		"unknown filter column": {Filters: []listing.Filter{{Column: "nope", Op: listing.Eq, Value: "x"}}},
		"unknown sort column":   {Sort: []listing.Sort{{Column: "nope"}}},
		"another operator":      {Filters: []listing.Filter{{Column: "status", Op: listing.Ne, Value: "paid"}}},
		"negative offset":       {Offset: -1},
		"negative limit":        {Limit: -1},
	} {
		if _, _, err := s.ListShopOrderView(t.Context(), q); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
	rows, total, err := s.ListShopOrderView(t.Context(), listing.Query{NoTotal: true, Offset: 1})
	if err != nil || total != -1 || len(rows) != 1 {
		t.Errorf("NoTotal = (%d rows, %d, %v), want 1 row and -1", len(rows), total, err)
	}
}

func TestAPISurface(t *testing.T) {
	w := newTestWorld(t)
	client := w.srv.Client()

	decodeErr := func(t *testing.T, resp *http.Response) (string, string) {
		t.Helper()
		defer resp.Body.Close()
		var body struct {
			Code    string `json:"code"`
			Message string `json:"message"`
		}
		if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
			t.Fatal(err)
		}
		return body.Code, body.Message
	}

	// No bearer -> 401.
	resp, err := client.Get(w.srv.URL + apiroutes.ListOrders().URL())
	if err != nil {
		t.Fatal(err)
	}
	code, _ := decodeErr(t, resp)
	if resp.StatusCode != http.StatusUnauthorized || code != "errors.auth.no_session" {
		t.Errorf("no bearer = (%d, %q)", resp.StatusCode, code)
	}

	// A made-up bearer, and a request that another site sent with a cookie: the
	// API answers both in JSON, never with the staff's error page.
	forged, _ := http.NewRequest("POST", w.srv.URL+apiroutes.SignIn().URL(), strings.NewReader("{}"))
	forged.Header.Set("Content-Type", "application/json")
	forged.Header.Set("Cookie", "__Host-session=made-up")
	forged.Header.Set("Sec-Fetch-Site", "cross-site")
	forged.Header.Set("Origin", "https://elsewhere.example")
	made, _ := http.NewRequest("GET", w.srv.URL+apiroutes.GetMe().URL(), nil)
	made.Header.Set("Authorization", "Bearer made-up")
	for name, req := range map[string]*http.Request{"forged": forged, "made-up bearer": made} {
		resp, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		ct := resp.Header.Get("Content-Type")
		if code, _ := decodeErr(t, resp); resp.StatusCode < 400 || code == "" || !strings.HasPrefix(ct, "application/json") {
			t.Errorf("%s = (%d, %q, %q)", name, resp.StatusCode, code, ct)
		}
	}

	// Omar has a valid bearer token, no orders.read permission -> 403 on orders, 200 on /me (x-auth: session).
	omarToken := w.signInAPI("omar@toyshop.example")

	req, _ := http.NewRequest("GET", w.srv.URL+apiroutes.GetOrder(1).URL(), nil)
	req.Header.Set("Authorization", "Bearer "+omarToken)
	resp, err = client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	code, _ = decodeErr(t, resp)
	if resp.StatusCode != http.StatusForbidden || code != "errors.auth.forbidden" {
		t.Errorf("omar getOrder = (%d, %q)", resp.StatusCode, code)
	}

	req, _ = http.NewRequest("GET", w.srv.URL+apiroutes.GetMe().URL(), nil)
	req.Header.Set("Authorization", "Bearer "+omarToken)
	resp, err = client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	meBody := readBody(t, resp)
	if resp.StatusCode != http.StatusOK || !strings.Contains(meBody, `"id":"u2"`) {
		t.Errorf("omar /me = (%d, %q)", resp.StatusCode, meBody)
	}

	// Sara holds orders.read -> 200 with decimal money.
	saraToken := w.signInAPI("sara@toyshop.example")
	req, _ = http.NewRequest("GET", w.srv.URL+apiroutes.GetOrder(1).URL(), nil)
	req.Header.Set("Authorization", "Bearer "+saraToken)
	resp, err = client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	orderBody := readBody(t, resp)
	if resp.StatusCode != http.StatusOK || !strings.Contains(orderBody, `"total":"24.5"`) {
		t.Errorf("sara getOrder = (%d, %q), want decimal total 24.5", resp.StatusCode, orderBody)
	}

	// Invalid request body failing schema -> 400 with no value echoed.
	badBody := strings.NewReader(`{"email":"a@b.example","password":"shortpw"}`)
	resp, err = client.Post(w.srv.URL+apiroutes.SignIn().URL(), "application/json", badBody)
	if err != nil {
		t.Fatal(err)
	}
	code, msg := decodeErr(t, resp)
	if resp.StatusCode != http.StatusBadRequest || code != "errors.handlers.invalid_field" ||
		!strings.Contains(msg, "/password") || strings.Contains(msg, "shortpw") {
		t.Errorf("bad body = (%d, %q, %q)", resp.StatusCode, code, msg)
	}
}

func TestSearch(t *testing.T) {
	w := newTestWorld(t)

	if err := w.tr.Set("fr", "route.products.list", "Produits"); err != nil {
		t.Fatal(err)
	}
	if err := w.tr.Set("fr", "route.orders.list", "Commandes"); err != nil {
		t.Fatal(err)
	}

	// Omar can open products.list and dashboard, but not orders.list.
	omar := w.browser()
	w.signInAdmin(omar, "omar@toyshop.example")

	// search answers what the page lists under its form. The navigation links
	// the same pages, so the whole page would prove nothing.
	search := func(c *http.Client, q string) string {
		t.Helper()
		req, _ := http.NewRequest("GET", w.srv.URL+adminroutes.Search().URL()+"?q="+q, nil)
		req.Header.Set("Accept-Language", "fr")
		resp, err := c.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		body := readBody(t, resp)
		_, main, ok := strings.Cut(body, "<main")
		_, results, found := strings.Cut(main, "</form>")
		if resp.StatusCode != http.StatusOK || !ok || !found {
			t.Fatalf("search %q = (%d, %q), want a page with a form in main", q, resp.StatusCode, body)
		}
		results, _, _ = strings.Cut(results, "</main>")
		return results
	}
	const products, orders = `"/admin/products"`, `"/admin/orders"`

	got := search(omar, "produits")
	if !strings.Contains(got, products) || !strings.Contains(got, "Produits") || strings.Contains(got, orders) {
		t.Errorf("omar search 'produits' = %q, want the products page alone", got)
	}
	got = search(omar, "")
	if !strings.Contains(got, products) || strings.Contains(got, orders) {
		t.Errorf("omar empty search should show products and hide orders: %q", got)
	}

	// Sara holds orders.read -> sees orders.list in French search.
	sara := w.browser()
	w.signInAdmin(sara, "sara@toyshop.example")
	got = search(sara, "commandes")
	if !strings.Contains(got, orders) || !strings.Contains(got, "Commandes") || strings.Contains(got, products) {
		t.Errorf("sara search 'commandes' = %q, want the orders page alone", got)
	}
}

func TestModelsAndSettingsLabels(t *testing.T) {
	tr := i18ntest.New(t, sourceLocale)
	ctxEN := i18ntest.Context(t, tr, "en")

	if got := models.OrderStatusPaid.Label().T(ctxEN); got != "Paid" {
		t.Errorf("OrderStatusPaid label = %q, want Paid", got)
	}
	if got := models.L10nProduct.T(ctxEN); got != "Product" {
		t.Errorf("L10nProduct = %q, want Product", got)
	}
	if got := settings.L10nServerAddr.T(ctxEN); got != "Listen address" {
		t.Errorf("L10nServerAddr = %q, want Listen address", got)
	}
}

// A fault while nobody is signed in shows the way to sign in, not an app with
// an empty navigation and a dashboard they can't open.
func TestErrorPageSignedOut(t *testing.T) {
	w := newTestWorld(t)
	r := httptest.NewRequest(http.MethodPost, adminroutes.SignInSubmit().URL(), nil)
	rec := httptest.NewRecorder()
	w.pages.ErrorPage(rec, r, errors.New("the store is gone"))
	body := rec.Body.String()
	if rec.Code != http.StatusInternalServerError || !strings.Contains(body, `href="`+adminroutes.SignInPage().URL()+`"`) {
		t.Errorf("signed out = %d, without the way to sign in: %q", rec.Code, body)
	}
	if strings.Contains(body, `href="`+adminroutes.Dashboard().URL()+`"`) {
		t.Errorf("signed out, and offered the dashboard: %q", body)
	}
}
