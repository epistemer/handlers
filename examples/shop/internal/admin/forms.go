package admin

import (
	"github.com/epistemer/handlers/examples/shop/internal/adminroutes"
	"github.com/epistemer/i18n"
	"github.com/epistemer/ui/actions"
	"github.com/epistemer/ui/forms"
)

var (
	l10nLogin    = i18n.Key("page.sign_in.login", "Login")
	l10nPassword = i18n.Key("page.sign_in.password", "Password")
	l10nCode     = i18n.Key("page.sign_in.code", "Code")
	l10nSentTo   = i18n.Key("page.sign_in.sent_to", "We sent a code to %s.")
	l10nSignIn   = i18n.Key("page.sign_in.submit", "Sign in")
	l10nQuery    = i18n.Key("page.search.query", "Find a page")
)

// Each form's submit button is a declared action, bound to the route that
// reads the form.
var (
	signIn     = actions.New(l10nSignIn).Primary()
	findRoutes = actions.New(adminroutes.L10nSearch).Primary()
)

// A form is declared once: the page renders this value, the handler reads,
// checks and refuses with it.
type signInForm struct {
	*forms.Form
	Login    *forms.Field[string]
	Password *forms.Field[string]
}

func newSignInForm() *signInForm {
	f := &signInForm{Form: forms.New()}
	f.Login = f.Text("login").Label(l10nLogin).Required()
	f.Password = f.Text("password").Raw().Hint(forms.KindPassword).Label(l10nPassword).Required()
	return f
}

type codeForm struct {
	*forms.Form
	Code *forms.Field[string]
}

// newCodeForm is the form for a code sent to sentTo, or nil when the page
// can't say where.
func newCodeForm(sentTo i18n.Ter) *codeForm {
	f := &codeForm{Form: forms.New()}
	f.Code = f.Text("code").Label(l10nCode).Required()
	if sentTo != nil {
		f.Code.Help(sentTo)
	}
	return f
}

type searchForm struct {
	*forms.Form
	Query *forms.Field[string]
}

func newSearchForm() *searchForm {
	f := &searchForm{Form: forms.New()}
	f.Query = f.Text("q").Label(l10nQuery)
	return f
}
