package controller

import (
	"errors"
	"github.com/kabuto412rock/microblog/internal/markdown"
	"html/template"
	"net/http"
	"strconv"
	"time"

	"github.com/gin-contrib/sessions"
	"github.com/gin-gonic/gin"
	"github.com/kabuto412rock/microblog/internal/article"
)

const (
	publicPageSize     = 10
	publicExcerptRunes = 140
)

// 公開頁由伺服器產生，無法得知訪客時區，日期一律以台灣時間顯示
var publicTimeZone = time.FixedZone("UTC+8", 8*60*60)

// publicArticle 是公開頁顯示的文章，不含作者的登入帳號
type publicArticle struct {
	ID         int
	Title      string
	AuthorName string
	Excerpt    string
	Body       template.HTML
	Created    publicDate
	Edited     *publicDate // 與撰寫日期同一天時為 nil
}

type publicDate struct{ Machine, Text string }

func newPublicDate(value time.Time) publicDate {
	return publicDate{Machine: value.UTC().Format(time.RFC3339), Text: value.In(publicTimeZone).Format("2006 年 1 月 2 日")}
}

func newPublicArticle(value article.Article) publicArticle {
	result := publicArticle{
		ID:         value.ID,
		Title:      value.Title,
		AuthorName: value.AuthorName,
		Excerpt:    markdown.Excerpt(value.Content, publicExcerptRunes),
		Created:    newPublicDate(value.CreateTime),
	}
	if edited := newPublicDate(value.EditTime); edited.Text != result.Created.Text {
		result.Edited = &edited
	}
	return result
}

// PublicArticleList 是網站首頁，任何人都能看到公開文章的列表
func (e *Env) PublicArticleList(c *gin.Context) {
	index, err := strconv.Atoi(c.Query("page"))
	if err != nil || index < 1 {
		index = 1
	}
	page, err := e.articles.ListPublic(c.Request.Context(), index, publicPageSize)
	if err != nil {
		e.writePublicErrorPage(c, http.StatusInternalServerError, "目前無法載入文章列表，請稍後再試。")
		return
	}
	articles := make([]publicArticle, 0, len(page.Articles))
	for _, value := range page.Articles {
		articles = append(articles, newPublicArticle(value))
	}
	data := e.publicPageData(c)
	data["description"] = "MicroBlog 上的公開文章"
	data["articles"] = articles
	data["currentPage"] = page.Index
	data["pages"] = articlePageLinks(page)
	c.HTML(http.StatusOK, "publicArticleList.html", data)
}

// PublicArticle 顯示單篇公開文章，網址可以直接分享
func (e *Env) PublicArticle(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		e.writePublicErrorPage(c, http.StatusNotFound, articleNotFoundMessage)
		return
	}
	value, err := e.articles.GetPublic(c.Request.Context(), id)
	if errors.Is(err, article.ErrNotFound) {
		e.writePublicErrorPage(c, http.StatusNotFound, articleNotFoundMessage)
		return
	}
	if err != nil {
		e.writePublicErrorPage(c, http.StatusInternalServerError, "目前無法載入文章，請稍後再試。")
		return
	}
	shown := newPublicArticle(value)
	if shown.Body, err = markdown.Render(value.Content); err != nil {
		e.writePublicErrorPage(c, http.StatusInternalServerError, "目前無法顯示這篇文章，請稍後再試。")
		return
	}
	data := e.publicPageData(c)
	data["title"] = value.Title + " - MicroBlog"
	data["shareTitle"] = value.Title
	data["description"] = shown.Excerpt
	data["article"] = shown
	// 版本紀錄只是輔助資訊，讀取失敗時仍顯示文章
	if history, err := e.articles.History(c.Request.Context(), id, ""); err == nil && len(history.Revisions) > 1 {
		data["changes"] = len(history.Revisions) - 1
		data["latestNote"] = history.Revisions[len(history.Revisions)-1].Note
	}
	c.HTML(http.StatusOK, "publicArticle.html", data)
}

// publicPageData 是公開頁的頁首資料。無法確認登入狀態時，當成未登入的訪客。
func (e *Env) publicPageData(c *gin.Context) gin.H {
	session := sessions.Default(c)
	userID, _ := session.Get(UserKey).(string)
	if userID != "" {
		version, err := e.currentAuthVersion(c.Request.Context(), userID)
		if err == nil && version == sessionAuthVersion(session) {
			data := articlePageData(c)
			data["public"] = true
			return data
		}
	}
	return gin.H{"public": true, "registrationClosed": e.registrationClosed}
}

func (e *Env) writePublicErrorPage(c *gin.Context, status int, message string) {
	data := e.publicPageData(c)
	data["title"] = "無法顯示文章 - MicroBlog"
	data["error"] = message
	data["backURL"] = "/"
	c.HTML(status, "articleError.html", data)
	c.Abort()
}
