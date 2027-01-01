package controller

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"testing"

	"github.com/gin-contrib/sessions"
	"github.com/gin-contrib/sessions/cookie"
	"github.com/gin-gonic/gin"
	"github.com/kabuto412rock/microblog/internal/article"
)

// articleRepositoryFake 記錄表單透過文章用例送到儲存層的內容
type articleRepositoryFake struct {
	article.Repository
	found bool
	err   error
	page  article.Page

	listIndex, listSize int

	writes int
	id     int
	owner  string
	draft  article.Draft
}

func (r *articleRepositoryFake) List(_ context.Context, index, size int) (article.Page, error) {
	r.listIndex, r.listSize = index, size
	page := r.page
	page.Index, page.Size = index, size
	return page, r.err
}

func (r *articleRepositoryFake) Create(_ context.Context, owner string, draft article.Draft) (article.Article, error) {
	r.writes++
	r.owner, r.draft = owner, draft
	return article.Article{}, r.err
}

func (r *articleRepositoryFake) UpdateOwned(_ context.Context, id int, owner string, draft article.Draft) (article.Article, bool, error) {
	r.writes++
	r.id, r.owner, r.draft = id, owner, draft
	return article.Article{}, r.found, r.err
}

func (r *articleRepositoryFake) DeleteOwned(_ context.Context, id int, owner string) (bool, error) {
	r.writes++
	r.id, r.owner = id, owner
	return r.found, r.err
}

// newArticlePagesEngine 提供登入為 alice 的舊版文章頁，並載入真正的模板
func newArticlePagesEngine(repo article.Repository) *gin.Engine {
	gin.SetMode(gin.TestMode)
	env := &Env{articles: article.NewService(repo)}
	r := gin.New()
	r.LoadHTMLGlob("../template/*")
	r.Use(sessions.Sessions("mysession", cookie.NewStore([]byte(strings.Repeat("k", 32)))), func(c *gin.Context) {
		sessions.Default(c).Set(UserKey, "alice")
		c.Set("csrfSecret", "test") // gin-csrf 的中介層會設定，GetToken 需要它
	})
	r.GET("/list", env.ArticleList)
	r.POST("/create", env.ArticleCreate)
	r.POST("/update", env.ArticleEdit)
	r.POST("/delete", env.ArticleDelete)
	return r
}

func submitArticleForm(repo article.Repository, path string, form url.Values) *httptest.ResponseRecorder {
	request := httptest.NewRequest(http.MethodPost, path, strings.NewReader(form.Encode()))
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	recorder := httptest.NewRecorder()
	newArticlePagesEngine(repo).ServeHTTP(recorder, request)
	return recorder
}

func getArticleList(repo article.Repository, query string) *httptest.ResponseRecorder {
	request := httptest.NewRequest(http.MethodGet, "/list"+query, nil)
	request.AddCookie(&http.Cookie{Name: UserNameKey, Value: "Alice"})
	recorder := httptest.NewRecorder()
	newArticlePagesEngine(repo).ServeHTTP(recorder, request)
	return recorder
}

// assertErrorPage 確認錯誤是完整網頁：有訊息，也有返回列表的連結
func assertErrorPage(t *testing.T, response *httptest.ResponseRecorder, status int, message string) {
	t.Helper()
	if response.Code != status {
		t.Errorf("status = %d, want %d", response.Code, status)
	}
	if got := response.Header().Get("Content-Type"); !strings.HasPrefix(got, "text/html") {
		t.Errorf("Content-Type = %q, want HTML", got)
	}
	body := response.Body.String()
	for _, want := range []string{message, `role="alert"`, `href="/list"`, `action="/logout"`, "</html>"} {
		if !strings.Contains(body, want) {
			t.Errorf("error page is missing %q", want)
		}
	}
}

func articleForm(title, content string) url.Values {
	return url.Values{"title": {title}, "content": {content}}
}

func TestArticleFormsWriteAsSessionUser(t *testing.T) {
	for _, test := range []struct {
		path, location string
		wantID         int
		wantDraft      article.Draft
	}{
		{path: "/create", location: "/list", wantDraft: article.Draft{Title: "Title", Content: "Body"}},
		{path: "/update?articleID=7", location: "/list", wantID: 7, wantDraft: article.Draft{Title: "Title", Content: "Body"}},
		{path: "/delete?articleID=7", location: "/list", wantID: 7},
	} {
		t.Run(test.path, func(t *testing.T) {
			repo := &articleRepositoryFake{found: true}
			response := submitArticleForm(repo, test.path, articleForm("Title", "Body"))
			if response.Code != http.StatusFound || response.Header().Get("Location") != test.location {
				t.Fatalf("got %d to %q, want 302 to %q", response.Code, response.Header().Get("Location"), test.location)
			}
			if repo.writes != 1 || repo.owner != "alice" || repo.id != test.wantID || repo.draft != test.wantDraft {
				t.Fatalf("unexpected write: %+v", repo)
			}
		})
	}
}

