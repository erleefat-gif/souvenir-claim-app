package session

import (
	"net/http"
	"strings"

	"github.com/gorilla/sessions"
)

const CookieName = "souvenir_session"

type CookieOptions struct {
	Secure   bool
	Domain   string
	SameSite string
}

func NewCookieStore(secret string, options CookieOptions) *sessions.CookieStore {
	store := sessions.NewCookieStore([]byte(secret))
	store.Options = &sessions.Options{
		Path:     "/",
		MaxAge:   86400 * 7,
		HttpOnly: true,
		Secure:   options.Secure,
		Domain:   strings.TrimSpace(options.Domain),
		SameSite: parseSameSite(options.SameSite),
	}
	return store
}

func parseSameSite(value string) http.SameSite {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "none":
		return http.SameSiteNoneMode
	case "lax":
		return http.SameSiteLaxMode
	case "default":
		return http.SameSiteDefaultMode
	default:
		return http.SameSiteStrictMode
	}
}

func Get(store sessions.Store, r *http.Request) (*sessions.Session, error) {
	s, err := store.Get(r, CookieName)
	if err == nil {
		return s, nil
	}

	// 兼容旧签名/损坏 Cookie：回退创建新会话，避免直接 500。
	return store.New(r, CookieName)
}

func GetLoginStatus(s sessions.Session) bool {
	if auth, ok := s.Values["isLoggedIn"].(bool); ok {
		return auth
	}
	return false
}

func DestroySession(w http.ResponseWriter, r *http.Request, s sessions.Session) {
	s.Options.MaxAge = -1
	s.Save(r, w)
}
