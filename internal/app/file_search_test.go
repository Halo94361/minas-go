package app

import (
	"context"
	"errors"
	"testing"

	"minas-go/internal/nas"
)

func TestBuildFileSearchRequestShapes(t *testing.T) {
	got := buildFileSearchRequest(FileSearchQuery{
		Type: "document", Keyword: "  合同  ", OrderBy: "size", Desc: true, PageSize: 50, Token: " t1 ",
	}, "")
	if got.Type != "document" || got.Page.Size != 50 || got.Page.Token != "t1" || got.Order.Basis != "size" || !got.Order.Desc {
		t.Fatalf("search request page/order = %+v", got)
	}
	if got.Options.Name == nil || got.Options.Name.Value != "合同" || got.Options.Name.WholeWordMatch {
		t.Fatalf("search name filter = %+v", got.Options.Name)
	}
	if len(got.Options.Option) != 1 || got.Options.Option[0] != "name" || got.Options.Path != nil {
		t.Fatalf("search options = %+v", got.Options)
	}

	scoped := buildFileSearchRequest(FileSearchQuery{
		Type: "other", ScopeCurrent: true, Parent: "/home/u1/pool0/data/docs", OrderBy: "bad-basis",
	}, "/home/u1/pool0/data/docs")
	if scoped.Type != "exfile" || scoped.Page.Size != 200 || scoped.Order.Basis != nas.FileOrderModified {
		t.Fatalf("scoped defaults = %+v", scoped)
	}
	if scoped.Options.Name != nil || len(scoped.Options.Option) != 1 || scoped.Options.Option[0] != "path" {
		t.Fatalf("empty keyword scoped options = %+v", scoped.Options)
	}
	if scoped.Options.Path == nil || scoped.Options.Path.Parent != "/home/u1/pool0/data/docs" || !scoped.Options.Path.Recursion {
		t.Fatalf("scoped path spec = %+v", scoped.Options.Path)
	}

	if normalizeFileSearchType("photo") != FileSearchTypePhoto || normalizeFileSearchType("weird") != FileSearchTypeAll {
		t.Fatalf("normalizeFileSearchType fallback failed")
	}
}

func TestBuildFavoriteSearchRequest(t *testing.T) {
	req := buildFavoriteSearchRequest(FileQuery{OrderBy: "modified_time", Desc: true, PageSize: 30, Token: "next"})
	if req.Type != "favorite" || req.Page.Size != 30 || req.Page.Token != "next" || req.Order.Basis != "modified_time" || !req.Order.Desc {
		t.Fatalf("favorite request = %+v", req)
	}
	if req.Options.Option == nil || len(req.Options.Option) != 0 {
		t.Fatalf("favorite option must be non-nil empty slice: %#v", req.Options.Option)
	}
}

func TestFileSearchFavoriteAndHistoryValidation(t *testing.T) {
	svc := &Services{}
	ctx := context.Background()
	if err := svc.SetFavorite(ctx, nil, true); err == nil {
		t.Fatal("SetFavorite accepted empty paths")
	}
	if err := svc.SetFavorite(ctx, []string{"/etc/passwd"}, true); err == nil {
		t.Fatal("SetFavorite accepted path outside roots without config")
	}
	if err := svc.DeleteOpenHistory(ctx, []string{"", "../escape"}); err == nil {
		t.Fatal("DeleteOpenHistory accepted invalid paths")
	}
	err := svc.DeleteOpenHistory(ctx, []string{"/home/u1/pool0/data/a.txt", "bad/../b"})
	var appErr *AppError
	if !errors.As(err, &appErr) || appErr.Code != "CONFIG" {
		t.Fatalf("expected CONFIG AppError after valid paths pass validation, got %v", err)
	}
}
