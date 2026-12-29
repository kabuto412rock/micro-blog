package controller

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"
)

func TestIssueAndParseAPIToken(t *testing.T) {
	now := time.Date(2025, time.January, 2, 3, 4, 5, 0, time.UTC)
	response, err := issueAPIToken("session secret", "user-123", now)
	if err != nil {
		t.Fatalf("issueAPIToken returned an error: %v", err)
	}
	if response.TokenType != "Bearer" || response.ExpiresIn != int64(apiTokenLifetime.Seconds()) {
		t.Fatalf("unexpected token response: %#v", response)
	}
	userID, err := parseAPIToken("session secret", response.AccessToken, now)
	if err != nil {
		t.Fatalf("parseAPIToken returned an error: %v", err)
	}
	if userID != "user-123" {
		t.Fatalf("got user ID %q, want %q", userID, "user-123")
	}
}

func TestParseAPITokenRejectsInvalidTokens(t *testing.T) {
	now := time.Date(2025, time.January, 2, 3, 4, 5, 0, time.UTC)
	valid, err := issueAPIToken("session secret", "user-123", now)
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
			if userID, err := parseAPIToken(test.secret, test.token, test.now); err == nil {
				t.Fatalf("accepted invalid token for user %q", userID)
			}
		})
	}
}

func TestAPIBearerAuthRejectsMissingAndMalformedAuthorization(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.GET("/articles", apiBearerAuth("session secret"), func(c *gin.Context) {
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
