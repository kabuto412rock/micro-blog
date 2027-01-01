// Package markdown 將文章轉成 HTML 和摘要，網站和桌面版共用
package markdown

import (
	"bytes"
	"html/template"
	"strings"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	"github.com/yuin/goldmark/parser"
	"github.com/yuin/goldmark/renderer/html"
	"github.com/yuin/goldmark/text"
	"github.com/yuin/goldmark/util"
)

// converter 不解析 HTML，文章裡的標籤會顯示成文字。goldmark 另會移除 javascript: 等危險連結。
// 單一換行保留為換行，讓沒有使用 Markdown 的舊文章維持原本的段落。
var converter = goldmark.New(
	goldmark.WithParser(parser.NewParser(
		// 與 goldmark 的預設相同，只少了 HTMLBlockParser 和 RawHTMLParser
		parser.WithBlockParsers(
			util.Prioritized(parser.NewSetextHeadingParser(), 100),
			util.Prioritized(parser.NewThematicBreakParser(), 200),
			util.Prioritized(parser.NewListParser(), 300),
			util.Prioritized(parser.NewListItemParser(), 400),
			util.Prioritized(parser.NewCodeBlockParser(), 500),
			util.Prioritized(parser.NewATXHeadingParser(), 600),
			util.Prioritized(parser.NewFencedCodeBlockParser(), 700),
			util.Prioritized(parser.NewBlockquoteParser(), 800),
			util.Prioritized(parser.NewParagraphParser(), 1000),
		),
		parser.WithInlineParsers(
			util.Prioritized(parser.NewCodeSpanParser(), 100),
			util.Prioritized(parser.NewLinkParser(), 200),
			util.Prioritized(parser.NewAutoLinkParser(), 300),
			util.Prioritized(parser.NewEmphasisParser(), 500),
		),
		parser.WithParagraphTransformers(parser.DefaultParagraphTransformers()...),
	)),
	goldmark.WithExtensions(
		// 與 extension.GFM 相同，但表格以 align 屬性對齊，因為 CSP 不允許行內樣式
		extension.Linkify,
		extension.NewTable(extension.WithTableCellAlignMethod(extension.TableCellAlignAttribute)),
		extension.Strikethrough,
		extension.TaskList,
	),
	goldmark.WithRendererOptions(html.WithHardWraps()),
)

// Render 將 Markdown 轉成可以直接顯示的 HTML
func Render(source string) (template.HTML, error) {
	var output bytes.Buffer
	if err := converter.Convert([]byte(source), &output); err != nil {
		return "", err
	}
	return template.HTML(output.String()), nil
}

// 摘要只需要文章開頭，不必解析整篇長文
const excerptSourceBytes = 4096

// Excerpt 取出文章開頭的純文字，最多 limit 個字
func Excerpt(source string, limit int) string {
	if len(source) > excerptSourceBytes {
		source = strings.ToValidUTF8(source[:excerptSourceBytes], "")
	}
	content := []byte(source)
	var plain strings.Builder
	_ = ast.Walk(converter.Parser().Parse(text.NewReader(content)), func(node ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering {
			if node.Type() == ast.TypeBlock {
				plain.WriteByte(' ')
			}
			return ast.WalkContinue, nil
		}
		switch value := node.(type) {
		case *ast.Text:
			plain.Write(util.UnescapePunctuations(value.Segment.Value(content)))
			if value.SoftLineBreak() || value.HardLineBreak() {
				plain.WriteByte(' ')
			}
		case *ast.AutoLink:
			plain.Write(value.Label(content))
		}
		return ast.WalkContinue, nil
	})
	runes := []rune(strings.Join(strings.Fields(plain.String()), " "))
	if len(runes) > limit {
		return string(runes[:limit]) + "…"
	}
	return string(runes)
}
