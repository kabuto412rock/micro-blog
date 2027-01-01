package internal

import (
	"fmt"
	"log"
	"net/http"
	"os"
	"time"

	"github.com/gin-contrib/sessions"
	"github.com/gin-contrib/sessions/cookie"
	"github.com/gin-gonic/gin"
	"github.com/kabuto412rock/microblog/internal/config"
	"github.com/kabuto412rock/microblog/internal/controller"
	csrf "github.com/utrack/gin-csrf"
)

type Server struct {
	config *config.Config
	engine *gin.Engine
}

func NewServer(config *config.Config, env *controller.Env) *Server {
	r := gin.New()
	// 只有設定過的反向代理可以提供訪客 IP，沒有設定時一律採用直接連線的位址
	r.RemoteIPHeaders = []string{"X-Forwarded-For"}
	if err := r.SetTrustedProxies(config.Security.TrustedProxies); err != nil {
		log.Fatal("Invalid trusted proxies: ", err) // 讀取設定時已檢查過格式
	}
	r.Use(controller.SecurityHeaders(config.Security.CookieSecure))
	r.LoadHTMLGlob("internal/template/*")

	// 使用紀錄CookieSession的中介層
	store := cookie.NewStore([]byte(config.Security.SessionSecret))
	store.Options(controller.SessionOptions(config.Security.CookieSecure, controller.DefaultSessionMaxAge))
	session := sessions.Sessions("mysession", store)

	api := r.Group("/api/v1")
	api.POST("/register", env.RegisterUserAPI)
	env.RegisterAPI(api, session, config.Security.SessionSecret)
	env.RegisterHumaArticles(r, api, config.Security.SessionSecret)

	// 使用CSRF驗證的中介層
	web := r.Group("", session, csrf.Middleware(
		csrf.Options{
			ErrorFunc: func(c *gin.Context) {
				c.String(400, "CSRF token mismatch")
				c.Abort()
			},
			Secret: config.Security.CSRFSecret,
		},
	))
	web.GET("/", env.PublicArticleList)
	web.GET("/articles/:id", env.PublicArticle)
	web.GET("/articles/:id/history", env.ArticleHistory)
	web.GET("/login", env.LoginPage)
	web.POST("/login", env.Login)
	web.POST("/logout", env.Logout)
	web.GET("/api/v1/csrf-token", env.CSRFToken)
	web.GET("/register", env.RegisterGET)
	web.POST("/register", env.RegisterPOST)
	web.GET("/verify-email", env.VerifyEmailGET)
	web.POST("/verify-email", env.VerifyEmailPOST)
	web.GET("/forgot-password", env.ForgotPasswordGET)
	web.POST("/forgot-password", env.ForgotPasswordPOST)
	web.GET("/reset-password", env.ResetPasswordGET)
	web.POST("/reset-password", env.ResetPasswordPOST)
	web.GET("/account/email/verify", env.AccountEmailVerifyGET)
	web.POST("/account/email/verify", env.AccountEmailVerifyPOST)

	r.Static("/js/", "internal/static/js/")
	r.Static("/css/", "internal/static/css/")
	r.Static("/img/", "internal/static/img/")
	r.Static("/assets/", "frontend/dist/assets/")

	protected := web.Group("", env.AuthRequired)
	protected.GET("/list", articleWorkspace(env.ArticleList))
	protected.GET("/account/email", env.AccountEmailGET)
	protected.POST("/account/email", env.AccountEmailPOST)
	protected.POST("/create", env.ArticleCreate)
	protected.POST("/delete", env.ArticleDelete)
	protected.POST("/update", env.ArticleEdit)
	protected.POST("/articles/:id/history/delete", env.ArticleRevisionDelete)
	return &Server{
		config: config,
		engine: r,
	}
}

func articleWorkspace(legacy gin.HandlerFunc) gin.HandlerFunc {
	const index = "frontend/dist/index.html"
	return func(c *gin.Context) {
		if info, err := os.Stat(index); err == nil && info.Mode().IsRegular() {
			c.Header("Cache-Control", "no-cache")
			c.File(index)
			return
		}
		legacy(c)
	}
}

func (s *Server) Run() {
	// 使用config產生host string
	host := fmt.Sprintf("%s:%s",
		s.config.Server.Host,
		s.config.Server.Port)

	// r 開始執行Web服務
	if err := newHTTPServer(host, s.engine).ListenAndServe(); err != nil {
		log.Fatal("Server Running Error:", err)
	}
}

// 請求內容的上限。文章 API 另有更小的限制。
const maxRequestBody = 2 << 20

// newHTTPServer 限制每個連線的時間與大小，避免少數連線占住伺服器
func newHTTPServer(address string, handler http.Handler) *http.Server {
	return &http.Server{
		Addr:              address,
		Handler:           http.MaxBytesHandler(handler, maxRequestBody),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      60 * time.Second, // 註冊時會等待寄信完成
		IdleTimeout:       2 * time.Minute,
		MaxHeaderBytes:    64 << 10,
	}
}
