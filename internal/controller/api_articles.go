package controller

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/kabuto412rock/microblog/internal/markdown"
	"html/template"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/adapters/humagin"
	"github.com/gin-gonic/gin"
	"github.com/kabuto412rock/microblog/internal/account"
	"github.com/kabuto412rock/microblog/internal/article"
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

// Article 是新增文章的回應
type Article struct {
	ArticleID int       `json:"article_id"`
	UserID    string    `json:"user_id"`
	Title     string    `json:"title"`
	Content   string    `json:"content"`
	Public    bool      `json:"public"`
	CreatedAt time.Time `json:"created_at"`
	EditTime  time.Time `json:"edit_time"`
}

// ArticleResult 是查詢文章的回應，另含作者的顯示名稱
type ArticleResult struct {
	ArticleID int       `json:"article_id"`
	UserID    string    `json:"user_id"`
	Title     string    `json:"title"`
	Content   string    `json:"content"`
	Public    bool      `json:"public"`
	CreatedAt time.Time `json:"created_at"`
	EditTime  time.Time `json:"edit_time"`
	UserName  string    `json:"user_name"`

	ContentHTML string `json:"content_html" doc:"Content rendered from Markdown, as shown on the public article page. HTML in the source is escaped."`
}

type apiArticleInput struct {
	Title   string `json:"title" minLength:"1" maxLength:"255" doc:"Article title (up to 255 bytes)."`
	Content string `json:"content" minLength:"1" doc:"Article content in Markdown."`
	Public  *bool  `json:"public,omitempty" doc:"Whether visitors can read the article without signing in. When omitted, new articles are not public and existing articles keep their setting."`
}

// apiArticleUpdate 與 apiArticleInput 欄位相同，另含修改原因。Huma 不會展開未匯出的內嵌結構，所以逐一列出。
type apiArticleUpdate struct {
	Title   string `json:"title" minLength:"1" maxLength:"255" doc:"Article title (up to 255 bytes)."`
	Content string `json:"content" minLength:"1" doc:"Article content in Markdown."`
	Public  *bool  `json:"public,omitempty" doc:"Whether visitors can read the article without signing in. When omitted, the article keeps its setting."`
	Note    string `json:"note,omitempty" maxLength:"200" doc:"Why the article changed, shown in its history."`
}

type apiArticlesPageInput struct {
	PageIndex int `query:"pageIndex" default:"1" minimum:"1" doc:"Page number, starting at 1."`
	PageSize  int `query:"pageSize" default:"5" minimum:"1" maximum:"25" doc:"Number of articles per page (1 to 25)."`
}

type apiArticlesPageBody struct {
	Articles   []ArticleResult `json:"articles"`
	PageIndex  int             `json:"pageIndex"`
	PageSize   int             `json:"pageSize"`
	TotalCount int64           `json:"totalCount"`
}

type apiArticlesPageOutput struct {
	Body apiArticlesPageBody
}

type apiArticleBody struct {
	Article Article `json:"article"`
}

type apiArticleResultBody struct {
	Article ArticleResult `json:"article"`
}

type apiArticleOutput struct {
	Body apiArticleBody
}

type apiArticleResultOutput struct {
	Body apiArticleResultBody
}

type apiSubjectContextKey struct{}

type apiArticleIDInput struct {
	ID int `path:"id" minimum:"1" doc:"Article ID."`
}

type apiUpdateArticleInput struct {
	ID   int `path:"id" minimum:"1" doc:"Article ID."`
	Body apiArticleUpdate
}

type apiPreviewInput struct {
	Body struct {
		Content string `json:"content" doc:"Article content in Markdown."`
	}
}

type apiPreviewOutput struct {
	Body struct {
		HTML string `json:"html" doc:"Rendered content, as shown on the public article page. HTML in the source is escaped."`
	}
}

type apiMeBody struct {
	UserID   string `json:"user_id"`
	UserName string `json:"user_name"`
}

