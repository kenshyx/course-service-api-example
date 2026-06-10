// Package domain holds the core entities of the course service together with
// the sentinel errors used to communicate outcomes across layers. It has no
// dependency on the database or transport layers so it can be unit-tested in
// isolation.
package domain

import (
	"errors"
	"time"
)

// Sentinel errors returned by the store layer. The API layer maps each of
// these to an HTTP status code, keeping transport concerns out of the store.
var (
	// ErrNotFound is returned when a row does not exist for the current
	// tenant. Because Row Level Security filters out other tenants' rows, an
	// attempt to read another provider's resource is indistinguishable from a
	// genuinely missing row — both surface as ErrNotFound.
	ErrNotFound = errors.New("resource not found")

	// ErrConflict is returned on a unique-constraint violation, e.g. creating
	// a second video_metadata row for the same lesson.
	ErrConflict = errors.New("resource conflict")

	// ErrInvalidReference is returned when a foreign key points at a row that
	// does not exist within the current tenant (e.g. a chapter referencing a
	// course owned by another provider).
	ErrInvalidReference = errors.New("referenced resource does not exist")
)

// Course is a top-level container of content owned by a single provider.
type Course struct {
	ID          string    `json:"id"`
	ProviderID  string    `json:"provider_id"`
	Title       string    `json:"title"`
	Description string    `json:"description"`
	CreatedAt   time.Time `json:"created_at"`
}

// Chapter is a node in a course's content hierarchy. A nil ParentID marks a
// top-level chapter; a non-nil ParentID references another chapter, which is
// how arbitrary nesting (chapter → subchapter → …) is modelled.
type Chapter struct {
	ID         string    `json:"id"`
	ProviderID string    `json:"provider_id"`
	CourseID   string    `json:"course_id"`
	ParentID   *string   `json:"parent_id"`
	Title      string    `json:"title"`
	SortOrder  int32     `json:"sort_order"`
	CreatedAt  time.Time `json:"created_at"`
}

// Lesson is a leaf unit of teaching content that lives inside a chapter.
type Lesson struct {
	ID         string    `json:"id"`
	ProviderID string    `json:"provider_id"`
	ChapterID  string    `json:"chapter_id"`
	Title      string    `json:"title"`
	SortOrder  int32     `json:"sort_order"`
	CreatedAt  time.Time `json:"created_at"`
}

// VideoMetadata describes the video attached to a lesson (1:1). The service
// intentionally stores only metadata — no upload, transcoding or streaming.
// SubtitleText is persisted as plain text but the schema also derives a
// PostgreSQL tsvector from it so full-text search can be added later without a
// data migration.
type VideoMetadata struct {
	ID           string    `json:"id"`
	ProviderID   string    `json:"provider_id"`
	LessonID     string    `json:"lesson_id"`
	Title        string    `json:"title"`
	Description  string    `json:"description"`
	FileID       string    `json:"file_id"`
	SubtitleText string    `json:"subtitle_text"`
	CreatedAt    time.Time `json:"created_at"`
}

// ChapterNode is a chapter enriched with its depth and children, used to
// render a course's chapter hierarchy as a tree.
type ChapterNode struct {
	ID        string         `json:"id"`
	ParentID  *string        `json:"parent_id"`
	Title     string         `json:"title"`
	SortOrder int32          `json:"sort_order"`
	Level     int            `json:"level"`
	Children  []*ChapterNode `json:"children"`
}
