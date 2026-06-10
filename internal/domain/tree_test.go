package domain

import "testing"

func strptr(s string) *string { return &s }

// TestBuildChapterTree verifies that a flat, path-ordered list of chapters is
// assembled into the correct nested structure, including multi-level nesting.
func TestBuildChapterTree(t *testing.T) {
	// Shape under test:
	//   A (root)
	//     A1
	//       A1a
	//     A2
	//   B (root)
	flat := []*ChapterNode{
		{ID: "A", ParentID: nil, Title: "A", Level: 1},
		{ID: "A1", ParentID: strptr("A"), Title: "A1", Level: 2},
		{ID: "A1a", ParentID: strptr("A1"), Title: "A1a", Level: 3},
		{ID: "A2", ParentID: strptr("A"), Title: "A2", Level: 2},
		{ID: "B", ParentID: nil, Title: "B", Level: 1},
	}

	roots := BuildChapterTree(flat)

	if len(roots) != 2 {
		t.Fatalf("expected 2 roots, got %d", len(roots))
	}
	if roots[0].ID != "A" || roots[1].ID != "B" {
		t.Fatalf("unexpected root order: %s, %s", roots[0].ID, roots[1].ID)
	}

	a := roots[0]
	if len(a.Children) != 2 {
		t.Fatalf("expected A to have 2 children, got %d", len(a.Children))
	}
	if a.Children[0].ID != "A1" || a.Children[1].ID != "A2" {
		t.Fatalf("unexpected children of A: %s, %s", a.Children[0].ID, a.Children[1].ID)
	}

	a1 := a.Children[0]
	if len(a1.Children) != 1 || a1.Children[0].ID != "A1a" {
		t.Fatalf("expected A1 to contain A1a, got %+v", a1.Children)
	}

	// B is a leaf root and must have an initialised (non-nil) children slice so
	// it serialises as [] rather than null.
	if roots[1].Children == nil {
		t.Fatal("expected B.Children to be non-nil")
	}
}

// TestBuildChapterTreeEmpty ensures an empty input yields an empty, non-nil
// forest.
func TestBuildChapterTreeEmpty(t *testing.T) {
	roots := BuildChapterTree(nil)
	if roots == nil {
		t.Fatal("expected non-nil slice")
	}
	if len(roots) != 0 {
		t.Fatalf("expected 0 roots, got %d", len(roots))
	}
}
