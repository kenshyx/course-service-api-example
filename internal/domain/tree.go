package domain

// BuildChapterTree assembles a flat, path-ordered slice of chapter nodes into
// a forest of roots with their Children populated. The input is expected to be
// ordered such that a parent always appears before its descendants (the
// recursive SQL query guarantees this via an ordered materialised path), but
// the function does not rely on ordering for correctness — only for the final
// sibling order within each Children slice.
//
// It is a pure function with no I/O so the tree-shaping logic can be unit
// tested without a database.
func BuildChapterTree(flat []*ChapterNode) []*ChapterNode {
	byID := make(map[string]*ChapterNode, len(flat))
	for _, n := range flat {
		n.Children = []*ChapterNode{}
		byID[n.ID] = n
	}

	roots := make([]*ChapterNode, 0)
	for _, n := range flat {
		if n.ParentID == nil {
			roots = append(roots, n)
			continue
		}
		if parent, ok := byID[*n.ParentID]; ok {
			parent.Children = append(parent.Children, n)
			continue
		}
		// Defensive: a node whose parent is not in the set (should not happen
		// within a single course) is promoted to a root so it is never lost.
		roots = append(roots, n)
	}
	return roots
}
