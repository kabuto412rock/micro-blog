package controller

import (
	"errors"
	"fmt"
	"net/http"
	"strconv"

	"github.com/gin-contrib/sessions"
	"github.com/gin-gonic/gin"
	"github.com/kabuto412rock/microblog/internal/article"
)

const articleNotFoundMessage = "找不到這篇文章，或作者沒有公開它。"

// historyEntry 是時間軸上的一個版本
type historyEntry struct {
	Number   int
	Date     publicDate
	Note     string
	Hidden   bool // 沒有公開過，只有作者看得到
	Latest   bool
	Selected bool
}

// ArticleHistory 顯示文章的版本時間軸，以及選取的版本和前一版或最新版的差異。
// 訪客只看得到曾經公開的版本，作者可以看到全部。
func (e *Env) ArticleHistory(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		e.writePublicErrorPage(c, http.StatusNotFound, articleNotFoundMessage)
		return
	}
	data := e.publicPageData(c)
	viewer, _ := data["userID"].(string)
	history, err := e.articles.History(c.Request.Context(), id, viewer)
	if err == nil && len(history.Revisions) == 0 {
		err = article.ErrNotFound
	}
	if err != nil {
		e.writeHistoryError(c, err)
		return
	}
	revisions := history.Revisions
	last := len(revisions) - 1
	selected := last
	if value := c.Query("v"); value != "" {
		number, _ := strconv.Atoi(value)
		selected = -1
		for i, revision := range revisions {
			if revision.Number == number {
				selected = i
			}
		}
		if selected < 0 {
			e.writePublicErrorPage(c, http.StatusNotFound, "找不到這個版本，它可能已經被作者移除。")
			return
		}
	}

	// 預設和前一版比較，也可以和最新版比較
	from, to := selected-1, selected
	withLatest := c.Query("with") == "latest" && selected != last
	if withLatest {
		from, to = selected, last
	}
	after, err := e.articles.Revision(c.Request.Context(), id, revisions[to].Number, viewer)
	before := after
	if err == nil && from >= 0 {
		before, err = e.articles.Revision(c.Request.Context(), id, revisions[from].Number, viewer)
	}
	if err != nil {
		e.writeHistoryError(c, err)
		return
	}

	entries := make([]historyEntry, 0, len(revisions))
	for i, revision := range revisions {
		entries = append(entries, historyEntry{
			Number: revision.Number, Date: newPublicDate(revision.CreateTime), Note: revision.Note,
			Hidden: !revision.Public, Latest: i == last, Selected: i == selected,
		})
	}
	if history.Owner {
		c.Header("Cache-Control", "no-store")
	}
	data["title"] = history.Article.Title + "的版本 - MicroBlog"
	data["articleID"] = id
	data["articleTitle"] = history.Article.Title
	data["articlePublic"] = history.Article.Public
	data["owner"] = history.Owner
	data["entries"] = entries
	data["selected"] = entries[selected]
	data["position"] = selected
	data["lastPosition"] = last
	data["withLatest"] = withLatest
	data["compared"] = from >= 0
	if from >= 0 {
		data["from"], data["to"] = entries[from], entries[to]
	}
	data["titleDiff"] = diffText(before.Title, after.Title)
	data["contentDiff"] = diffText(before.Content, after.Content)
	data["unchanged"] = from >= 0 && before.Title == after.Title && before.Content == after.Content
	c.HTML(http.StatusOK, "articleHistory.html", data)
}

func (e *Env) writeHistoryError(c *gin.Context, err error) {
	if errors.Is(err, article.ErrNotFound) {
		e.writePublicErrorPage(c, http.StatusNotFound, articleNotFoundMessage)
		return
	}
	e.writePublicErrorPage(c, http.StatusInternalServerError, "目前無法載入版本，請稍後再試。")
}

// ArticleRevisionDelete 讓作者移除自己文章的舊版本
func (e *Env) ArticleRevisionDelete(c *gin.Context) {
	userID, _ := sessions.Default(c).Get(UserKey).(string)
	id, _ := strconv.Atoi(c.Param("id"))
	number, _ := strconv.Atoi(c.PostForm("number"))
	switch err := e.articles.DeleteRevision(c.Request.Context(), id, number, userID); {
	case errors.Is(err, article.ErrNotFound):
		e.writePublicErrorPage(c, http.StatusNotFound, "找不到這個版本，或你沒有權限移除它。")
	case errors.Is(err, article.ErrLatestRevision):
		e.writePublicErrorPage(c, http.StatusConflict, "不能移除目前的版本，請改為編輯文章。")
	case err != nil:
		e.writePublicErrorPage(c, http.StatusInternalServerError, "目前無法移除版本，請稍後再試。")
	default:
		c.Redirect(http.StatusSeeOther, fmt.Sprintf("/articles/%d/history", id))
		c.Abort()
	}
}
