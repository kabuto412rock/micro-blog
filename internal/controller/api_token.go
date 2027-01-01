package controller

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/gin-contrib/sessions"
	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"
	"github.com/kabuto412rock/microblog/internal/account"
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

type apiTokenClaims struct {
	jwt.RegisteredClaims
	AuthVersion int64 `json:"auth_version"`
}

func issueAPIToken(sessionSecret, userID string, authVersion int64, now time.Time) (apiTokenResponse, error) {
	claims := apiTokenClaims{
		RegisteredClaims: jwt.RegisteredClaims{
			Issuer:    apiTokenIssuer,
			Subject:   userID,
			Audience:  jwt.ClaimStrings{apiTokenAudience},
			IssuedAt:  jwt.NewNumericDate(now),
			NotBefore: jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(now.Add(apiTokenLifetime)),
		},
		AuthVersion: authVersion,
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

func parseAPIToken(sessionSecret, tokenString string, now time.Time) (apiTokenClaims, error) {
	claims := &apiTokenClaims{}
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
		return apiTokenClaims{}, err
	}
	if !token.Valid || claims.Subject == "" {
		return apiTokenClaims{}, jwt.ErrTokenInvalidClaims
	}
	return *claims, nil
}

func (e *Env) RegisterAPI(router *gin.RouterGroup, session gin.HandlerFunc, sessionSecret string) {
	router.POST("/login", e.apiLogin(sessionSecret))
	router.GET("/token", session, e.apiSessionToken(sessionSecret))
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
		user, err := e.accounts.Authenticate(c.Request.Context(), request.UserID, request.Password, clientRemoteIP(c))
		if err != nil {
			status, message := loginFailure(c, err)
			writeAPIError(c, status, message.api)
			return
		}
		writeAPIToken(c, sessionSecret, user.UserID, user.AuthVersion)
	}
}

func (e *Env) apiSessionToken(sessionSecret string) gin.HandlerFunc {
	return func(c *gin.Context) {
		userID, authVersion, ok := sessionsUserID(c)
		if !ok {
			writeAPIError(c, http.StatusUnauthorized, "unauthorized")
			return
		}
		currentVersion, err := e.currentAuthVersion(c.Request.Context(), userID)
		if err != nil {
			if !errors.Is(err, account.ErrNotFound) {
				writeAPIError(c, http.StatusServiceUnavailable, "authentication is temporarily unavailable")
				return
			}
			clearLoginSession(c, sessions.Default(c), e.cookieSecure)
			writeAPIError(c, http.StatusUnauthorized, "login session is no longer valid")
			return
		}
		if currentVersion != authVersion {
			clearLoginSession(c, sessions.Default(c), e.cookieSecure)
			writeAPIError(c, http.StatusUnauthorized, "login session is no longer valid")
			return
		}
		writeAPIToken(c, sessionSecret, userID, currentVersion)
	}
}

func writeAPIToken(c *gin.Context, sessionSecret, userID string, authVersion int64) {
	token, err := issueAPIToken(sessionSecret, userID, authVersion, time.Now())
	if err != nil {
		writeAPIError(c, http.StatusInternalServerError, "could not issue access token")
		return
	}
	c.Header("Cache-Control", "no-store")
	c.JSON(http.StatusOK, token)
}

func apiBearerAuth(sessionSecret string, currentAuthVersion func(context.Context, string) (int64, error)) gin.HandlerFunc {
	return func(c *gin.Context) {
		userID, status, message := validateAPIBearer(c.Request.Context(), c.GetHeader("Authorization"), sessionSecret, currentAuthVersion)
		if status != 0 {
			writeAPIError(c, status, message)
			return
		}
		c.Set(apiUserContextKey, userID)
		c.Next()
	}
}

func validateAPIBearer(ctx context.Context, authorization, sessionSecret string, currentAuthVersion func(context.Context, string) (int64, error)) (string, int, string) {
	parts := strings.Fields(authorization)
	if len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") {
		return "", http.StatusUnauthorized, "bearer token required"
	}
	claims, err := parseAPIToken(sessionSecret, parts[1], time.Now())
	if err != nil {
		return "", http.StatusUnauthorized, "invalid or expired access token"
	}
	currentVersion, err := currentAuthVersion(ctx, claims.Subject)
	if err != nil {
		if !errors.Is(err, account.ErrNotFound) {
			return "", http.StatusServiceUnavailable, "authentication is temporarily unavailable"
		}
		return "", http.StatusUnauthorized, "invalid or revoked access token"
	}
	if claims.AuthVersion != currentVersion {
		return "", http.StatusUnauthorized, "invalid or revoked access token"
	}
	return claims.Subject, 0, ""
}

func sessionsUserID(c *gin.Context) (string, int64, bool) {
	session := sessions.Default(c)
	id, ok := session.Get(UserKey).(string)
	if !ok || id == "" {
		return "", 0, false
	}
	return id, sessionAuthVersion(session), true
}
