package store

import (
	"context"

	"github.com/jackc/pgx/v5"

	"course-service/internal/domain"
)

// CreateVideoMetadata attaches video metadata to a lesson. A lesson may hold at
// most one video (enforced by a unique constraint), so a second insert for the
// same lesson surfaces as ErrConflict.
func (s *Store) CreateVideoMetadata(ctx context.Context, v *domain.VideoMetadata) error {
	return s.inTx(ctx, func(tx pgx.Tx) error {
		v.ProviderID = providerID(ctx)
		const q = `
			INSERT INTO video_metadata (provider_id, lesson_id, title, description, file_id, subtitle_text)
			VALUES ($1, $2, $3, $4, $5, $6)
			RETURNING id, created_at`
		err := tx.QueryRow(ctx, q, v.ProviderID, v.LessonID, v.Title, v.Description, v.FileID, v.SubtitleText).
			Scan(&v.ID, &v.CreatedAt)
		return translateError(err)
	})
}

// GetVideoMetadata returns a single video metadata row by ID.
func (s *Store) GetVideoMetadata(ctx context.Context, id string) (*domain.VideoMetadata, error) {
	var v domain.VideoMetadata
	err := s.inTx(ctx, func(tx pgx.Tx) error {
		const q = `
			SELECT id, provider_id, lesson_id, title, description, file_id, subtitle_text, created_at
			FROM video_metadata WHERE id = $1`
		return translateError(tx.QueryRow(ctx, q, id).
			Scan(&v.ID, &v.ProviderID, &v.LessonID, &v.Title, &v.Description, &v.FileID, &v.SubtitleText, &v.CreatedAt))
	})
	if err != nil {
		return nil, err
	}
	return &v, nil
}

// GetVideoMetadataByLesson returns the video metadata attached to a lesson.
func (s *Store) GetVideoMetadataByLesson(ctx context.Context, lessonID string) (*domain.VideoMetadata, error) {
	var v domain.VideoMetadata
	err := s.inTx(ctx, func(tx pgx.Tx) error {
		const q = `
			SELECT id, provider_id, lesson_id, title, description, file_id, subtitle_text, created_at
			FROM video_metadata WHERE lesson_id = $1`
		return translateError(tx.QueryRow(ctx, q, lessonID).
			Scan(&v.ID, &v.ProviderID, &v.LessonID, &v.Title, &v.Description, &v.FileID, &v.SubtitleText, &v.CreatedAt))
	})
	if err != nil {
		return nil, err
	}
	return &v, nil
}

// UpdateVideoMetadata updates the mutable fields of a video metadata row.
func (s *Store) UpdateVideoMetadata(ctx context.Context, v *domain.VideoMetadata) error {
	return s.inTx(ctx, func(tx pgx.Tx) error {
		const q = `
			UPDATE video_metadata
			SET title = $1, description = $2, file_id = $3, subtitle_text = $4
			WHERE id = $5
			RETURNING provider_id, lesson_id, created_at`
		err := tx.QueryRow(ctx, q, v.Title, v.Description, v.FileID, v.SubtitleText, v.ID).
			Scan(&v.ProviderID, &v.LessonID, &v.CreatedAt)
		return translateError(err)
	})
}

// DeleteVideoMetadata removes a video metadata row.
func (s *Store) DeleteVideoMetadata(ctx context.Context, id string) error {
	return s.inTx(ctx, func(tx pgx.Tx) error {
		cmd, err := tx.Exec(ctx, `DELETE FROM video_metadata WHERE id = $1`, id)
		if err != nil {
			return translateError(err)
		}
		if cmd.RowsAffected() == 0 {
			return domain.ErrNotFound
		}
		return nil
	})
}
