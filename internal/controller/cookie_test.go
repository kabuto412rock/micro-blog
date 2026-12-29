package controller

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-contrib/sessions"
	"github.com/gin-contrib/sessions/cookie"
	"github.com/gin-gonic/gin"
)

func findCookie(t *testing.T, resp *http.Response, name string) *http.Cookie {
	t.Helper()
	for _, c := range resp.Cookies() {
		if c.Name == name {
			return c
		}
	}
	t.Fatalf("cookie %q not set; Set-Cookie = %v", name, resp.Header.Values("Set-Cookie"))
	return nil
}

func rawSetCookie(resp *http.Response, name string) string {
	for _, v := range resp.Header.Values("Set-Cookie") {
		if strings.HasPrefix(v, name+"=") {
			return v
		}
	}
	return ""
}

// newSessionEngine 以與 internal.NewServer 相同的方式設定 session store，並模擬 Login 寫入 session
func newSessionEngine(secure bool) *gin.Engine {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	store := cookie.NewStore([]byte(strings.Repeat("k", 32)))
	store.Options(SessionOptions(secure, DefaultSessionMaxAge))
	r.Use(sessions.Sessions("mysession", store))
	r.GET("/anon", func(c *gin.Context) {
		s := sessions.Default(c)
		s.Set("csrf", "x")
		_ = s.Save()
	})
	r.GET("/login", func(c *gin.Context) {
		s := sessions.Default(c)
		s.Set(UserKey, "alice")
		s.Options(SessionOptions(secure, LoginSessionMaxAge))
		_ = s.Save()
		setUserNameCookie(c, "Alice", secure)
	})
	return r
}

func TestCookiesSameSiteAndSecure(t *testing.T) {
	for _, secure := range []bool{false, true} {
		r := newSessionEngine(secure)
		for _, path := range []string{"/anon", "/login"} {
			w := httptest.NewRecorder()
			r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, path, nil))
			resp := w.Result()

			names := []string{"mysession"}
			if path == "/login" {
				names = append(names, UserNameKey)
			}
			for _, name := range names {
				c := findCookie(t, resp, name)
				raw := rawSetCookie(resp, name)
				if c.SameSite != http.SameSiteLaxMode || !strings.Contains(raw, "SameSite=Lax") {
					t.Errorf("secure=%v %s %s: SameSite not Lax: %q", secure, path, name, raw)
				}
				if c.Secure != secure {
					t.Errorf("secure=%v %s %s: Secure = %v: %q", secure, path, name, c.Secure, raw)
				}
				if !c.HttpOnly {
					t.Errorf("secure=%v %s %s: HttpOnly missing: %q", secure, path, name, raw)
				}
				if c.Domain != "" {
					t.Errorf("%s cookie should be host-only, got domain %q", name, c.Domain)
				}
			}
			if path == "/login" {
				if c := findCookie(t, resp, "mysession"); c.MaxAge != LoginSessionMaxAge {
					t.Errorf("login session MaxAge = %d, want %d", c.MaxAge, LoginSessionMaxAge)
				}
			}
		}
	}
}
