package controller

import (
	"net/http"

	"github.com/gin-contrib/sessions"
	"github.com/gin-gonic/gin"
)

func (e *Env) ArticleDelete(c *gin.Context) {
	userID, _ := sessions.Default(c).Get(UserKey).(string)
	id, ok := articleFormID(c)
	if !ok {
		return
	}
	if err := e.articles.Delete(c.Request.Context(), id, userID); err != nil {
		writeArticleFormError(c, err)
		return
	}
	c.Redirect(http.StatusFound, "list")
	c.Abort()
}
