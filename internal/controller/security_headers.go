package controller

import (
	"strings"

	"github.com/gin-gonic/gin"
)

// contentSecurityPolicy 只執行本站的程式。樣式另允許 Pure.css 的 CDN；文章可以引用外部的 HTTPS 圖片。
var contentSecurityPolicy = strings.Join([]string{
	"default-src 'self'",
	"style-src 'self' https://unpkg.com",
	"img-src 'self' https: data:",
	"object-src 'none'",
	"base-uri 'none'",
	"form-action 'self'",
	"frame-ancestors 'none'",
}, "; ")

// SecurityHeaders 為所有回應加上瀏覽器的安全設定，個別頁面可以再設定得更嚴格。
// secure 為 true(以 HTTPS 提供服務)時，要求瀏覽器之後只用 HTTPS 連線。
func SecurityHeaders(secure bool) gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Header("Content-Security-Policy", contentSecurityPolicy)
		c.Header("X-Content-Type-Options", "nosniff")
		c.Header("X-Frame-Options", "DENY")
		c.Header("Referrer-Policy", "strict-origin-when-cross-origin")
		if secure {
			c.Header("Strict-Transport-Security", "max-age=2592000")
		}
		c.Next()
	}
}
