package article

import (
	"context"
	"errors"
	"testing"
)

type repositoryStub struct {
	updatedOwner string
	deletedOwner string
	updateFound  bool
	deleteFound  bool
}

func (r *repositoryStub) List(context.Context, int, int) (Page, error) { return Page{}, nil }
func (r *repositoryStub) Get(context.Context, int) (Article, error)    { return Article{}, nil }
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
