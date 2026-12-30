package controller

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"
	"github.com/kabuto412rock/microblog/internal/account"
)

func TestIssueAndParseAPIToken(t *testing.T) {
	now := time.Date(2025, time.January, 2, 3, 4, 5, 0, time.UTC)
	response, err := issueAPIToken("session secret", "user-123", 7, now)
	if err != nil {
		t.Fatalf("issueAPIToken returned an error: %v", err)
	}
	if response.TokenType != "Bearer" || response.ExpiresIn != int64(apiTokenLifetime.Seconds()) {
		t.Fatalf("unexpected token response: %#v", response)
	}
	claims, err := parseAPIToken("session secret", response.AccessToken, now)
	if err != nil {
		t.Fatalf("parseAPIToken returned an error: %v", err)
	}
	if claims.Subject != "user-123" || claims.AuthVersion != 7 {
		t.Fatalf("got subject/version %q/%d, want user-123/7", claims.Subject, claims.AuthVersion)
	}
}

func TestParseAPITokenRejectsInvalidTokens(t *testing.T) {
	now := time.Date(2025, time.January, 2, 3, 4, 5, 0, time.UTC)
	valid, err := issueAPIToken("session secret", "user-123", 0, now)
	if err != nil {
		t.Fatal(err)
	}
	noExpiration, err := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.RegisteredClaims{
		Issuer:   apiTokenIssuer,
		Subject:  "user-123",
		Audience: jwt.ClaimStrings{apiTokenAudience},
	}).SignedString(deriveAPITokenKey("session secret"))
	if err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name   string
		secret string
		token  string
		now    time.Time
	}{
		{name: "wrong signing key", secret: "another secret", token: valid.AccessToken, now: now},
		{name: "expired", secret: "session secret", token: valid.AccessToken, now: now.Add(apiTokenLifetime)},
		{name: "missing expiration", secret: "session secret", token: noExpiration, now: now},
		{name: "malformed", secret: "session secret", token: "bad.token.value", now: now},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if claims, err := parseAPIToken(test.secret, test.token, test.now); err == nil {
				t.Fatalf("accepted invalid token for user %q", claims.Subject)
			}
		})
	}
}

func TestAPIBearerAuthRejectsMissingAndMalformedAuthorization(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.GET("/articles", apiBearerAuth("session secret", func(context.Context, string) (int64, error) { return 0, nil }), func(c *gin.Context) {
		c.Status(http.StatusNoContent)
	})

	for _, authorization := range []string{"", "Basic abc", "Bearer", "Bearer token extra"} {
		recorder := httptest.NewRecorder()
		request := httptest.NewRequest(http.MethodGet, "/articles", nil)
		request.Header.Set("Authorization", authorization)
		router.ServeHTTP(recorder, request)
		if recorder.Code != http.StatusUnauthorized {
			t.Errorf("Authorization %q returned status %d, want %d", authorization, recorder.Code, http.StatusUnauthorized)
		}
	}
}

func TestAPIBearerAuthRejectsRevokedAndMissingUsers(t *testing.T) {
	gin.SetMode(gin.TestMode)
	now := time.Now().UTC()
	issued, err := issueAPIToken("session secret", "user-123", 2, now)
	if err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		name       string
		lookup     func(context.Context, string) (int64, error)
		wantStatus int
	}{
		{name: "revoked version", lookup: func(context.Context, string) (int64, error) { return 3, nil }, wantStatus: http.StatusUnauthorized},
		{name: "missing user", lookup: func(context.Context, string) (int64, error) { return 0, account.ErrNotFound }, wantStatus: http.StatusUnauthorized},
		{name: "database unavailable", lookup: func(context.Context, string) (int64, error) { return 0, errors.New("database unavailable") }, wantStatus: http.StatusServiceUnavailable},
		{name: "current version", lookup: func(context.Context, string) (int64, error) { return 2, nil }, wantStatus: http.StatusNoContent},
	} {
		t.Run(test.name, func(t *testing.T) {
			router := gin.New()
			router.GET("/articles", apiBearerAuth("session secret", test.lookup), func(c *gin.Context) {
				c.Status(http.StatusNoContent)
			})
			recorder := httptest.NewRecorder()
			request := httptest.NewRequest(http.MethodGet, "/articles", nil)
			request.Header.Set("Authorization", "Bearer "+issued.AccessToken)
			router.ServeHTTP(recorder, request)
			if recorder.Code != test.wantStatus {
				t.Fatalf("got status %d, want %d", recorder.Code, test.wantStatus)
			}
		})
	}
}
