package handlers

import (
	"database/sql"
	"encoding/json"
	"net/http"

	"souvenir-claim-app/internal/config"
	appsession "souvenir-claim-app/internal/session"

	"github.com/gorilla/sessions"
	"golang.org/x/crypto/bcrypt"
)

func LoginHandler(cfg *config.Config, store sessions.Store, db *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var creds struct {
			Username string `json:"username"`
			Password string `json:"password"`
		}

		if err := json.NewDecoder(r.Body).Decode(&creds); err != nil {
			writeJSONError(w, http.StatusBadRequest, "无效的请求格式")
			return
		}

		if creds.Username != cfg.Admin.Username {
			writeJSONError(w, http.StatusUnauthorized, "用户名或密码错误")
			return
		}

		if err := bcrypt.CompareHashAndPassword([]byte(cfg.Admin.Password), []byte(creds.Password)); err != nil {
			writeJSONError(w, http.StatusUnauthorized, "用户名或密码错误")
			return
		}

		session, err := appsession.Get(store, r)
		if err != nil {
			writeJSONError(w, http.StatusInternalServerError, "会话初始化失败")
			return
		}

		session.Values["isLoggedIn"] = true
		session.Values["userID"] = 1
		session.Values["username"] = creds.Username

		if err := session.Save(r, w); err != nil {
			writeJSONError(w, http.StatusInternalServerError, "会话保存失败")
			return
		}

		writeJSON(w, http.StatusOK, map[string]string{"status": "success"})
	}
}