type apiMeOutput struct {
	Body apiMeBody
}

// RegisterHumaArticles mounts the documented, bearer-authenticated article API
// and the minimal current-user profile endpoint under the supplied API group.
func (e *Env) RegisterHumaArticles(router *gin.Engine, group *gin.RouterGroup, sessionSecret string) {
	config := huma.DefaultConfig("Micro Blog API", "1.0.0")
	config.OpenAPIPath = "/openapi"
	config.OpenAPI.Servers = []*huma.Server{{URL: group.BasePath()}}
	config.DocsRenderer = huma.DocsRendererSwaggerUI
	// Preserve the existing JSON response shapes while publishing schemas in OpenAPI.
	config.CreateHooks = nil
	config.OpenAPI.Components.SecuritySchemes = map[string]*huma.SecurityScheme{
		"bearerAuth": {Type: "http", Scheme: "bearer", BearerFormat: "JWT", Description: "Short-lived access token from POST /api/v1/login or GET /api/v1/token."},
	}
	api := humagin.NewWithGroup(router, group, config)
	api.UseMiddleware(func(ctx huma.Context, next func(huma.Context)) {
		if len(ctx.Operation().Security) == 0 {
			next(ctx)
			return
		}
		ginContext := humagin.Unwrap(ctx)
		userID, status, message := validateAPIBearer(ginContext.Request.Context(), ginContext.GetHeader("Authorization"), sessionSecret, e.currentAuthVersion)
		if status != 0 {
			ginContext.AbortWithStatusJSON(status, gin.H{"error": message})
			return
		}
		next(huma.WithValue(ctx, apiSubjectContextKey{}, userID))
	})

	security := []map[string][]string{{"bearerAuth": {}}}
	huma.Register(api, huma.Operation{OperationID: "listArticles", Method: http.MethodGet, Path: "/articles", Summary: "List articles", Security: security}, func(ctx context.Context, input *apiArticlesPageInput) (*apiArticlesPageOutput, error) {
		page, err := e.articles.List(ctx, input.PageIndex, input.PageSize)
		if err != nil {
			return nil, articleAPIError(err, "could not list articles")
		}
		return &apiArticlesPageOutput{Body: apiArticlesPageBody{Articles: articleResults(page.Articles), PageIndex: page.Index, PageSize: page.Size, TotalCount: page.TotalCount}}, nil
	})

	huma.Register(api, huma.Operation{OperationID: "createArticle", Method: http.MethodPost, Path: "/articles", Summary: "Create an article", DefaultStatus: http.StatusCreated, Security: security, MaxBodyBytes: maxAPIRequestBody}, func(ctx context.Context, input *struct{ Body apiArticleInput }) (*apiArticleOutput, error) {
		created, err := e.articles.Create(ctx, apiSubject(ctx), article.Draft{Title: input.Body.Title, Content: input.Body.Content, Public: input.Body.Public})
		if err != nil {
			return nil, articleAPIError(err, "could not create article")
		}
		return &apiArticleOutput{Body: apiArticleBody{Article: articleModel(created)}}, nil
	})

	huma.Register(api, huma.Operation{OperationID: "previewArticle", Method: http.MethodPost, Path: "/articles/preview", Summary: "Render Markdown without saving it", Security: security, MaxBodyBytes: maxAPIRequestBody}, func(_ context.Context, input *apiPreviewInput) (*apiPreviewOutput, error) {
		rendered, err := markdown.Render(input.Body.Content)
		if err != nil {
			return nil, huma.NewError(http.StatusInternalServerError, "could not render article")
		}
		output := &apiPreviewOutput{}
		output.Body.HTML = string(rendered)
		return output, nil
	})

	huma.Register(api, huma.Operation{OperationID: "getArticle", Method: http.MethodGet, Path: "/articles/{id}", Summary: "Get an article", Security: security}, func(ctx context.Context, input *apiArticleIDInput) (*apiArticleResultOutput, error) {
		value, err := e.articles.Get(ctx, input.ID)
		if err != nil {
			return nil, articleAPIError(err, "could not retrieve article")
		}
		return &apiArticleResultOutput{Body: apiArticleResultBody{Article: articleResult(value)}}, nil
	})

	huma.Register(api, huma.Operation{OperationID: "updateArticle", Method: http.MethodPatch, Path: "/articles/{id}", Summary: "Update an owned article", Security: security, MaxBodyBytes: maxAPIRequestBody}, func(ctx context.Context, input *apiUpdateArticleInput) (*apiArticleResultOutput, error) {
		value, err := e.articles.Update(ctx, input.ID, apiSubject(ctx), article.Draft{Title: input.Body.Title, Content: input.Body.Content, Public: input.Body.Public, Note: input.Body.Note})
		if err != nil {
			return nil, articleAPIError(err, "could not update article")
		}
		return &apiArticleResultOutput{Body: apiArticleResultBody{Article: articleResult(value)}}, nil
	})

	huma.Register(api, huma.Operation{OperationID: "deleteArticle", Method: http.MethodDelete, Path: "/articles/{id}", Summary: "Delete an owned article", DefaultStatus: http.StatusNoContent, Security: security}, func(ctx context.Context, input *apiArticleIDInput) (*struct{}, error) {
		err := e.articles.Delete(ctx, input.ID, apiSubject(ctx))
		if err != nil {
			return nil, articleAPIError(err, "could not delete article")
		}
		return nil, nil
	})

	huma.Register(api, huma.Operation{OperationID: "getCurrentUser", Method: http.MethodGet, Path: "/me", Summary: "Get the current user's public profile", Security: security}, func(ctx context.Context, _ *struct{}) (*apiMeOutput, error) {
		user, err := e.accounts.Get(ctx, apiSubject(ctx))
		if errors.Is(err, account.ErrNotFound) {
			return nil, huma.NewError(http.StatusUnauthorized, "invalid or revoked access token")
		}
		if err != nil {
			return nil, huma.NewError(http.StatusServiceUnavailable, "authentication is temporarily unavailable")
		}
		return &apiMeOutput{Body: apiMeBody{UserID: user.UserID, UserName: user.Name}}, nil
	})
}

