package controller

import (
	"net/http"

	"github.com/gin-contrib/sessions"
	"github.com/gin-gonic/gin"
)

func (e *Env) ArticleCreate(c *gin.Context) {
	userID, _ := sessions.Default(c).Get(UserKey).(string)
	if _, err := e.articles.Create(c.Request.Context(), userID, articleFormDraft(c)); err != nil {
		writeArticleFormError(c, err)
		return
	}
	c.Redirect(http.StatusFound, "list")
	c.Abort()
}
