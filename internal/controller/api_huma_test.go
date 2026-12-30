package controller

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

func newHumaTestRouter() *gin.Engine {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	group := router.Group("/api/v1")
	(&Env{}).RegisterHumaArticles(router, group, "test-session-secret")
	return router
}

func TestHumaOpenAPIAndDocsRoutes(t *testing.T) {
	router := newHumaTestRouter()

	openapi := httptest.NewRecorder()
	router.ServeHTTP(openapi, httptest.NewRequest(http.MethodGet, "/api/v1/openapi.json", nil))
	if openapi.Code != http.StatusOK {
		t.Fatalf("OpenAPI status = %d, want 200; body: %s", openapi.Code, openapi.Body.String())
	}
	var document struct {
		Servers []struct {
			URL string `json:"url"`
		} `json:"servers"`
		Components struct {
			SecuritySchemes map[string]struct {
				Type         string `json:"type"`
				Scheme       string `json:"scheme"`
				BearerFormat string `json:"bearerFormat"`
			} `json:"securitySchemes"`
		} `json:"components"`
		Paths map[string]map[string]struct {
			Security []map[string][]string `json:"security"`
		} `json:"paths"`
	}
	if err := json.Unmarshal(openapi.Body.Bytes(), &document); err != nil {
		t.Fatalf("decode OpenAPI: %v", err)
	}
	if len(document.Servers) != 1 || document.Servers[0].URL != "/api/v1" {
		t.Fatalf("OpenAPI servers = %#v, want base /api/v1", document.Servers)
	}
	scheme, ok := document.Components.SecuritySchemes["bearerAuth"]
	if !ok || scheme.Type != "http" || scheme.Scheme != "bearer" || scheme.BearerFormat != "JWT" {
		t.Fatalf("unexpected bearer security scheme: %#v", scheme)
	}
	for _, path := range []string{"/articles", "/articles/{id}", "/me"} {
		methods, ok := document.Paths[path]
		if !ok {
			t.Errorf("OpenAPI is missing path %q", path)
			continue
		}
		for method, operation := range methods {
			if len(operation.Security) == 0 {
				t.Errorf("%s %s is missing Bearer security metadata", method, path)
			}
		}
	}

	docs := httptest.NewRecorder()
	router.ServeHTTP(docs, httptest.NewRequest(http.MethodGet, "/api/v1/docs", nil))
	if docs.Code != http.StatusOK || !strings.Contains(docs.Body.String(), `"/api/v1/openapi.json"`) {
		t.Fatalf("docs route status/body do not point to the mounted OpenAPI document: status=%d body=%s", docs.Code, docs.Body.String())
	}
}

func TestHumaArticleEndpointsRequireBearerToken(t *testing.T) {
	router := newHumaTestRouter()
	response := httptest.NewRecorder()
	router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/v1/articles", nil))
	if response.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want 401; body: %s", response.Code, response.Body.String())
	}
	if !strings.Contains(response.Body.String(), `"error":"bearer token required"`) {
		t.Fatalf("unexpected unauthorized response: %s", response.Body.String())
	}
}
