package article

import (
	"context"
	"errors"
	"testing"
)

type repositoryStub struct {
	article      Article
	updatedOwner string
	deletedOwner string
	updateFound  bool
	deleteFound  bool
}

func (r *repositoryStub) List(context.Context, int, int) (Page, error)       { return Page{}, nil }
func (r *repositoryStub) Get(context.Context, int) (Article, error)          { return Article{}, nil }
func (r *repositoryStub) ListPublic(context.Context, int, int) (Page, error) { return Page{}, nil }
func (r *repositoryStub) GetPublic(context.Context, int) (Article, error)    { return r.article, nil }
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