func articleAPIError(err error, fallback string) error {
	switch {
	case errors.Is(err, article.ErrInvalid):
		return huma.NewError(http.StatusBadRequest, strings.TrimPrefix(err.Error(), article.ErrInvalid.Error()+": "))
	case errors.Is(err, article.ErrNotFound):
		return huma.NewError(http.StatusNotFound, "article not found")
	default:
		return huma.NewError(http.StatusInternalServerError, fallback)
	}
}

func apiSubject(ctx context.Context) string {
	userID, _ := ctx.Value(apiSubjectContextKey{}).(string)
	return userID
}

func articleModel(value article.Article) Article {
	return Article{ArticleID: value.ID, UserID: value.OwnerID, Title: value.Title, Content: value.Content, Public: value.Public, CreatedAt: value.CreateTime, EditTime: value.EditTime}
}

func articleResult(value article.Article) ArticleResult {
	rendered, err := markdown.Render(value.Content)
	if err != nil {
		// 無法轉換時仍顯示原文
		rendered = template.HTML(template.HTMLEscapeString(value.Content))
	}
	return ArticleResult{ContentHTML: string(rendered), ArticleID: value.ID, UserID: value.OwnerID, Title: value.Title, Content: value.Content, Public: value.Public, CreatedAt: value.CreateTime, EditTime: value.EditTime, UserName: value.AuthorName}
}

func articleResults(values []article.Article) []ArticleResult {
	result := make([]ArticleResult, 0, len(values))
	for _, value := range values {
		result = append(result, articleResult(value))
	}
	return result
}
