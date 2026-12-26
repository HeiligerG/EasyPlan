package web

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"math"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/HeiligerG/EasyPlan/internal/store"
)

const (
	// sessionCookie is the name of the cookie that holds the token of the
	// session.
	sessionCookie = "easyplan_session"

	// sessionLifetime is the time a device stays logged in after its last
	// visit. A phone that is used now and then never has to log in again.
	sessionLifetime = 30 * 24 * time.Hour

	// sessionRenewal is the time after which a visit extends the session. The
	// database is therefore written once a day and not with every request.
	sessionRenewal = 24 * time.Hour

	// tokenBytes is the size of the random token of a session.
	tokenBytes = 32

	// loginBurst is the number of wrong passwords that are accepted in a row.
	loginBurst = 10

	// loginRefill is the time after which one more attempt is allowed. It
	// leaves less than 3000 attempts a day, far too few to guess a password.
	loginRefill = 30 * time.Second
)

// The addresses of the login.
const (
	loginPath  = "/login"
	logoutPath = "/logout"
	backupPath = "/backup"
)

// loginData holds the data of the page of the login.
type loginData struct {
	// Next is the address the visitor wanted to see.
	Next string
}

// authenticate lets only the visitors with a valid session pass.
//
// Everything is protected unless isPublic names it, so a new route is
// protected without any further step. Without a password the login is switched
// off and every request passes.
func (s *server) authenticate(next http.Handler) http.Handler {
	if s.password == "" {
		return next
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if isPublic(r.URL.Path) {
			next.ServeHTTP(w, r)
			return
		}
		// A page with the data must not appear again with the back button
		// after the logout, and no cache in between may keep it.
		w.Header().Set("Cache-Control", "no-store")

		if _, password, ok := r.BasicAuth(); ok && r.URL.Path == backupPath {
			s.authenticateScript(w, r, next, password)
			return
		}

		valid, err := s.checkSession(w, r)
		if err != nil {
			s.internalError(w, r, err)
			return
		}
		if !valid {
			http.Redirect(w, r, loginAddress(r), http.StatusSeeOther)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// isPublic reports whether a path is served without a login.
//
// The health check has to work for the container, the static files hold no
// data of the user. The mux cleans a path with dots by a redirect, so such a
// path cannot reach a protected page.
func isPublic(path string) bool {
	return path == "/health" || path == loginPath || strings.HasPrefix(path, staticPrefix)
}

// authenticateScript checks the password of a script that fetches the backup.
//
// A cron job has no session, it sends the password with HTTP Basic. The user
// name is ignored. Only the backup accepts it, and the server never asks a
// browser for it.
func (s *server) authenticateScript(w http.ResponseWriter, r *http.Request, next http.Handler, password string) {
	ok, allowed := s.checkPassword(password)
	switch {
	case !allowed:
		s.logger.Warn("login refused", "reason", "too many attempts", "remote", r.RemoteAddr)
		w.Header().Set("Retry-After", retryAfter)
		http.Error(w, "too many attempts", http.StatusTooManyRequests)
	case !ok:
		s.logger.Warn("login failed", "path", r.URL.Path, "remote", r.RemoteAddr)
		http.Error(w, "wrong password", http.StatusUnauthorized)
	default:
		next.ServeHTTP(w, r)
	}
}

// loginAddress returns the address of the login that leads back to the page
// of the request. A form cannot be repeated, so only a reading request is
// remembered.
func loginAddress(r *http.Request) string {
	if r.Method != http.MethodGet {
		return loginPath
	}
	next := safeNext(r.URL.RequestURI())
	if next == "/" {
		return loginPath
	}
	return loginPath + "?next=" + url.QueryEscape(next)
}

// safeNext returns the address when it is a page of the application, and the
// dashboard otherwise.
//
// The value comes from the address of the browser. Without the check a link
// to the login could lead to a foreign page after the login: "//host" and
// "/\host" are addresses of another host for a browser.
func safeNext(next string) string {
	parsed, err := url.Parse(next)
	if err != nil || parsed.IsAbs() || parsed.Host != "" ||
		!strings.HasPrefix(next, "/") || strings.HasPrefix(next, "//") || strings.Contains(next, `\`) ||
		parsed.Path == loginPath || parsed.Path == logoutPath {
		return "/"
	}
	return next
}

// loginPage shows the form of the login.
func (s *server) loginPage(w http.ResponseWriter, r *http.Request) {
	next := safeNext(r.URL.Query().Get("next"))
	valid, err := s.checkSession(w, r)
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	if valid || s.password == "" {
		http.Redirect(w, r, next, http.StatusSeeOther)
		return
	}
	s.renderLogin(w, http.StatusOK, next, "")
}

// renderLogin renders the form of the login with an optional message.
func (s *server) renderLogin(w http.ResponseWriter, status int, next, message string) {
	data := PageData{Title: "Anmelden", Bare: true, Data: loginData{Next: next}}
	if message != "" {
		data.Errors = map[string]string{"password": message}
	}
	w.Header().Set("Cache-Control", "no-store")
	s.render(w, status, "login", data)
}

// login checks the password and starts a session.
func (s *server) login(w http.ResponseWriter, r *http.Request) {
	if s.password == "" {
		http.Redirect(w, r, "/", http.StatusSeeOther)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxFormBytes)
	if err := r.ParseForm(); err != nil {
		s.renderLogin(w, http.StatusBadRequest, "/", "Die Eingabe konnte nicht gelesen werden.")
		return
	}
	next := safeNext(r.PostForm.Get("next"))

	ok, allowed := s.checkPassword(r.PostForm.Get("password"))
	if !allowed {
		s.logger.Warn("login refused", "reason", "too many attempts", "remote", r.RemoteAddr)
		w.Header().Set("Retry-After", retryAfter)
		s.renderLogin(w, http.StatusTooManyRequests, next, "Zu viele Versuche. Bitte in einer halben Minute noch einmal versuchen.")
		return
	}
	if !ok {
		s.logger.Warn("login failed", "path", r.URL.Path, "remote", r.RemoteAddr)
		s.renderLogin(w, http.StatusUnauthorized, next, "Das Passwort ist falsch.")
		return
	}

	token := make([]byte, tokenBytes)
	// rand.Read never returns an error, it stops the program instead.
	_, _ = rand.Read(token)
	now := s.now()
	if err := s.store.CreateSession(r.Context(), s.sessionKey(token), now, now.Add(sessionLifetime)); err != nil {
		s.internalError(w, r, err)
		return
	}
	setSessionCookie(w, r, base64.RawURLEncoding.EncodeToString(token), int(sessionLifetime.Seconds()))
	http.Redirect(w, r, next, http.StatusSeeOther)
}

// logoutPage asks whether this device or every device shall be logged out.
func (s *server) logoutPage(w http.ResponseWriter, _ *http.Request) {
	s.render(w, http.StatusOK, "logout", PageData{Title: "Abmelden"})
}

// logout ends the session of this device, or every session when the form asks
// for it. The second one is meant for a lost phone.
func (s *server) logout(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, maxFormBytes)
	var err error
	if r.PostFormValue("scope") == "all" {
		err = s.store.DeleteAllSessions(r.Context())
	} else if token, ok := sessionToken(r); ok {
		err = s.store.DeleteSession(r.Context(), s.sessionKey(token))
	}
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	setSessionCookie(w, r, "", -1)
	http.Redirect(w, r, loginPath, http.StatusSeeOther)
}

// checkSession reports whether the request belongs to a valid session, and
// extends the session when it was not extended for a day.
func (s *server) checkSession(w http.ResponseWriter, r *http.Request) (bool, error) {
	token, ok := sessionToken(r)
	if !ok {
		return false, nil
	}
	now := s.now()
	key := s.sessionKey(token)
	expires, err := s.store.SessionExpiry(r.Context(), key, now)
	if errors.Is(err, store.ErrNotFound) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if expires.Sub(now) < sessionLifetime-sessionRenewal {
		// The visitor is logged in even when the extension fails.
		if err := s.store.ExtendSession(context.WithoutCancel(r.Context()), key, now.Add(sessionLifetime)); err != nil {
			s.logger.Warn("cannot extend the session", "error", err)
			return true, nil
		}
		setSessionCookie(w, r, base64.RawURLEncoding.EncodeToString(token), int(sessionLifetime.Seconds()))
	}
	return true, nil
}

// sessionToken returns the token of the cookie of the request.
func sessionToken(r *http.Request) ([]byte, bool) {
	cookie, err := r.Cookie(sessionCookie)
	if err != nil {
		return nil, false
	}
	token, err := base64.RawURLEncoding.DecodeString(cookie.Value)
	return token, err == nil && len(token) == tokenBytes
}

// sessionKey returns the key of a session in the database.
//
// The key depends on the password as well. A new password therefore ends every
// session, and a copy of the database holds nothing to log in with.
func (s *server) sessionKey(token []byte) []byte {
	mac := hmac.New(sha256.New, []byte(s.password))
	mac.Write(token)
	return mac.Sum(nil)
}

// setSessionCookie sets the cookie of the session. A negative age removes it.
//
// The cookie is marked as secure when the browser came with HTTPS. Behind a
// reverse proxy only X-Forwarded-Proto tells that. A visitor who forges the
// header only harms the own cookie.
func setSessionCookie(w http.ResponseWriter, r *http.Request, value string, maxAge int) {
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookie,
		Value:    value,
		Path:     "/",
		MaxAge:   maxAge,
		HttpOnly: true,
		Secure:   r.TLS != nil || strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https"),
		SameSite: http.SameSiteLaxMode,
	})
}

// checkPassword compares the password in constant time.
//
// The second value is false when too many wrong passwords came before. The
// password is not looked at in that case, so the limit cannot be avoided.
func (s *server) checkPassword(password string) (ok, allowed bool) {
	if !s.attempts.take(s.now()) {
		return false, false
	}
	got, want := sha256.Sum256([]byte(password)), sha256.Sum256([]byte(s.password))
	if subtle.ConstantTimeCompare(got[:], want[:]) != 1 {
		return false, true
	}
	s.attempts.giveBack()
	return true, true
}

// retryAfter is the value of the header Retry-After in seconds. It belongs to
// loginRefill.
const retryAfter = "30"

// attemptLimit limits the attempts to log in.
//
// The limit counts for all visitors together: behind a reverse proxy every
// request has the same address, and a forwarded address can be forged. A
// device that is logged in does not notice the limit.
type attemptLimit struct {
	mu   sync.Mutex
	used float64
	last time.Time
}

// take uses one attempt and reports whether there was one left. An attempt
// counts before the password is compared, so parallel requests cannot slip
// through.
func (l *attemptLimit) take(now time.Time) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	if elapsed := now.Sub(l.last); elapsed > 0 {
		l.used = math.Max(0, l.used-elapsed.Seconds()/loginRefill.Seconds())
		l.last = now
	}
	if l.used+1 > loginBurst {
		return false
	}
	l.used++
	return true
}

// giveBack returns the attempt of a correct password.
func (l *attemptLimit) giveBack() {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.used = math.Max(0, l.used-1)
}
