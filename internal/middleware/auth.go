package middleware

import (
	"net/http"
	"strings"
	appsession "souvenir-claim-app/internal/session"

	"github.com/gorilla/sessions"
)

func AuthRequired(store sessions.Store) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			session, _ := appsession.Get(store, r)
			if auth, ok := session.Values["isLoggedIn"].(bool); !ok || !auth {
				if prefersHTML(r) {
					http.Redirect(w, r, "/admin/login", http.StatusSeeOther)
					return
				}

				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusUnauthorized)
				_, _ = w.Write([]byte(`{"error":"需要先登录"}`))
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

func prefersHTML(r *http.Request) bool {
	accept := r.Header.Get("Accept")
	return strings.Contains(accept, "text/html") && !strings.Contains(accept, "application/json")
}
