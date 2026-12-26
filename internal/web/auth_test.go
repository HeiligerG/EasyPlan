package web

import (
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/HeiligerG/EasyPlan/internal/store"
)

const testPassword = "correct horse battery"

// authApp is the application with a password and a clock the test can move.
type authApp struct {
	*testApp
	now time.Time
}

// newAuthApp starts the application with the password of the tests.
func newAuthApp(t *testing.T) *authApp {
	t.Helper()
	st, err := store.OpenMemory()
	if err != nil {
		t.Fatalf("store.OpenMemory() failed: %v", err)
	}
	t.Cleanup(func() { st.Close() })
	app := &authApp{now: conceptToday}
	app.testApp = &testApp{store: st, handler: app.handlerFor(t, st, testPassword)}
	return app
}

// handlerFor builds a handler on the store, as a restart of the program does.
func (a *authApp) handlerFor(t *testing.T, st *store.Store, password string) http.Handler {
	t.Helper()
	handler, err := New(Options{
		Store: st, Now: func() time.Time { return a.now }, Location: testLocation,
		Logger: slog.New(slog.NewTextHandler(io.Discard, nil)), BackupDir: t.TempDir(), Password: password,
	})
	if err != nil {
		t.Fatalf("New() failed: %v", err)
	}
	return handler
}

// login logs in and returns the cookie of the session.
func (a *authApp) login(t *testing.T) *http.Cookie {
	t.Helper()
	rec := a.postForm(t, "/login", url.Values{"password": {testPassword}})
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("the login answers with %d, want %d", rec.Code, http.StatusSeeOther)
	}
	return sessionCookieOf(t, rec)
}

func sessionCookieOf(t *testing.T, rec *httptest.ResponseRecorder) *http.Cookie {
	t.Helper()
	for _, cookie := range rec.Result().Cookies() {
		if cookie.Name == "easyplan_session" {
			return cookie
		}
	}
	t.Fatal("the answer sets no cookie of the session")
	return nil
}

