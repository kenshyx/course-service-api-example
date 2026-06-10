package store

import (
	"context"

	"github.com/jackc/pgx/v5"

	"course-service/internal/domain"
)

// CreateCourse inserts a new course owned by the current tenant and fills in
// the generated ID, provider and timestamp.
func (s *Store) CreateCourse(ctx context.Context, c *domain.Course) error {
	return s.inTx(ctx, func(tx pgx.Tx) error {
		c.ProviderID = providerID(ctx)
		const q = `
			INSERT INTO courses (provider_id, title, description)
			VALUES ($1, $2, $3)
			RETURNING id, created_at`
		err := tx.QueryRow(ctx, q, c.ProviderID, c.Title, c.Description).
			Scan(&c.ID, &c.CreatedAt)
		return translateError(err)
	})
}

// GetCourse returns a single course by ID. RLS guarantees a course owned by
// another provider is reported as not found.
func (s *Store) GetCourse(ctx context.Context, id string) (*domain.Course, error) {
	var c domain.Course
	err := s.inTx(ctx, func(tx pgx.Tx) error {
		const q = `
			SELECT id, provider_id, title, description, created_at
			FROM courses WHERE id = $1`
		return translateError(tx.QueryRow(ctx, q, id).
			Scan(&c.ID, &c.ProviderID, &c.Title, &c.Description, &c.CreatedAt))
	})
	if err != nil {
		return nil, err
	}
	return &c, nil
}

// ListCourses returns all courses owned by the current tenant, newest first.
func (s *Store) ListCourses(ctx context.Context) ([]domain.Course, error) {
	courses := make([]domain.Course, 0)
	err := s.inTx(ctx, func(tx pgx.Tx) error {
		const q = `
			SELECT id, provider_id, title, description, created_at
			FROM courses ORDER BY created_at DESC`
		rows, err := tx.Query(ctx, q)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var c domain.Course
			if err := rows.Scan(&c.ID, &c.ProviderID, &c.Title, &c.Description, &c.CreatedAt); err != nil {
				return err
			}
			courses = append(courses, c)
		}
		return rows.Err()
	})
	if err != nil {
		return nil, translateError(err)
	}
	return courses, nil
}

// UpdateCourse updates a course's mutable fields. A zero rows-affected result
// means the row does not exist for this tenant, surfaced as ErrNotFound.
func (s *Store) UpdateCourse(ctx context.Context, c *domain.Course) error {
	return s.inTx(ctx, func(tx pgx.Tx) error {
		const q = `
			UPDATE courses SET title = $1, description = $2
			WHERE id = $3
			RETURNING provider_id, created_at`
		err := tx.QueryRow(ctx, q, c.Title, c.Description, c.ID).
			Scan(&c.ProviderID, &c.CreatedAt)
		return translateError(err)
	})
}

// DeleteCourse removes a course (cascading to its chapters, lessons and
// videos). ErrNotFound is returned when nothing was deleted.
func (s *Store) DeleteCourse(ctx context.Context, id string) error {
	return s.inTx(ctx, func(tx pgx.Tx) error {
		cmd, err := tx.Exec(ctx, `DELETE FROM courses WHERE id = $1`, id)
		if err != nil {
			return translateError(err)
		}
		if cmd.RowsAffected() == 0 {
			return domain.ErrNotFound
		}
		return nil
	})
}
