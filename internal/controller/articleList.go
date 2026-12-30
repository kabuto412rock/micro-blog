package controller

import (
	"net/http"
	"strconv"

	"github.com/gin-contrib/sessions"
	"github.com/gin-gonic/gin"
	"github.com/kabuto412rock/microblog/internal/article"
	"github.com/kabuto412rock/microblog/internal/model"
	csrf "github.com/utrack/gin-csrf"
)

const (
	defaultArticlePageSize = 5
	maxArticlePageSize     = 25
)

// articleListPage 是 articleList.html 需要的資料
type articleListPage struct {
	Articles           []model.ArticleResult
	CurrentIndex       int
	AnotherPageIndices []int
	PageSize           int
}

func (e *Env) ArticleList(c *gin.Context) {
	// 請求路徑的 pageIndex 或 pageSize 有誤時改用預設值
	index, err := strconv.Atoi(c.Query("pageIndex"))
	if err != nil || index < 1 {
		index = 1
	}
	size, err := strconv.Atoi(c.Query("pageSize"))
	if err != nil || size < 1 || size > maxArticlePageSize {
		size = defaultArticlePageSize
	}

	page, err := e.articles.List(c.Request.Context(), index, size)
	if err != nil {
		writeArticleErrorPage(c, http.StatusInternalServerError, "目前無法載入文章列表，請稍後再試。")
		return
	}
	data := articlePageData(c)
	data["page"] = articleListPage{
		Articles:           articleResults(page.Articles),
		CurrentIndex:       page.Index,
		AnotherPageIndices: articlePageLinks(page),
		PageSize:           page.Size,
	}
	c.HTML(http.StatusOK, "articleList.html", data)
}

// articlePageData 是舊版文章頁共用的頁首資料。暱稱 cookie 遺失時改顯示帳號。
func articlePageData(c *gin.Context) gin.H {
	userID, _ := sessions.Default(c).Get(UserKey).(string)
	username, err := c.Cookie(UserNameKey)
	if err != nil || username == "" {
		username = userID
	}
	return gin.H{"userID": userID, "username": username, "csrfToken": csrf.GetToken(c)}
}

// articlePageLinks 列出目前頁面前後各兩頁的頁碼
func articlePageLinks(page article.Page) []int {
	size := int64(page.Size)
	last := int((page.TotalCount + size - 1) / size)
	var links []int
	for i := max(1, page.Index-2); i <= min(last, page.Index+2); i++ {
		links = append(links, i)
	}
	return links
}
