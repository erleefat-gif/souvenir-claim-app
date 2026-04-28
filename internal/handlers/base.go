package handlers

import (
	"net/http"
	"path"
	"strings"

	"github.com/gorilla/csrf"
)

func RootHandler(w http.ResponseWriter, r *http.Request) {
	http.NotFound(w, r)
}

func LoginPageHandler(w http.ResponseWriter, r *http.Request) {
	// 显式获取 Token 确保 CSRF Cookie 被设置并发送给客户端
	w.Header().Set("X-CSRF-Token", csrf.Token(r))
	http.ServeFile(w, r, "web/public/admin/login.html")
}

func UserPageHandler(pageFile string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		switch pageFile {
		case "7.html",
			"lottery.html",
			"benefits.html",
			"weak-password-check.html":
		default:
			http.NotFound(w, r)
			return
		}

		http.ServeFile(w, r, path.Join("web/public/user", pageFile))
	}
}

func LegacyUserEntryHandler(stage string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		hash := strings.TrimSpace(r.URL.Query().Get("link_hash"))
		if hash == "" {
			hash = strings.TrimSpace(r.URL.Query().Get("linkHash"))
		}
		if hash == "" {
			renderClaimStatusPage(w, r, claimStatusPageData{
				Title:           "入口已迁移",
				Subtitle:        "旧版表单页面已经退出主流程。",
				Message:         "请使用新的专属链接入口访问，或联系管理员重新获取有效链接。",
				Badge:           "已迁移",
				BadgeClass:      "badge-paused",
				DetailLabel:     "当前说明",
				DetailValue:     "旧版独立表单页不再直接提供填写能力",
				SupportText:     "如果你是通过旧收藏夹或历史二维码进入，请联系后台重新分发当前活动链接。",
				BackHref:        "/",
				BackLabel:       "返回首页",
				AllowAdminRetry: true,
			}, http.StatusGone)
			return
		}

		target := "/claim/" + hash
		if stage == "form" {
			target += "/form"
		}
		http.Redirect(w, r, target, http.StatusFound)
	}
}
