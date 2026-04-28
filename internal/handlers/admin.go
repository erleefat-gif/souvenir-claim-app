package handlers

import (
	"net/http"
	appsession "souvenir-claim-app/internal/session"

	"github.com/gorilla/csrf"
	"github.com/gorilla/sessions"
)

func AdminDashboard(w http.ResponseWriter, r *http.Request) {
	// 显式获取 Token 确保 CSRF Cookie 被设置并发送给客户端
	w.Header().Set("X-CSRF-Token", csrf.Token(r))
	http.ServeFile(w, r, "web/public/admin/admin.html")
}

func LogoutHandler(store sessions.Store) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		session, err := appsession.Get(store, r)
		if err != nil {
			writeJSONError(w, http.StatusInternalServerError, "会话读取失败")
			return
		}

		session.Values["isLoggedIn"] = false
		delete(session.Values, "userID")
		delete(session.Values, "username")
		session.Options.MaxAge = -1

		if err := sessions.Save(r, w); err != nil {
			writeJSONError(w, http.StatusInternalServerError, "会话清除失败")
			return
		}

		writeJSON(w, http.StatusOK, map[string]string{"status": "success"})
	}
}
