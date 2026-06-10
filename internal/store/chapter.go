package store

import (
	"context"

	"github.com/jackc/pgx/v5"

	"course-service/internal/domain"
)

// CreateChapter inserts a chapter. The composite foreign keys in the schema
// ensure course_id and parent_id resolve to rows owned by the same tenant, so
// a tenant cannot graft a chapter onto another provider's course even though
// foreign-key checks bypass RLS.
func (s *Store) CreateChapter(ctx context.Context, ch *domain.Chapter) error {
	return s.inTx(ctx, func(tx pgx.Tx) error {
		ch.ProviderID = providerID(ctx)
		const q = `
			INSERT INTO chapters (provider_id, course_id, parent_id, title, sort_order)
			VALUES ($1, $2, $3, $4, $5)
			RETURNING id, created_at`
		err := tx.QueryRow(ctx, q, ch.ProviderID, ch.CourseID, ch.ParentID, ch.Title, ch.SortOrder).
			Scan(&ch.ID, &ch.CreatedAt)
		return translateError(err)
	})
}

// GetChapter returns a single chapter by ID.
func (s *Store) GetChapter(ctx context.Context, id string) (*domain.Chapter, error) {
	var ch domain.Chapter
	err := s.inTx(ctx, func(tx pgx.Tx) error {
		const q = `
			SELECT id, provider_id, course_id, parent_id, title, sort_order, created_at
			FROM chapters WHERE id = $1`
		return translateError(tx.QueryRow(ctx, q, id).
			Scan(&ch.ID, &ch.ProviderID, &ch.CourseID, &ch.ParentID, &ch.Title, &ch.SortOrder, &ch.CreatedAt))
	})
	if err != nil {
		return nil, err
	}
	return &ch, nil
}

// ListChaptersByCourse returns the chapters of a course ordered by their
// position, as a flat list.
func (s *Store) ListChaptersByCourse(ctx context.Context, courseID string) ([]domain.Chapter, error) {
	chapters := make([]domain.Chapter, 0)
	err := s.inTx(ctx, func(tx pgx.Tx) error {
		const q = `
			SELECT id, provider_id, course_id, parent_id, title, sort_order, created_at
			FROM chapters WHERE course_id = $1
			ORDER BY sort_order, created_at`
		rows, err := tx.Query(ctx, q, courseID)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var ch domain.Chapter
			if err := rows.Scan(&ch.ID, &ch.ProviderID, &ch.CourseID, &ch.ParentID, &ch.Title, &ch.SortOrder, &ch.CreatedAt); err != nil {
				return err
			}
			chapters = append(chapters, ch)
		}
		return rows.Err()
	})
	if err != nil {
		return nil, translateError(err)
	}
	return chapters, nil
}

// UpdateChapter updates a chapter's title, ordering and parent.
func (s *Store) UpdateChapter(ctx context.Context, ch *domain.Chapter) error {
	return s.inTx(ctx, func(tx pgx.Tx) error {
		const q = `
			UPDATE chapters SET title = $1, sort_order = $2, parent_id = $3
			WHERE id = $4
			RETURNING provider_id, course_id, created_at`
		err := tx.QueryRow(ctx, q, ch.Title, ch.SortOrder, ch.ParentID, ch.ID).
			Scan(&ch.ProviderID, &ch.CourseID, &ch.CreatedAt)
		return translateError(err)
	})
}

// DeleteChapter removes a chapter and, via ON DELETE CASCADE, its descendant
// chapters and their lessons.
func (s *Store) DeleteChapter(ctx context.Context, id string) error {
	return s.inTx(ctx, func(tx pgx.Tx) error {
		cmd, err := tx.Exec(ctx, `DELETE FROM chapters WHERE id = $1`, id)
		if err != nil {
			return translateError(err)
		}
		if cmd.RowsAffected() == 0 {
			return domain.ErrNotFound
		}
		return nil
	})
}

// GetChapterTree returns the chapter hierarchy of a course as a forest of
// roots. A recursive CTE walks the adjacency list, tagging each row with its
// depth and an ordered materialised path; BuildChapterTree then links the flat
// rows into parent/child relationships in memory.
func (s *Store) GetChapterTree(ctx context.Context, courseID string) ([]*domain.ChapterNode, error) {
	flat := make([]*domain.ChapterNode, 0)
	err := s.inTx(ctx, func(tx pgx.Tx) error {
		const q = `
			WITH RECURSIVE chapter_tree AS (
				-- Anchor: top-level chapters of the course.
				SELECT id, parent_id, title, sort_order,
				       ARRAY[lpad(sort_order::text, 10, '0') || ':' || id::text] AS path,
				       1 AS level
				FROM chapters
				WHERE course_id = $1 AND parent_id IS NULL

				UNION ALL

				-- Recurse: attach each child below its parent in the path.
				SELECT c.id, c.parent_id, c.title, c.sort_order,
				       t.path || (lpad(c.sort_order::text, 10, '0') || ':' || c.id::text),
				       t.level + 1
				FROM chapters c
				JOIN chapter_tree t ON c.parent_id = t.id
			)
			SELECT id, parent_id, title, sort_order, level
			FROM chapter_tree
			ORDER BY path`
		rows, err := tx.Query(ctx, q, courseID)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var n domain.ChapterNode
			if err := rows.Scan(&n.ID, &n.ParentID, &n.Title, &n.SortOrder, &n.Level); err != nil {
				return err
			}
			flat = append(flat, &n)
		}
		return rows.Err()
	})
	if err != nil {
		return nil, translateError(err)
	}
	return domain.BuildChapterTree(flat), nil
}
