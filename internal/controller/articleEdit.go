package controller

import (
	"net/http"

	"github.com/gin-contrib/sessions"
	"github.com/gin-gonic/gin"
)

func (e *Env) ArticleEdit(c *gin.Context) {
	userID, _ := sessions.Default(c).Get(UserKey).(string)
	id, ok := articleFormID(c)
	if !ok {
		return
	}
	if _, err := e.articles.Update(c.Request.Context(), id, userID, articleFormDraft(c)); err != nil {
		writeArticleFormError(c, err)
		return
	}
	c.Redirect(http.StatusFound, "list")
	c.Abort()
}
