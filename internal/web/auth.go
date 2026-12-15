package web

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"adediiji.uk/uos-pike-textile-dss/internal/store"
	"adediiji.uk/uos-pike-textile-dss/internal/user"
)

const (
	cookieName = "pike_session"
	sessionTTL = 12 * time.Hour
)

func (s *Server) sign(payload string) string {
	m := hmac.New(sha256.New, s.cfg.Secret)
	m.Write([]byte(payload))
	return base64.RawURLEncoding.EncodeToString(m.Sum(nil))
}

func (s *Server) token(uid int64, exp time.Time) string {
	p := fmt.Sprintf("%d.%d", uid, exp.Unix())
	return p + "." + s.sign(p)
}

// verify returns the user id in a token if the signature is valid and the
// token has not expired.
func (s *Server) verify(tok string, now time.Time) (int64, bool) {
	parts := strings.Split(tok, ".")
	if len(parts) != 3 {
		return 0, false
	}
	p := parts[0] + "." + parts[1]
	if !hmac.Equal([]byte(s.sign(p)), []byte(parts[2])) {
		return 0, false
	}
	uid, err1 := strconv.ParseInt(parts[0], 10, 64)
	exp, err2 := strconv.ParseInt(parts[1], 10, 64)
	if err1 != nil || err2 != nil || now.Unix() > exp {
		return 0, false
	}
	return uid, true
}

// auth wraps a handler so it only runs for a signed-in user.
func (s *Server) auth(h func(http.ResponseWriter, *http.Request, *user.User)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		c, err := r.Cookie(cookieName)
		if err == nil {
			if uid, ok := s.verify(c.Value, s.svc.Now()); ok {
				if u, err := s.svc.Store.User(r.Context(), uid); err == nil {
					ctx := context.WithValue(r.Context(), ctxKey{}, u)
					h(w, r.WithContext(ctx), u)
					return
				}
			}
		}
		if strings.HasPrefix(r.URL.Path, "/api/") {
			http.Error(w, "sign in required", http.StatusUnauthorized)
			return
		}
		http.Redirect(w, r, "/login", http.StatusSeeOther)
	}
}

func (s *Server) loginPage(w http.ResponseWriter, r *http.Request) {
	users, err := s.svc.Store.Users(r.Context())
	if err != nil {
		s.fail(w, r, http.StatusInternalServerError, "Could not load users.")
		return
	}
	s.render(w, r, "login.html", http.StatusOK, view{Title: "Sign in", Body: users})
}

// login signs in as the chosen demo user. There are no passwords in the
// prototype; the roles are still enforced on every action.
func (s *Server) login(w http.ResponseWriter, r *http.Request) {
	uid, err := strconv.ParseInt(r.FormValue("user"), 10, 64)
	if err == nil {
		_, err = s.svc.Store.User(r.Context(), uid)
	}
	if err != nil {
		http.Redirect(w, r, "/login", http.StatusSeeOther)
		return
	}
	exp := s.svc.Now().Add(sessionTTL)
	http.SetCookie(w, &http.Cookie{Name: cookieName, Value: s.token(uid, exp), Path: "/", Expires: exp,
		HttpOnly: true, Secure: s.cfg.Secure, SameSite: http.SameSiteLaxMode})
	s.svc.Store.User(r.Context(), uid)
	// _ = s.svc.Store.AddAudit(r.Context(), s.svc.Now(), u.Name, "login", u.Role, "")
	http.Redirect(w, r, "/quotes", http.StatusSeeOther)
}

func (s *Server) logout(w http.ResponseWriter, r *http.Request) {
	http.SetCookie(w, &http.Cookie{Name: cookieName, Value: "", Path: "/", MaxAge: -1, HttpOnly: true, Secure: s.cfg.Secure, SameSite: http.SameSiteLaxMode})
	http.Redirect(w, r, "/login", http.StatusSeeOther)
}

var _ = store.ErrNotFound
