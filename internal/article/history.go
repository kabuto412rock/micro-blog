package article

import (
	"context"
	"errors"
	"time"
)

// ErrLatestRevision 表示不能刪除目前的版本，它就是文章本身的內容
var ErrLatestRevision = errors.New("the latest revision cannot be deleted")

// MaxNoteRunes 是修改原因的長度上限(字數)
const MaxNoteRunes = 200

// Revision 是文章在某次儲存後的樣子。Public 表示這個版本曾經公開，訪客可以閱讀；
// 公開之前的版本只有作者能看。
type Revision struct {
	Number     int
	Title      string
	Content    string // History 列出的版本不含內容
	Note       string // 作者說明這次為什麼修改
	Public     bool
	CreateTime time.Time
}

// History 是 viewerID 可以看到的版本，由舊到新。viewerID 為空字串時代表未登入的訪客。
type History struct {
	Article   Article
	Revisions []Revision
	Owner     bool
}

// History 列出文章的版本。未公開的文章只有作者能查詢，其他人視為不存在。
func (s *Service) History(ctx context.Context, id int, viewerID string) (History, error) {
	value, owner, err := s.visible(ctx, id, viewerID)
	if err != nil {
		return History{}, err
	}
	all, err := s.repo.ListRevisions(ctx, id)
	if err != nil {
		return History{}, err
	}
	result := History{Article: value, Owner: owner}
	for _, revision := range all {
		if owner || revision.Public {
			result.Revisions = append(result.Revisions, revision)
		}
	}
	return result, nil
}

// Revision 讀取單一版本的完整內容，權限與 History 相同。
func (s *Service) Revision(ctx context.Context, id, number int, viewerID string) (Revision, error) {
	_, owner, err := s.visible(ctx, id, viewerID)
	if err != nil {
		return Revision{}, err
	}
	revision, err := s.repo.GetRevision(ctx, id, number)
	if err != nil {
		return Revision{}, err
	}
	if !owner && !revision.Public {
		return Revision{}, ErrNotFound
	}
	return revision, nil
}

// DeleteRevision 讓作者移除不想保留的舊版本。
func (s *Service) DeleteRevision(ctx context.Context, id, number int, ownerID string) error {
	if id < 1 || number < 1 || ownerID == "" {
		return ErrNotFound
	}
	return s.repo.DeleteRevisionOwned(ctx, id, number, ownerID)
}

func (s *Service) visible(ctx context.Context, id int, viewerID string) (Article, bool, error) {
	if id < 1 {
		return Article{}, false, ErrNotFound
	}
	value, err := s.repo.Get(ctx, id)
	if err != nil {
		return Article{}, false, err
	}
	owner := viewerID != "" && value.OwnerID == viewerID
	if !owner && !value.Public {
		return Article{}, false, ErrNotFound
	}
	return value, owner, nil
}
