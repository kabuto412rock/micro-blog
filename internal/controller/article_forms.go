package controller

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
	"github.com/kabuto412rock/microblog/internal/article"
)

func articleFormDraft(c *gin.Context) article.Draft {
	return article.Draft{Title: c.PostForm("title"), Content: c.PostForm("content")}
}

// articleFormID 讀取網址中的文章編號，不正確時顯示錯誤頁並回傳 false
func articleFormID(c *gin.Context) (int, bool) {
	id, err := strconv.Atoi(c.Query("articleID"))
	if err != nil || id < 1 {
		writeArticleErrorPage(c, http.StatusBadRequest, "文章編號不正確。")
		return 0, false
	}
	return id, true
}

// writeArticleFormError 將文章用例的錯誤顯示成網頁
func writeArticleFormError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, article.ErrInvalid):
		writeArticleErrorPage(c, http.StatusBadRequest, "標題和內容都不能空白，標題也不能太長（英文最多 255 個字，中文約 85 個字）。")
	case errors.Is(err, article.ErrNotFound):
		writeArticleErrorPage(c, http.StatusNotFound, "找不到這篇文章，或你沒有權限修改它。")
	default:
		writeArticleErrorPage(c, http.StatusInternalServerError, "目前無法完成變更，請稍後再試。")
	}
}

func writeArticleErrorPage(c *gin.Context, status int, message string) {
	data := articlePageData(c)
	data["title"] = "無法完成操作 - MicroBlog"
	data["error"] = message
	c.HTML(status, "articleError.html", data)
	c.Abort()
}
