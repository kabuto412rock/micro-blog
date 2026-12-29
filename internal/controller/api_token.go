package controller

import (
	"crypto/hmac"
	"crypto/sha256"
	"net/http"
	"strings"
	"time"

	"github.com/gin-contrib/sessions"
	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"
)

const (
	apiTokenIssuer    = "micro-blog"
	apiTokenAudience  = "micro-blog-api"
	apiTokenLifetime  = 15 * time.Minute
	apiUserContextKey = "api_user_id"
)

type apiTokenResponse struct {
	AccessToken string `json:"access_token"`
	TokenType   string `json:"token_type"`
	ExpiresIn   int64  `json:"expires_in"`
}

func deriveAPITokenKey(sessionSecret string) []byte {
	mac := hmac.New(sha256.New, []byte(sessionSecret))
	_, _ = mac.Write([]byte("micro-blog/api-access-token-signing-key/v1"))
	return mac.Sum(nil)
}

func issueAPIToken(sessionSecret, userID string, now time.Time) (apiTokenResponse, error) {
	claims := jwt.RegisteredClaims{
		Issuer:    apiTokenIssuer,
		Subject:   userID,
		Audience:  jwt.ClaimStrings{apiTokenAudience},
		IssuedAt:  jwt.NewNumericDate(now),
		NotBefore: jwt.NewNumericDate(now),
		ExpiresAt: jwt.NewNumericDate(now.Add(apiTokenLifetime)),
	}
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	signed, err := token.SignedString(deriveAPITokenKey(sessionSecret))
	if err != nil {
		return apiTokenResponse{}, err
	}
	return apiTokenResponse{
		AccessToken: signed,
		TokenType:   "Bearer",
		ExpiresIn:   int64(apiTokenLifetime.Seconds()),
	}, nil
}

func parseAPIToken(sessionSecret, tokenString string, now time.Time) (string, error) {
	claims := &jwt.RegisteredClaims{}
	token, err := jwt.ParseWithClaims(tokenString, claims, func(token *jwt.Token) (interface{}, error) {
		if token.Method != jwt.SigningMethodHS256 {
			return nil, jwt.ErrTokenSignatureInvalid
		}
		return deriveAPITokenKey(sessionSecret), nil
	},
		jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}),
		jwt.WithIssuer(apiTokenIssuer),
		jwt.WithAudience(apiTokenAudience),
		jwt.WithExpirationRequired(),
		jwt.WithTimeFunc(func() time.Time { return now }),
	)
	if err != nil {
		return "", err
	}
	if !token.Valid || claims.Subject == "" {
		return "", jwt.ErrTokenInvalidClaims
	}
	return claims.Subject, nil
}

func (e *Env) RegisterAPI(router *gin.RouterGroup, session gin.HandlerFunc, sessionSecret string) {
	router.POST("/login", e.apiLogin(sessionSecret))
	router.GET("/token", session, e.apiSessionToken(sessionSecret))

	protected := router.Group("")
	protected.Use(apiBearerAuth(sessionSecret))
	protected.GET("/articles", e.apiListArticles)
	protected.POST("/articles", e.apiCreateArticle)
	protected.GET("/articles/:id", e.apiGetArticle)
	protected.PATCH("/articles/:id", e.apiUpdateArticle)
	protected.DELETE("/articles/:id", e.apiDeleteArticle)
}

func (e *Env) apiLogin(sessionSecret string) gin.HandlerFunc {
	return func(c *gin.Context) {
		var request struct {
			UserID   string `json:"userID"`
			Password string `json:"password"`
		}
		if err := bindAPIJSON(c, &request); err != nil {
			writeAPIError(c, http.StatusBadRequest, "invalid JSON request")
			return
		}
		user, ok := authenticate(e.GetUserByID, request.UserID, request.Password)
		if !ok {
			writeAPIError(c, http.StatusUnauthorized, "invalid credentials")
			return
		}
		writeAPIToken(c, sessionSecret, user.UserID)
	}
}

func (e *Env) apiSessionToken(sessionSecret string) gin.HandlerFunc {
	return func(c *gin.Context) {
		userID, ok := sessionsUserID(c)
		if !ok {
			writeAPIError(c, http.StatusUnauthorized, "unauthorized")
			return
		}
		writeAPIToken(c, sessionSecret, userID)
	}
}

func writeAPIToken(c *gin.Context, sessionSecret, userID string) {
	token, err := issueAPIToken(sessionSecret, userID, time.Now())
	if err != nil {
		writeAPIError(c, http.StatusInternalServerError, "could not issue access token")
		return
	}
	c.Header("Cache-Control", "no-store")
	c.JSON(http.StatusOK, token)
}

func apiBearerAuth(sessionSecret string) gin.HandlerFunc {
	return func(c *gin.Context) {
		parts := strings.Fields(c.GetHeader("Authorization"))
		if len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") {
			writeAPIError(c, http.StatusUnauthorized, "bearer token required")
			return
		}
		userID, err := parseAPIToken(sessionSecret, parts[1], time.Now())
		if err != nil {
			writeAPIError(c, http.StatusUnauthorized, "invalid or expired access token")
			return
		}
		c.Set(apiUserContextKey, userID)
		c.Next()
	}
}

func sessionsUserID(c *gin.Context) (string, bool) {
	id, ok := sessions.Default(c).Get(UserKey).(string)
	return id, ok && id != ""
}
