package internal

import (
	"go/parser"
	"go/token"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// 用例不依賴網頁框架和資料庫；處理程式只能透過用例讀寫資料。
func TestLayerDependencies(t *testing.T) {
	const project = "github.com/kabuto412rock/microblog/"
	database := []string{"gorm.io/", "database/sql", "github.com/go-sql-driver/", project + "internal/model"}
	outer := append([]string{"net/http", "github.com/gin-gonic/", "github.com/gin-contrib/", "github.com/danielgtaylor/huma", project}, database...)

	for dir, forbidden := range map[string][]string{"article": outer, "account": outer, "controller": database} {
		files, err := filepath.Glob(filepath.Join(dir, "*.go"))
		if err != nil || len(files) == 0 {
			t.Fatalf("no Go files in %s (err = %v)", dir, err)
		}
		for _, file := range files {
			parsed, err := parser.ParseFile(token.NewFileSet(), file, nil, parser.ImportsOnly)
			if err != nil {
				t.Fatal(err)
			}
			for _, spec := range parsed.Imports {
				path, _ := strconv.Unquote(spec.Path.Value)
				for _, prefix := range forbidden {
					if strings.HasPrefix(path, prefix) {
						t.Errorf("%s must not import %s", file, path)
					}
				}
			}
		}
	}
}