// request sends a request with the cookie of a session.
func (a *authApp) request(t *testing.T, method, target string, cookie *http.Cookie, form url.Values) *httptest.ResponseRecorder {
	t.Helper()
	req := newRequest(method, target, strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Origin", testOrigin)
	if cookie != nil {
		req.AddCookie(cookie)
	}
	return a.serve(t, req)
}

// loggedIn reports whether the cookie opens the dashboard.
func (a *authApp) loggedIn(t *testing.T, cookie *http.Cookie) bool {
	t.Helper()
	return a.request(t, http.MethodGet, "/", cookie, nil).Code == http.StatusOK
}

// TestAuth_protects_every_route checks that no page and no action works
// without a login, whatever the cookie holds.
func TestAuth_protects_every_route(t *testing.T) {
	app := newAuthApp(t)
	cookies := map[string]*http.Cookie{
		"no cookie":    nil,
		"empty":        {Name: "easyplan_session", Value: ""},
		"no base64":    {Name: "easyplan_session", Value: "%%%"},
		"wrong length": {Name: "easyplan_session", Value: "AAAA"},
		"unknown":      {Name: "easyplan_session", Value: strings.Repeat("A", 43)},
	}
	routes := []string{
		"GET /", "GET /entries", "GET /entries/new", "POST /entries", "GET /entries/1", "POST /entries/1",
		"GET /entries/1/delete", "POST /entries/1/delete", "GET /timeline", "GET /accounts", "POST /accounts",
		"GET /accounts/1", "POST /accounts/1", "POST /accounts/1/up", "POST /accounts/1/down",
		"POST /accounts/1/activate", "POST /accounts/1/deactivate", "POST /backup", "GET /logout", "POST /logout",
		"GET /unknown", "GET /loginx", "GET /login/", "GET /healthx", "DELETE /entries/1",
	}
	for name, cookie := range cookies {
		for _, route := range routes {
			method, target, _ := strings.Cut(route, " ")
			rec := app.request(t, method, target, cookie, url.Values{"name": {"Neu"}, "scope": {"all"}})
			if rec.Code != http.StatusSeeOther || !strings.HasPrefix(rec.Header().Get("Location"), "/login") {
				t.Errorf("%s: %s answers with %d to %q, want a redirect to the login",
					name, route, rec.Code, rec.Header().Get("Location"))
			}
		}
	}
	if names := accountNames(app.accounts(t)); len(names) != 3 {
		t.Errorf("a request without a login changed the accounts: %v", names)
	}
}

// TestAuth_does_not_open_a_page_through_a_public_path checks the paths that
// begin like a public one and lead somewhere else.
func TestAuth_does_not_open_a_page_through_a_public_path(t *testing.T) {
	app := newAuthApp(t)
	for _, target := range []string{"/static/../entries", "/static/%2e%2e/entries", "/static//../entries", "/health/../entries", "/login/../entries"} {
		rec := app.get(t, target)
		if rec.Code == http.StatusOK || contains(rec.Body.String(), "Lifestyle") {
			t.Errorf("GET %s answers with %d and shows a protected page", target, rec.Code)
		}
	}
}

// TestAuth_leaves_the_public_paths_open checks what works without a login.
func TestAuth_leaves_the_public_paths_open(t *testing.T) {
	app := newAuthApp(t)
	for _, target := range []string{"/health", "/login", "/static/style.css"} {
		if rec := app.get(t, target); rec.Code != http.StatusOK {
			t.Errorf("GET %s answers with %d, want %d", target, rec.Code, http.StatusOK)
		}
	}
	body := app.get(t, "/login").Body.String()
	checkNoInlineScript(t, body)
	checkNoInlineStyle(t, body)
	for _, text := range []string{"Backup", "/entries"} {
		if contains(body, text) {
			t.Errorf("the page of the login shows %q", text)
		}
	}
}

// TestLogin_opens_the_application checks the way of a visitor.
func TestLogin_opens_the_application(t *testing.T) {
	app := newAuthApp(t)
	cookie := app.login(t)
	if !cookie.HttpOnly || cookie.SameSite != http.SameSiteLaxMode || cookie.Path != "/" || cookie.Secure {
		t.Errorf("the cookie has the wrong attributes: %+v", cookie)
	}
	if cookie.MaxAge != 30*24*3600 {
		t.Errorf("the cookie lives %d seconds, want 30 days", cookie.MaxAge)
	}
	rec := app.request(t, http.MethodGet, "/", cookie, nil)
	if rec.Code != http.StatusOK || !contains(rec.Body.String(), `href="/logout"`) {
		t.Errorf("the dashboard answers with %d or has no link to the logout", rec.Code)
	}
	if got := rec.Header().Get("Cache-Control"); got != "no-store" {
		t.Errorf("the page has Cache-Control %q, want no-store", got)
	}
	if rec := app.request(t, http.MethodPost, "/accounts", cookie, url.Values{"name": {"Ferien"}}); rec.Code != http.StatusSeeOther {
		t.Errorf("the new account answers with %d", rec.Code)
	}
	if len(app.accounts(t)) != 4 {
		t.Error("the account was not created")
	}
	if rec := app.request(t, http.MethodPost, "/backup", cookie, nil); rec.Code != http.StatusOK {
		t.Errorf("the backup answers with %d", rec.Code)
	}
	if rec := app.request(t, http.MethodGet, "/login?next=/timeline", cookie, nil); rec.Header().Get("Location") != "/timeline" {
		t.Error("the login does not send a visitor on who is logged in already")
	}
}

// TestLogin_marks_the_cookie_as_secure_behind_https checks the cookie behind a
// reverse proxy that ends TLS.
func TestLogin_marks_the_cookie_as_secure_behind_https(t *testing.T) {
	app := newAuthApp(t)
	req := newRequest(http.MethodPost, "/login", strings.NewReader("password="+url.QueryEscape(testPassword)))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Origin", "https://"+testHost)
	req.Header.Set("X-Forwarded-Proto", "https")
	if !sessionCookieOf(t, app.serve(t, req)).Secure {
		t.Error("the cookie is not marked as secure")
	}
}

// TestLogin_refuses_a_foreign_origin checks that a foreign page cannot log a
// visitor in.
func TestLogin_refuses_a_foreign_origin(t *testing.T) {
	app := newAuthApp(t)
	rec := app.postFormWithOrigin(t, "/login", url.Values{"password": {testPassword}}, "http://evil.example")
	if rec.Code != http.StatusForbidden || len(rec.Result().Cookies()) != 0 {
		t.Errorf("the login answers with %d, want %d without a cookie", rec.Code, http.StatusForbidden)
	}
}

// TestLogin_limits_the_wrong_passwords checks the limit of the attempts.
func TestLogin_limits_the_wrong_passwords(t *testing.T) {
	app := newAuthApp(t)
	phone := app.login(t)
	try := func(password string) int {
		return app.postForm(t, "/login", url.Values{"password": {password}}).Code
	}
	for i := range 10 {
		if code := try("wrong"); code != http.StatusUnauthorized {
			t.Fatalf("the attempt %d answers with %d, want %d", i+1, code, http.StatusUnauthorized)
		}
	}
	if code := try(testPassword); code != http.StatusTooManyRequests {
		t.Errorf("the attempt after the limit answers with %d, want %d", code, http.StatusTooManyRequests)
	}
	if !app.loggedIn(t, phone) {
		t.Error("the limit locks out a device that is logged in")
	}
	app.now = app.now.Add(30 * time.Second)
	if code := try(testPassword); code != http.StatusSeeOther {
		t.Errorf("the attempt after the wait answers with %d, want %d", code, http.StatusSeeOther)
	}
	if code := try(""); code != http.StatusUnauthorized {
		t.Errorf("the empty password answers with %d, want %d", code, http.StatusUnauthorized)
	}
}

// TestSession_ends checks every way a session ends.
func TestSession_ends(t *testing.T) {
	t.Run("logout of one device", func(t *testing.T) {
		app := newAuthApp(t)
		phone, laptop := app.login(t), app.login(t)
		rec := app.request(t, http.MethodPost, "/logout", phone, nil)
		if sessionCookieOf(t, rec).MaxAge >= 0 {
			t.Error("the logout does not remove the cookie")
		}
		if app.loggedIn(t, phone) || !app.loggedIn(t, laptop) {
			t.Error("the logout has to end exactly the session of the device")
		}
	})
	t.Run("logout of every device", func(t *testing.T) {
		app := newAuthApp(t)
		phone, laptop := app.login(t), app.login(t)
		app.request(t, http.MethodPost, "/logout", laptop, url.Values{"scope": {"all"}})
		if app.loggedIn(t, phone) || app.loggedIn(t, laptop) {
			t.Error("a session survived the logout of every device")
		}
	})
	t.Run("30 days without a visit", func(t *testing.T) {
		app := newAuthApp(t)
		phone := app.login(t)
		app.now = app.now.Add(30*24*time.Hour - time.Second)
		if !app.loggedIn(t, phone) {
			t.Fatal("the session ended too early")
		}
		// The visit extended the session.
		app.now = app.now.Add(29 * 24 * time.Hour)
		if !app.loggedIn(t, phone) {
			t.Fatal("the visit did not extend the session")
		}
		app.now = app.now.Add(30 * 24 * time.Hour)
		if app.loggedIn(t, phone) {
			t.Error("the session is still valid")
		}
	})
	t.Run("new password", func(t *testing.T) {
		app := newAuthApp(t)
		phone := app.login(t)
		app.handler = app.handlerFor(t, app.store, testPassword)
		if !app.loggedIn(t, phone) {
			t.Error("a restart ended the session")
		}
		app.handler = app.handlerFor(t, app.store, "another long password")
		if app.loggedIn(t, phone) {
			t.Error("the session survived the change of the password")
		}
	})
}

// TestSafeNext_stays_in_the_application checks that the login cannot lead to a
// foreign page.
func TestSafeNext_stays_in_the_application(t *testing.T) {
	for next, want := range map[string]string{
		"/entries/3": "/entries/3", "/?n=90": "/?n=90", "/timeline?account=2": "/timeline?account=2",
		"": "/", "entries": "/", "//evil.example": "/", "///evil.example": "/", `/\evil.example`: "/",
		"/\t/evil.example": "/", "https://evil.example/": "/", "javascript:alert(1)": "/",
		"/login": "/", "/login?next=/": "/", "/logout": "/",
	} {
		if got := safeNext(next); got != want {
			t.Errorf("safeNext(%q) = %q, want %q", next, got, want)
		}
	}
}

// TestLogin_leads_back_to_the_page checks the whole way of the address.
func TestLogin_leads_back_to_the_page(t *testing.T) {
	app := newAuthApp(t)
	location := app.get(t, "/timeline?account=2").Header().Get("Location")
	if location != "/login?next=%2Ftimeline%3Faccount%3D2" {
		t.Fatalf("the redirect leads to %q", location)
	}
	if body := app.get(t, location).Body.String(); !contains(body, `value="/timeline?account=2"`) {
		t.Error("the form does not hold the address of the page")
	}
	for next, want := range map[string]string{"/timeline?account=2": "/timeline?account=2", "//evil.example": "/"} {
		rec := app.postForm(t, "/login", url.Values{"password": {testPassword}, "next": {next}})
		if got := rec.Header().Get("Location"); got != want {
			t.Errorf("the login with %q leads to %q, want %q", next, got, want)
		}
	}
}

// TestBackup_accepts_the_password_of_a_script checks the way of a cron job.
func TestBackup_accepts_the_password_of_a_script(t *testing.T) {
	app := newAuthApp(t)
	send := func(target, password string) *httptest.ResponseRecorder {
		req := newRequest(http.MethodPost, target, nil)
		req.Header.Set("Origin", testOrigin)
		req.SetBasicAuth("backup", password)
		return app.serve(t, req)
	}
	if rec := send("/backup", testPassword); rec.Code != http.StatusOK || !strings.HasPrefix(rec.Body.String(), "SQLite format 3") {
		t.Errorf("the backup answers with %d", rec.Code)
	}
	if rec := send("/accounts/1/deactivate", testPassword); rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != "/login" {
		t.Error("the password of a script opens more than the backup")
	}
	for range 10 {
		if rec := send("/backup", "wrong"); rec.Code != http.StatusUnauthorized {
			t.Fatalf("the wrong password answers with %d", rec.Code)
		}
	}
	if rec := send("/backup", testPassword); rec.Code != http.StatusTooManyRequests {
		t.Errorf("the limit does not count for the backup: %d", rec.Code)
	}
}
