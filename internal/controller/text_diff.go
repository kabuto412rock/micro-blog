package controller

import (
	"time"

	"github.com/sergi/go-diff/diffmatchpatch"
)

// 比較結果中，超過這個長度的相同段落只保留前後文
const (
	diffContextRunes = 120
	diffFoldRunes    = 3 * diffContextRunes
)

// diffPart 是比較結果的一段文字，只有一個欄位有值
type diffPart struct {
	Same, Added, Removed string
	Folded               bool // 省略的相同內容
}

// diffText 逐字比較兩個版本。公開頁任何人都能開啟，所以限制計算時間；
// 超過時結果仍然正確，只是標示的範圍較大。
func diffText(before, after string) []diffPart {
	differ := diffmatchpatch.New()
	differ.DiffTimeout = 200 * time.Millisecond
	diffs := differ.DiffCleanupSemantic(differ.DiffMain(before, after, false))

	var parts []diffPart
	for i, diff := range diffs {
		switch diff.Type {
		case diffmatchpatch.DiffInsert:
			parts = append(parts, diffPart{Added: diff.Text})
		case diffmatchpatch.DiffDelete:
			parts = append(parts, diffPart{Removed: diff.Text})
		default:
			runes := []rune(diff.Text)
			if len(diffs) == 1 || len(runes) <= diffFoldRunes {
				parts = append(parts, diffPart{Same: diff.Text})
				continue
			}
			if i > 0 {
				parts = append(parts, diffPart{Same: string(runes[:diffContextRunes])})
			}
			parts = append(parts, diffPart{Folded: true})
			if i < len(diffs)-1 {
				parts = append(parts, diffPart{Same: string(runes[len(runes)-diffContextRunes:])})
			}
		}
	}
	return parts
}
