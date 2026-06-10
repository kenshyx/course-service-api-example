package store

import (
	"context"

	"github.com/jackc/pgx/v5"

	"course-service/internal/domain"
)

// CreateLesson inserts a lesson under a chapter.
func (s *Store) CreateLesson(ctx context.Context, l *domain.Lesson) error {
	return s.inTx(ctx, func(tx pgx.Tx) error {
		l.ProviderID = providerID(ctx)
		const q = `
			INSERT INTO lessons (provider_id, chapter_id, title, sort_order)
			VALUES ($1, $2, $3, $4)
			RETURNING id, created_at`
		err := tx.QueryRow(ctx, q, l.ProviderID, l.ChapterID, l.Title, l.SortOrder).
			Scan(&l.ID, &l.CreatedAt)
		return translateError(err)
	})
}

// GetLesson returns a single lesson by ID.
func (s *Store) GetLesson(ctx context.Context, id string) (*domain.Lesson, error) {
	var l domain.Lesson
	err := s.inTx(ctx, func(tx pgx.Tx) error {
		const q = `
			SELECT id, provider_id, chapter_id, title, sort_order, created_at
			FROM lessons WHERE id = $1`
		return translateError(tx.QueryRow(ctx, q, id).
			Scan(&l.ID, &l.ProviderID, &l.ChapterID, &l.Title, &l.SortOrder, &l.CreatedAt))
	})
	if err != nil {
		return nil, err
	}
	return &l, nil
}

// ListLessonsByChapter returns the lessons of a chapter ordered by position.
func (s *Store) ListLessonsByChapter(ctx context.Context, chapterID string) ([]domain.Lesson, error) {
	lessons := make([]domain.Lesson, 0)
	err := s.inTx(ctx, func(tx pgx.Tx) error {
		const q = `
			SELECT id, provider_id, chapter_id, title, sort_order, created_at
			FROM lessons WHERE chapter_id = $1
			ORDER BY sort_order, created_at`
		rows, err := tx.Query(ctx, q, chapterID)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var l domain.Lesson
			if err := rows.Scan(&l.ID, &l.ProviderID, &l.ChapterID, &l.Title, &l.SortOrder, &l.CreatedAt); err != nil {
				return err
			}
			lessons = append(lessons, l)
		}
		return rows.Err()
	})
	if err != nil {
		return nil, translateError(err)
	}
	return lessons, nil
}

// UpdateLesson updates a lesson's title, ordering and owning chapter.
func (s *Store) UpdateLesson(ctx context.Context, l *domain.Lesson) error {
	return s.inTx(ctx, func(tx pgx.Tx) error {
		const q = `
			UPDATE lessons SET title = $1, sort_order = $2, chapter_id = $3
			WHERE id = $4
			RETURNING provider_id, created_at`
		err := tx.QueryRow(ctx, q, l.Title, l.SortOrder, l.ChapterID, l.ID).
			Scan(&l.ProviderID, &l.CreatedAt)
		return translateError(err)
	})
}

// DeleteLesson removes a lesson and its attached video metadata.
func (s *Store) DeleteLesson(ctx context.Context, id string) error {
	return s.inTx(ctx, func(tx pgx.Tx) error {
		cmd, err := tx.Exec(ctx, `DELETE FROM lessons WHERE id = $1`, id)
		if err != nil {
			return translateError(err)
		}
		if cmd.RowsAffected() == 0 {
			return domain.ErrNotFound
		}
		return nil
	})
}
