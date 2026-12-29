package internal

import (
	"fmt"
	"log"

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
	r.LoadHTMLGlob("internal/template/*")

	// 使用紀錄CookieSession的中介層
	store := cookie.NewStore([]byte(config.Security.SessionSecret))
	store.Options(controller.SessionOptions(config.Security.CookieSecure, controller.DefaultSessionMaxAge))
	session := sessions.Sessions("mysession", store)

	api := r.Group("/api/v1")
	api.POST("/register", env.RegisterUserAPI)
	env.RegisterAPI(api, session, config.Security.SessionSecret)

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
	web.GET("/", env.Index)
	web.POST("/login", env.Login)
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

	protected := web.Group("", env.AuthRequired)
	protected.GET("/logout", env.Logout)
	protected.GET("/list", env.ArticleList)
	protected.GET("/account/email", env.AccountEmailGET)
	protected.POST("/account/email", env.AccountEmailPOST)
	protected.POST("/create", env.ArticleCreate)
	protected.POST("/delete", env.ArticleDelete)
	protected.POST("/update", env.ArticleEdit)
	return &Server{
		config: config,
		engine: r,
	}
}

func (s *Server) Run() {
	// 使用config產生host string
	host := fmt.Sprintf("%s:%s",
		s.config.Server.Host,
		s.config.Server.Port)

	// r 開始執行Web服務
	if err := s.engine.Run(host); err != nil {
		log.Fatal("Server Running Error:", err)
	}
}
