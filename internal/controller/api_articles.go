package controller

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

const maxAPIRequestBody = 1 << 20

type apiErrorResponse struct {
	Error string `json:"error"`
}

func bindAPIJSON(c *gin.Context, destination interface{}) error {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxAPIRequestBody)
	decoder := json.NewDecoder(c.Request.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(destination); err != nil {
		return err
	}
	var extra interface{}
	if err := decoder.Decode(&extra); !errors.Is(err, io.EOF) {
		if err == nil {
			return fmt.Errorf("request body must contain one JSON value")
		}
		return err
	}
	return nil
}

func writeAPIError(c *gin.Context, status int, message string) {
	c.JSON(status, apiErrorResponse{Error: message})
}

func apiUserID(c *gin.Context) string {
	userID, _ := c.Get(apiUserContextKey)
	id, _ := userID.(string)
	return id
}

func (e *Env) apiListArticles(c *gin.Context) {
	pageIndex := 1
	pageSize := 5
	var err error
	if raw := c.Query("pageIndex"); raw != "" {
		pageIndex, err = strconv.Atoi(raw)
		if err != nil || pageIndex < 1 {
			writeAPIError(c, http.StatusBadRequest, "pageIndex must be a positive integer")
			return
		}
	}
	if raw := c.Query("pageSize"); raw != "" {
		pageSize, err = strconv.Atoi(raw)
		if err != nil || pageSize < 1 || pageSize > 25 {
			writeAPIError(c, http.StatusBadRequest, "pageSize must be between 1 and 25")
			return
		}
	}
	page, err := e.ListArticlesByPage(pageIndex, pageSize)
	if err != nil {
		writeAPIError(c, http.StatusInternalServerError, "could not list articles")
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"articles":   page.Articles,
		"pageIndex":  page.CurrentIndex,
		"pageSize":   page.PageSize,
		"totalCount": page.TotalCount,
	})
}

type apiArticleInput struct {
	Title   string `json:"title"`
	Content string `json:"content"`
}

func (input apiArticleInput) validate() error {
	if strings.TrimSpace(input.Title) == "" {
		return fmt.Errorf("title is required")
	}
	if strings.TrimSpace(input.Content) == "" {
		return fmt.Errorf("content is required")
	}
	if len(input.Title) > 255 {
		return fmt.Errorf("title must be at most 255 bytes")
	}
	return nil
}

func (e *Env) apiCreateArticle(c *gin.Context) {
	var input apiArticleInput
	if err := bindAPIJSON(c, &input); err != nil {
		writeAPIError(c, http.StatusBadRequest, "invalid JSON request")
		return
	}
	if err := input.validate(); err != nil {
		writeAPIError(c, http.StatusBadRequest, err.Error())
		return
	}
	article, err := e.CreateArticle(apiUserID(c), input.Title, input.Content)
	if err != nil {
		writeAPIError(c, http.StatusInternalServerError, "could not create article")
		return
	}
	c.JSON(http.StatusCreated, gin.H{"article": article})
}

func (e *Env) apiGetArticle(c *gin.Context) {
	articleID, ok := parseArticleID(c)
	if !ok {
		return
	}
	article, err := e.GetArticleByID(articleID)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		writeAPIError(c, http.StatusNotFound, "article not found")
		return
	}
	if err != nil {
		writeAPIError(c, http.StatusInternalServerError, "could not retrieve article")
		return
	}
	c.JSON(http.StatusOK, gin.H{"article": article})
}

func (e *Env) apiUpdateArticle(c *gin.Context) {
	articleID, ok := parseArticleID(c)
	if !ok {
		return
	}
	var input apiArticleInput
	if err := bindAPIJSON(c, &input); err != nil {
		writeAPIError(c, http.StatusBadRequest, "invalid JSON request")
		return
	}
	if err := input.validate(); err != nil {
		writeAPIError(c, http.StatusBadRequest, err.Error())
		return
	}
	updated, err := e.UpdateArticleOwned(articleID, apiUserID(c), input.Title, input.Content)
	if err != nil {
		writeAPIError(c, http.StatusInternalServerError, "could not update article")
		return
	}
	if !updated {
		writeAPIError(c, http.StatusNotFound, "article not found")
		return
	}
	article, err := e.GetArticleByID(articleID)
	if err != nil {
		writeAPIError(c, http.StatusInternalServerError, "could not retrieve article")
		return
	}
	c.JSON(http.StatusOK, gin.H{"article": article})
}

func (e *Env) apiDeleteArticle(c *gin.Context) {
	articleID, ok := parseArticleID(c)
	if !ok {
		return
	}
	deleted, err := e.DeleteArticleOwned(articleID, apiUserID(c))
	if err != nil {
		writeAPIError(c, http.StatusInternalServerError, "could not delete article")
		return
	}
	if !deleted {
		writeAPIError(c, http.StatusNotFound, "article not found")
		return
	}
	c.Status(http.StatusNoContent)
}

func parseArticleID(c *gin.Context) (int, bool) {
	articleID, err := strconv.Atoi(c.Param("id"))
	if err != nil || articleID < 1 {
		writeAPIError(c, http.StatusBadRequest, "article id must be a positive integer")
		return 0, false
	}
	return articleID, true
}