// 表單與 API 使用同一組文章規則
func TestArticleFormsRejectInvalidDrafts(t *testing.T) {
	for _, path := range []string{"/create", "/update?articleID=7"} {
		for name, form := range map[string]url.Values{
			"empty title":   articleForm("", "Body"),
			"blank title":   articleForm("   ", "Body"),
			"blank content": articleForm("Title", " \n "),
			"long title":    articleForm(strings.Repeat("a", 256), "Body"),
		} {
			t.Run(path+" "+name, func(t *testing.T) {
				repo := &articleRepositoryFake{found: true}
				response := submitArticleForm(repo, path, form)
				assertErrorPage(t, response, http.StatusBadRequest, "標題和內容都不能空白")
				if repo.writes != 0 {
					t.Error("invalid draft reached the repository")
				}
			})
		}
	}
}

func TestArticleFormsRejectInvalidArticleID(t *testing.T) {
	for _, path := range []string{"/update", "/update?articleID=x", "/update?articleID=0", "/delete", "/delete?articleID=x", "/delete?articleID=0"} {
		repo := &articleRepositoryFake{found: true}
		assertErrorPage(t, submitArticleForm(repo, path, articleForm("Title", "Body")), http.StatusBadRequest, "文章編號不正確")
		if repo.writes != 0 {
			t.Errorf("%s: invalid id reached the repository", path)
		}
	}
}

func TestArticleFormsReportMissingOrUnownedArticle(t *testing.T) {
	for _, path := range []string{"/update?articleID=7", "/delete?articleID=7"} {
		response := submitArticleForm(&articleRepositoryFake{}, path, articleForm("Title", "Body"))
		assertErrorPage(t, response, http.StatusNotFound, "找不到這篇文章")
	}
}

func TestArticleFormsHideStorageErrors(t *testing.T) {
	for _, path := range []string{"/create", "/update?articleID=7", "/delete?articleID=7"} {
		response := submitArticleForm(&articleRepositoryFake{err: errors.New("db secret detail")}, path, articleForm("Title", "Body"))
		assertErrorPage(t, response, http.StatusInternalServerError, "請稍後再試")
		if strings.Contains(response.Body.String(), "secret") {
			t.Errorf("%s: response exposes the storage error", path)
		}
	}
}

func TestArticleListShowsArticlesAndOwnerActions(t *testing.T) {
	repo := &articleRepositoryFake{page: article.Page{TotalCount: 2, Articles: []article.Article{
		{ID: 7, OwnerID: "alice", Title: "Mine", Content: "Body", AuthorName: "Alice"},
		{ID: 8, OwnerID: "bob", Title: "<b>Theirs</b>", Content: "Body", AuthorName: "Bob"},
	}}}
	response := getArticleList(repo, "")
	body := response.Body.String()
	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", response.Code)
	}
	for _, want := range []string{"Mine", "&lt;b&gt;Theirs&lt;/b&gt;", "Bob", `action="update?articleID=7"`, `action="delete?articleID=7"`, "</html>"} {
		if !strings.Contains(body, want) {
			t.Errorf("list is missing %q", want)
		}
	}
	if strings.Contains(body, "articleID=8") {
		t.Error("list offers actions on another user's article")
	}
}

func TestArticleListPageParameters(t *testing.T) {
	for query, want := range map[string][2]int{
		"":                          {1, 5},
		"?pageIndex=3&pageSize=10":  {3, 10},
		"?pageIndex=3":              {3, 5},
		"?pageIndex=0&pageSize=26":  {1, 5},
		"?pageIndex=x&pageSize=x":   {1, 5},
		"?pageIndex=-1&pageSize=25": {1, 25},
	} {
		repo := &articleRepositoryFake{}
		if response := getArticleList(repo, query); response.Code != http.StatusOK {
			t.Errorf("%q: status = %d, want 200", query, response.Code)
		}
		if got := [2]int{repo.listIndex, repo.listSize}; got != want {
			t.Errorf("%q: page/size = %v, want %v", query, got, want)
		}
	}
}

func TestArticlePageLinks(t *testing.T) {
	for _, test := range []struct {
		index, size int
		total       int64
		want        []int
	}{
		{index: 1, size: 5, total: 0},
		{index: 1, size: 5, total: 5, want: []int{1}},
		{index: 1, size: 5, total: 6, want: []int{1, 2}},
		{index: 1, size: 5, total: 100, want: []int{1, 2, 3}},
		{index: 5, size: 5, total: 100, want: []int{3, 4, 5, 6, 7}},
		{index: 20, size: 5, total: 100, want: []int{18, 19, 20}},
	} {
		if got := articlePageLinks(article.Page{Index: test.index, Size: test.size, TotalCount: test.total}); !slices.Equal(got, test.want) {
			t.Errorf("page %d of %d articles: links = %v, want %v", test.index, test.total, got, test.want)
		}
	}
}

func TestArticleListHidesStorageErrors(t *testing.T) {
	response := getArticleList(&articleRepositoryFake{err: errors.New("db secret detail")}, "")
	if response.Code != http.StatusInternalServerError || strings.Contains(response.Body.String(), "secret") {
		t.Fatalf("got %d, want 500 without internal details", response.Code)
	}
	if !strings.Contains(response.Body.String(), "請稍後再試") || !strings.Contains(response.Body.String(), "</html>") {
		t.Error("list failure is not a complete page")
	}
}
