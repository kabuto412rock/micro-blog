package controller

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/kabuto412rock/microblog/internal/account"
	"github.com/kabuto412rock/microblog/internal/article"
)

func joinDiff(parts []diffPart) string {
	var result strings.Builder
	for _, part := range parts {
		switch {
		case part.Folded:
			result.WriteString("…")
		case part.Added != "":
			result.WriteString("[+" + part.Added + "]")
		case part.Removed != "":
			result.WriteString("[-" + part.Removed + "]")
		default:
			result.WriteString(part.Same)
		}
	}
	return result.String()
}

func TestDiffText(t *testing.T) {
	long := strings.Repeat("同", diffFoldRunes+1)
	context := strings.Repeat("同", diffContextRunes)
	for _, test := range []struct{ before, after, want string }{
		{"我喜歡貓", "我喜歡狗", "我喜歡[-貓][+狗]"},
		{"same", "same", "same"},
		{"", "new", "[+new]"},
		{long, long, long},
		{"甲" + long + "乙", "丙" + long + "丁", "[-甲][+丙]" + context + "…" + context + "[-乙][+丁]"},
		{long + "乙", long + "丁", "…" + context + "[-乙][+丁]"},
	} {
		if got := joinDiff(diffText(test.before, test.after)); got != test.want {
			t.Errorf("diffText(%.10q, %.10q) = %q, want %q", test.before, test.after, got, test.want)
		}
	}
}

func TestVisitorHistoryShowsOnlyPublicRevisions(t *testing.T) {
	repo := &publicRepositoryFake{
		value: article.Article{ID: 7, OwnerID: "alice", Title: "Cats", Content: "dogs", Public: true},
		revisions: []article.Revision{
			{Number: 1, Title: "Secret draft", Content: "secret", Note: "secret note"},
			{Number: 2, Title: "Cats", Content: "I like cats <b>", Public: true},
			{Number: 3, Title: "Cats", Content: "I like dogs <b>", Note: "遇到一隻狗", Public: true},
		},
	}
	latest := visit(repo, "/articles/7/history").Body.String()
	assertContains(t, latest, "<del>cat</del><ins>dog</ins>", "&lt;b&gt;", "遇到一隻狗", "從第 2 版到第 3 版", `max="1"`, "</html>")

	oldest := visit(repo, "/articles/7/history?v=2").Body.String()
	assertContains(t, oldest, "最早公開的版本", "I like cats", "with=latest")
	compared := visit(repo, "/articles/7/history?v=2&with=latest").Body.String()
	assertContains(t, compared, "<del>cat</del><ins>dog</ins>", "看這一版改了什麼")

	for _, body := range []string{latest, oldest, compared} {
		for _, unwanted := range []string{"ecret", "v=1\"", "移除這個版本", "只有你看得到"} {
			if strings.Contains(body, unwanted) {
				t.Errorf("visitor page must not contain %q", unwanted)
			}
		}
	}
	for _, path := range []string{"/articles/7/history?v=1", "/articles/7/history?v=x", "/articles/x/history"} {
		if response := visit(repo, path); response.Code != http.StatusNotFound || strings.Contains(response.Body.String(), "ecret") {
			t.Errorf("%s: status = %d, want 404 without the private revision", path, response.Code)
		}
	}
	assertContains(t, visit(repo, "/articles/7").Body.String(), "改過 1 次", "最近一次修改：遇到一隻狗")

	repo.value.Public = false
	if response := visit(repo, "/articles/7/history"); response.Code != http.StatusNotFound {
		t.Errorf("unpublished article: status = %d, want 404", response.Code)
	}
}

func TestUpdateAPIAcceptsNoteAndVisibility(t *testing.T) {
	gin.SetMode(gin.TestMode)
	accounts, err := account.NewService(accountRepositoryFake{}, nil, account.Options{BaseURL: "http://localhost:8080"})
	if err != nil {
		t.Fatal(err)
	}
	repo := &articleRepositoryFake{found: true}
	router := gin.New()
	(&Env{accounts: accounts, articles: article.NewService(repo)}).RegisterHumaArticles(router, router.Group("/api/v1"), "secret")
	token, err := issueAPIToken("secret", "alice", 0, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	patch := func(body string) int {
		request := httptest.NewRequest(http.MethodPatch, "/api/v1/articles/7", strings.NewReader(body))
		request.Header.Set("Content-Type", "application/json")
		request.Header.Set("Authorization", "Bearer "+token.AccessToken)
		recorder := httptest.NewRecorder()
		router.ServeHTTP(recorder, request)
		return recorder.Code
	}
	if status := patch(`{"title":"T","content":"C","public":true,"note":" 原因 "}`); status != http.StatusOK {
		t.Fatalf("status = %d, want 200", status)
	}
	if draft := repo.draft; draft.Title != "T" || draft.Content != "C" || draft.Public == nil || !*draft.Public || draft.Note != "原因" {
		t.Errorf("draft = %+v, want every field and a trimmed note", draft)
	}
	if status := patch(`{"title":"T","content":"C"}`); status != http.StatusOK || repo.draft.Public != nil || repo.draft.Note != "" {
		t.Errorf("without optional fields: status = %d, draft = %+v", status, repo.draft)
	}
	if status := patch(`{"title":"T","content":"C","note":"` + strings.Repeat("字", 201) + `"}`); status != http.StatusUnprocessableEntity {
		t.Errorf("long note: status = %d, want 422", status)
	}
}
