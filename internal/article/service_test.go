package article

import (
	"context"
	"errors"
	"testing"
)

type repositoryStub struct {
	article      Article
	revisions    []Revision
	updatedOwner string
	deletedOwner string
	updateFound  bool
	deleteFound  bool
}

func (r *repositoryStub) List(context.Context, int, int) (Page, error)       { return Page{}, nil }
func (r *repositoryStub) Get(context.Context, int) (Article, error)          { return r.article, nil }
func (r *repositoryStub) ListPublic(context.Context, int, int) (Page, error) { return Page{}, nil }
func (r *repositoryStub) GetPublic(context.Context, int) (Article, error)    { return r.article, nil }
func (r *repositoryStub) ListRevisions(context.Context, int) ([]Revision, error) {
	return r.revisions, nil
}
func (r *repositoryStub) GetRevision(_ context.Context, _, number int) (Revision, error) {
	for _, revision := range r.revisions {
		if revision.Number == number {
			return revision, nil
		}
	}
	return Revision{}, ErrNotFound
}
func (r *repositoryStub) DeleteRevisionOwned(context.Context, int, int, string) error { return nil }
func (r *repositoryStub) Create(context.Context, string, Draft) (Article, error) {
	return Article{}, nil
}
func (r *repositoryStub) UpdateOwned(_ context.Context, _ int, owner string, _ Draft) (Article, bool, error) {
	r.updatedOwner = owner
	return Article{}, r.updateFound, nil
}
func (r *repositoryStub) DeleteOwned(_ context.Context, _ int, owner string) (bool, error) {
	r.deletedOwner = owner
	return r.deleteFound, nil
}

func TestServiceRejectsUpdateByNonOwnerAsNotFound(t *testing.T) {
	repo := &repositoryStub{}
	service := NewService(repo)
	_, err := service.Update(context.Background(), 41, "intruder", Draft{Title: "title", Content: "body"})
	if !errors.Is(err, ErrNotFound) {
		t.Fatalf("Update error = %v, want ErrNotFound", err)
	}
	if repo.updatedOwner != "intruder" {
		t.Fatalf("repository owner = %q, want caller identity", repo.updatedOwner)
	}
}

func TestServiceValidatesArticleDraft(t *testing.T) {
	repo := &repositoryStub{}
	service := NewService(repo)
	_, err := service.Create(context.Background(), "owner", Draft{Title: "  ", Content: "body"})
	if !errors.Is(err, ErrInvalid) {
		t.Fatalf("Create error = %v, want ErrInvalid", err)
	}
}

func TestServiceHidesArticlesThatAreNotPublic(t *testing.T) {
	for _, public := range []bool{true, false} {
		service := NewService(&repositoryStub{article: Article{ID: 7, Public: public}})
		_, err := service.GetPublic(context.Background(), 7)
		if public && err != nil {
			t.Errorf("public article: error = %v, want nil", err)
		}
		if !public && !errors.Is(err, ErrNotFound) {
			t.Errorf("non-public article: error = %v, want ErrNotFound", err)
		}
	}
}

func TestHistoryHidesRevisionsThatWereNeverPublic(t *testing.T) {
	ctx := context.Background()
	repo := &repositoryStub{
		article:   Article{ID: 7, OwnerID: "alice", Public: true},
		revisions: []Revision{{Number: 1}, {Number: 2, Public: true}, {Number: 3, Public: true}},
	}
	service := NewService(repo)
	for viewer, want := range map[string]int{"alice": 3, "bob": 2, "": 2} {
		history, err := service.History(ctx, 7, viewer)
		if err != nil || len(history.Revisions) != want || history.Owner != (viewer == "alice") {
			t.Errorf("viewer %q: history = %+v, %v; want %d revisions", viewer, history, err, want)
		}
		_, err = service.Revision(ctx, 7, 1, viewer)
		if hidden := errors.Is(err, ErrNotFound); hidden == (viewer == "alice") {
			t.Errorf("viewer %q: private revision error = %v", viewer, err)
		}
	}

	// 文章取消公開後，曾經公開的版本也要一起隱藏
	repo.article.Public = false
	for _, viewer := range []string{"", "bob"} {
		if _, err := service.History(ctx, 7, viewer); !errors.Is(err, ErrNotFound) {
			t.Errorf("viewer %q: history error = %v, want ErrNotFound", viewer, err)
		}
		if _, err := service.Revision(ctx, 7, 2, viewer); !errors.Is(err, ErrNotFound) {
			t.Errorf("viewer %q: revision error = %v, want ErrNotFound", viewer, err)
		}
	}
	// 沒有作者的文章不能被未登入的訪客當成自己的
	repo.article.OwnerID = ""
	if _, err := service.History(ctx, 7, ""); !errors.Is(err, ErrNotFound) {
		t.Errorf("ownerless article: error = %v, want ErrNotFound", err)
	}
}
