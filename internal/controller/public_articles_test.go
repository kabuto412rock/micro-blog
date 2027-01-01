package controller

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/kabuto412rock/microblog/internal/markdown"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-contrib/sessions"
	"github.com/gin-contrib/sessions/cookie"
	"github.com/gin-gonic/gin"
	"github.com/kabuto412rock/microblog/internal/account"
	"github.com/kabuto412rock/microblog/internal/article"
)

type publicRepositoryFake struct {
	article.Repository
	page  article.Page
	value article.Article
	err   error
	index int

	revisions []article.Revision
}

func (r *publicRepositoryFake) ListPublic(_ context.Context, index, size int) (article.Page, error) {
	r.index = index
	page := r.page
	page.Index, page.Size = index, size
	return page, r.err
}

func (r *publicRepositoryFake) Get(context.Context, int) (article.Article, error) {
	return r.value, r.err
}

func (r *publicRepositoryFake) ListRevisions(context.Context, int) ([]article.Revision, error) {
	return r.revisions, r.err
}

func (r *publicRepositoryFake) GetRevision(_ context.Context, _, number int) (article.Revision, error) {
	for _, revision := range r.revisions {
		if revision.Number == number {
			return revision, nil
		}
	}
	return article.Revision{}, article.ErrNotFound
}

func (r *publicRepositoryFake) GetPublic(context.Context, int) (article.Article, error) {
	return r.value, r.err
}

// visit 以沒有登入的訪客開啟公開頁
func visit(repo article.Repository, path string) *httptest.ResponseRecorder {
	gin.SetMode(gin.TestMode)
	env := &Env{articles: article.NewService(repo)}
	r := gin.New()
	r.LoadHTMLGlob("../template/*")
	r.Use(sessions.Sessions("mysession", cookie.NewStore([]byte(strings.Repeat("k", 32)))))
	r.GET("/", env.PublicArticleList)
	r.GET("/articles/:id", env.PublicArticle)
	r.GET("/articles/:id/history", env.ArticleHistory)
	recorder := httptest.NewRecorder()
	r.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, path, nil))
	return recorder
}

func assertContains(t *testing.T, body string, wants ...string) {
	t.Helper()
	for _, want := range wants {
		if !strings.Contains(body, want) {
			t.Errorf("page is missing %q", want)
		}
	}
}

func TestPublicArticleShowsMarkdownToVisitors(t *testing.T) {
	response := visit(&publicRepositoryFake{value: article.Article{
		ID: 7, OwnerID: "login-id", AuthorName: "Alice", Title: "A <b>title</b>", Public: true,
		Content:    "## Heading\n\nfirst\nsecond **bold**\n\n<script>alert(1)</script>\n\n[bad](javascript:alert(1))",
		CreateTime: time.Date(2020, 2, 10, 17, 0, 0, 0, time.UTC), // 台灣時間為 2 月 11 日
		EditTime:   time.Date(2026, 12, 30, 1, 0, 0, 0, time.UTC),
	}}, "/articles/7")
	body := response.Body.String()
	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", response.Code)
	}
	assertContains(t, body, "A &lt;b&gt;title&lt;/b&gt;", "<h2>Heading</h2>", "first<br>", "<strong>bold</strong>",
		"&lt;script&gt;alert(1)", "Alice", "2020 年 2 月 11 日", "2026 年 12 月 30 日", `property="og:title"`, `href="/login"`, "</html>")
	for _, unwanted := range []string{"<script>alert", "javascript:", "login-id", `action="/logout"`} {
		if strings.Contains(body, unwanted) {
			t.Errorf("page must not contain %q", unwanted)
		}
	}
	if cookies := response.Result().Cookies(); len(cookies) != 0 {
		t.Errorf("visitor received cookies: %v", cookies)
	}
}

func TestPublicArticleHidesMissingAndPrivateArticles(t *testing.T) {
	for name, test := range map[string]struct {
		path string
		repo *publicRepositoryFake
	}{
		"missing": {"/articles/7", &publicRepositoryFake{err: article.ErrNotFound}},
		"private": {"/articles/7", &publicRepositoryFake{value: article.Article{ID: 7, Title: "Secret plan"}}},
		"zero id": {"/articles/0", &publicRepositoryFake{}},
		"text id": {"/articles/x", &publicRepositoryFake{}},
	} {
		t.Run(name, func(t *testing.T) {
			response := visit(test.repo, test.path)
			if response.Code != http.StatusNotFound {
				t.Errorf("status = %d, want 404", response.Code)
			}
			assertContains(t, response.Body.String(), "找不到這篇文章", `href="/"`, "</html>")
			if strings.Contains(response.Body.String(), "Secret plan") {
				t.Error("page exposes a private article")
			}
		})
	}
}

