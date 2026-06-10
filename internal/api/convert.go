package api

import (
	"errors"
	"log/slog"
	"regexp"

	"course-service/internal/domain"
)

// uuidRE validates the X-Provider-ID header before it is used as a tenant key
// or cast to uuid by an RLS policy.
var uuidRE = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)

// --- pointer helpers (oapi-codegen models use pointers for optional fields) ---

func optStr(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

func derefStr(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

func derefI32(p *int32) int32 {
	if p == nil {
		return 0
	}
	return *p
}

// --- domain -> generated API model ---

func toCourse(c *domain.Course) Course {
	return Course{
		Id:          c.ID,
		ProviderId:  c.ProviderID,
		Title:       c.Title,
		Description: optStr(c.Description),
		CreatedAt:   c.CreatedAt,
	}
}

func toCourses(cs []domain.Course) []Course {
	out := make([]Course, 0, len(cs))
	for i := range cs {
		out = append(out, toCourse(&cs[i]))
	}
	return out
}

func toChapter(ch *domain.Chapter) Chapter {
	return Chapter{
		Id:         ch.ID,
		ProviderId: ch.ProviderID,
		CourseId:   ch.CourseID,
		ParentId:   ch.ParentID,
		Title:      ch.Title,
		SortOrder:  ch.SortOrder,
		CreatedAt:  ch.CreatedAt,
	}
}

func toLesson(l *domain.Lesson) Lesson {
	return Lesson{
		Id:         l.ID,
		ProviderId: l.ProviderID,
		ChapterId:  l.ChapterID,
		Title:      l.Title,
		SortOrder:  l.SortOrder,
		CreatedAt:  l.CreatedAt,
	}
}

func toVideo(v *domain.VideoMetadata) VideoMetadata {
	return VideoMetadata{
		Id:           v.ID,
		ProviderId:   v.ProviderID,
		LessonId:     v.LessonID,
		Title:        v.Title,
		Description:  optStr(v.Description),
		FileId:       v.FileID,
		SubtitleText: v.SubtitleText,
		CreatedAt:    v.CreatedAt,
	}
}

func toChapterNodes(nodes []*domain.ChapterNode) []ChapterNode {
	out := make([]ChapterNode, 0, len(nodes))
	for _, n := range nodes {
		children := toChapterNodes(n.Children)
		out = append(out, ChapterNode{
			Id:        n.ID,
			ParentId:  n.ParentID,
			Title:     n.Title,
			SortOrder: n.SortOrder,
			Level:     int32(n.Level),
			Children:  &children,
		})
	}
	return out
}

// --- error mapping ---

// classify maps a domain/store error onto a stable code and a safe,
// client-facing message.
func classify(err error) (code, message string) {
	switch {
	case errors.Is(err, domain.ErrNotFound):
		return "not_found", "resource not found"
	case errors.Is(err, domain.ErrConflict):
		return "conflict", "resource already exists"
	case errors.Is(err, domain.ErrInvalidReference):
		return "invalid_reference", "a referenced resource does not exist for this provider"
	default:
		return "internal_error", "internal server error"
	}
}

func errBody(err error) Error {
	code, msg := classify(err)
	return Error{Code: &code, Message: msg}
}

// internalError logs the underlying cause (which never reaches the client) and
// returns the generic 500 body.
func internalError(err error) Error {
	slog.Error("internal server error", "error", err)
	return errBody(err)
}

func isNotFound(err error) bool   { return errors.Is(err, domain.ErrNotFound) }
func isConflict(err error) bool   { return errors.Is(err, domain.ErrConflict) }
func isInvalidRef(err error) bool { return errors.Is(err, domain.ErrInvalidReference) }

// codeForStatus maps an HTTP status to the stable error code used in the Error
// body for transport-level failures (auth, validation, routing) that are
// rendered by the Echo error handler rather than a strict responder.
func codeForStatus(status int) string {
	switch status {
	case 400:
		return "bad_request"
	case 401:
		return "unauthorized"
	case 404:
		return "not_found"
	case 405:
		return "method_not_allowed"
	case 415:
		return "unsupported_media_type"
	default:
		return "internal_error"
	}
}