func TestPublicArticleListPages(t *testing.T) {
	repo := &publicRepositoryFake{page: article.Page{TotalCount: 11, Articles: []article.Article{
		{ID: 7, Title: "Hello", Content: "# Intro\n\nSome **bold** text", Public: true},
	}}}
	response := visit(repo, "/?page=2")
	if response.Code != http.StatusOK || repo.index != 2 {
		t.Fatalf("status = %d, page = %d; want 200 and page 2", response.Code, repo.index)
	}
	assertContains(t, response.Body.String(), `href="/articles/7"`, "Intro Some bold text", "已停用的帳號", `href="/?page=1"`, `<span aria-current="page">2</span>`)

	repo = &publicRepositoryFake{}
	assertContains(t, visit(repo, "/?page=x").Body.String(), "還沒有公開的文章")
	if repo.index != 1 {
		t.Errorf("invalid page = %d, want 1", repo.index)
	}
}

func TestPublicPagesHideStorageErrors(t *testing.T) {
	for _, path := range []string{"/", "/articles/7"} {
		response := visit(&publicRepositoryFake{err: errors.New("db secret detail")}, path)
		if response.Code != http.StatusInternalServerError || strings.Contains(response.Body.String(), "secret") {
			t.Errorf("%s: got %d, want 500 without internal details", path, response.Code)
		}
		assertContains(t, response.Body.String(), "請稍後再試", "</html>")
	}
}

func TestMarkdownExcerpt(t *testing.T) {
	for _, test := range []struct{ source, want string }{
		{"第一行\n第二行", "第一行 第二行"},
		{"- a\n- [link](https://example.com)", "a link"},
		{"一二三四五六七八九十十一", "一二三四五六七八九十…"},
		{"", ""},
	} {
		if got := markdown.Excerpt(test.source, 10); got != test.want {
			t.Errorf("markdown.Excerpt(%q) = %q, want %q", test.source, got, test.want)
		}
	}
	// 在多位元組字元中間截斷時不可產生亂碼
	if got := markdown.Excerpt(strings.Repeat("字", 5000), 2000); strings.ContainsRune(got, '\uFFFD') {
		t.Error("excerpt contains a broken character")
	}
}

type accountRepositoryFake struct{ account.Repository }

func (accountRepositoryFake) Get(context.Context, string) (account.Account, error) {
	return account.Account{UserID: "alice"}, nil
}

// 預覽必須與公開文章頁的轉換結果相同，且只有登入者能使用
func TestPreviewMatchesPublicArticle(t *testing.T) {
	gin.SetMode(gin.TestMode)
	accounts, err := account.NewService(accountRepositoryFake{}, nil, account.Options{BaseURL: "http://localhost:8080"})
	if err != nil {
		t.Fatal(err)
	}
	router := gin.New()
	(&Env{accounts: accounts}).RegisterHumaArticles(router, router.Group("/api/v1"), "secret")
	token, err := issueAPIToken("secret", "alice", 0, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	const source = "## Hi\n\n**bold** <script>alert(1)</script>"
	preview := func(authorization string) *httptest.ResponseRecorder {
		body, _ := json.Marshal(map[string]string{"content": source})
		request := httptest.NewRequest(http.MethodPost, "/api/v1/articles/preview", strings.NewReader(string(body)))
		request.Header.Set("Content-Type", "application/json")
		request.Header.Set("Authorization", authorization)
		recorder := httptest.NewRecorder()
		router.ServeHTTP(recorder, request)
		return recorder
	}

	if response := preview(""); response.Code != http.StatusUnauthorized {
		t.Errorf("without token: status = %d, want 401", response.Code)
	}
	response := preview("Bearer " + token.AccessToken)
	var result struct {
		HTML string `json:"html"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil || response.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", response.Code, response.Body.String())
	}
	assertContains(t, result.HTML, "<h2>Hi</h2>", "<strong>bold</strong>", "&lt;script&gt;")
	if listed := articleResult(article.Article{Content: source}); listed.ContentHTML != result.HTML || listed.Content != source {
		t.Errorf("article API result = %+v, want the original content and the same HTML", listed)
	}
	article := visit(&publicRepositoryFake{value: article.Article{ID: 7, Public: true, Content: source}}, "/articles/7")
	assertContains(t, article.Body.String(), result.HTML)
}

// CSP 不允許行內樣式，Markdown 轉出的 HTML 也不能使用
func TestMarkdownDoesNotUseInlineStyles(t *testing.T) {
	rendered, err := markdown.Render("| a | b |\n|:-:|--:|\n| 1 | 2 |\n\n- [x] done\n\n~~old~~ https://example.com")
	if err != nil {
		t.Fatal(err)
	}
	assertContains(t, string(rendered), `align="center"`, `align="right"`, `type="checkbox"`, "<del>old</del>", `href="https://example.com"`)
	if strings.Contains(string(rendered), "style=") {
		t.Errorf("inline style in %s", rendered)
	}
}
