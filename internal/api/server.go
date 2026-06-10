// Package api contains the oapi-codegen-generated transport (api.gen.go) and
// the hand-written code that implements it: the strict server, the model
// conversions, and the chi router with auth and request-validation middleware.
package api

import (
	"context"

	"course-service/internal/domain"
	"course-service/internal/store"
)

// Server implements the generated StrictServerInterface by delegating to the
// store. The provider identity is already on ctx (placed there by the
// providerAuth middleware) and is consumed by the store's RLS binding.
type Server struct {
	store *store.Store
}

// NewServer returns a Server backed by the given store.
func NewServer(s *store.Store) *Server {
	return &Server{store: s}
}

// compile-time assertion that Server satisfies the generated interface.
var _ StrictServerInterface = (*Server)(nil)

// ---- Courses ---------------------------------------------------------------

func (s *Server) CreateCourse(ctx context.Context, request CreateCourseRequestObject) (CreateCourseResponseObject, error) {
	c := &domain.Course{Title: request.Body.Title, Description: derefStr(request.Body.Description)}
	if err := s.store.CreateCourse(ctx, c); err != nil {
		return CreateCourse500JSONResponse{InternalErrorJSONResponse(internalError(err))}, nil
	}
	return CreateCourse201JSONResponse(toCourse(c)), nil
}

func (s *Server) ListCourses(ctx context.Context, _ ListCoursesRequestObject) (ListCoursesResponseObject, error) {
	list, err := s.store.ListCourses(ctx)
	if err != nil {
		return ListCourses500JSONResponse{InternalErrorJSONResponse(internalError(err))}, nil
	}
	return ListCourses200JSONResponse(toCourses(list)), nil
}

func (s *Server) GetCourse(ctx context.Context, request GetCourseRequestObject) (GetCourseResponseObject, error) {
	c, err := s.store.GetCourse(ctx, request.Id)
	if err != nil {
		if isNotFound(err) {
			return GetCourse404JSONResponse{NotFoundJSONResponse(errBody(err))}, nil
		}
		return GetCourse500JSONResponse{InternalErrorJSONResponse(internalError(err))}, nil
	}
	return GetCourse200JSONResponse(toCourse(c)), nil
}

func (s *Server) UpdateCourse(ctx context.Context, request UpdateCourseRequestObject) (UpdateCourseResponseObject, error) {
	c := &domain.Course{ID: request.Id, Title: request.Body.Title, Description: derefStr(request.Body.Description)}
	if err := s.store.UpdateCourse(ctx, c); err != nil {
		if isNotFound(err) {
			return UpdateCourse404JSONResponse{NotFoundJSONResponse(errBody(err))}, nil
		}
		return UpdateCourse500JSONResponse{InternalErrorJSONResponse(internalError(err))}, nil
	}
	return UpdateCourse200JSONResponse(toCourse(c)), nil
}

func (s *Server) DeleteCourse(ctx context.Context, request DeleteCourseRequestObject) (DeleteCourseResponseObject, error) {
	if err := s.store.DeleteCourse(ctx, request.Id); err != nil {
		if isNotFound(err) {
			return DeleteCourse404JSONResponse{NotFoundJSONResponse(errBody(err))}, nil
		}
		return DeleteCourse500JSONResponse{InternalErrorJSONResponse(internalError(err))}, nil
	}
	return DeleteCourse204Response{}, nil
}

func (s *Server) GetCourseTree(ctx context.Context, request GetCourseTreeRequestObject) (GetCourseTreeResponseObject, error) {
	tree, err := s.store.GetChapterTree(ctx, request.Id)
	if err != nil {
		return GetCourseTree500JSONResponse{InternalErrorJSONResponse(internalError(err))}, nil
	}
	return GetCourseTree200JSONResponse(toChapterNodes(tree)), nil
}

// ---- Chapters --------------------------------------------------------------

func (s *Server) CreateChapter(ctx context.Context, request CreateChapterRequestObject) (CreateChapterResponseObject, error) {
	ch := &domain.Chapter{
		CourseID:  request.Body.CourseId,
		ParentID:  request.Body.ParentId,
		Title:     request.Body.Title,
		SortOrder: derefI32(request.Body.SortOrder),
	}
	if err := s.store.CreateChapter(ctx, ch); err != nil {
		if isInvalidRef(err) {
			return CreateChapter422JSONResponse{UnprocessableEntityJSONResponse(errBody(err))}, nil
		}
		return CreateChapter500JSONResponse{InternalErrorJSONResponse(internalError(err))}, nil
	}
	return CreateChapter201JSONResponse(toChapter(ch)), nil
}

func (s *Server) GetChapter(ctx context.Context, request GetChapterRequestObject) (GetChapterResponseObject, error) {
	ch, err := s.store.GetChapter(ctx, request.Id)
	if err != nil {
		if isNotFound(err) {
			return GetChapter404JSONResponse{NotFoundJSONResponse(errBody(err))}, nil
		}
		return GetChapter500JSONResponse{InternalErrorJSONResponse(internalError(err))}, nil
	}
	return GetChapter200JSONResponse(toChapter(ch)), nil
}

func (s *Server) UpdateChapter(ctx context.Context, request UpdateChapterRequestObject) (UpdateChapterResponseObject, error) {
	ch := &domain.Chapter{
		ID:        request.Id,
		ParentID:  request.Body.ParentId,
		Title:     request.Body.Title,
		SortOrder: derefI32(request.Body.SortOrder),
	}
	if err := s.store.UpdateChapter(ctx, ch); err != nil {
		if isNotFound(err) {
			return UpdateChapter404JSONResponse{NotFoundJSONResponse(errBody(err))}, nil
		}
		return UpdateChapter500JSONResponse{InternalErrorJSONResponse(internalError(err))}, nil
	}
	return UpdateChapter200JSONResponse(toChapter(ch)), nil
}

func (s *Server) DeleteChapter(ctx context.Context, request DeleteChapterRequestObject) (DeleteChapterResponseObject, error) {
	if err := s.store.DeleteChapter(ctx, request.Id); err != nil {
		if isNotFound(err) {
			return DeleteChapter404JSONResponse{NotFoundJSONResponse(errBody(err))}, nil
		}
		return DeleteChapter500JSONResponse{InternalErrorJSONResponse(internalError(err))}, nil
	}
	return DeleteChapter204Response{}, nil
}

// ---- Lessons ---------------------------------------------------------------

func (s *Server) CreateLesson(ctx context.Context, request CreateLessonRequestObject) (CreateLessonResponseObject, error) {
	l := &domain.Lesson{
		ChapterID: request.Body.ChapterId,
		Title:     request.Body.Title,
		SortOrder: derefI32(request.Body.SortOrder),
	}
	if err := s.store.CreateLesson(ctx, l); err != nil {
		if isInvalidRef(err) {
			return CreateLesson422JSONResponse{UnprocessableEntityJSONResponse(errBody(err))}, nil
		}
		return CreateLesson500JSONResponse{InternalErrorJSONResponse(internalError(err))}, nil
	}
	return CreateLesson201JSONResponse(toLesson(l)), nil
}

func (s *Server) GetLesson(ctx context.Context, request GetLessonRequestObject) (GetLessonResponseObject, error) {
	l, err := s.store.GetLesson(ctx, request.Id)
	if err != nil {
		if isNotFound(err) {
			return GetLesson404JSONResponse{NotFoundJSONResponse(errBody(err))}, nil
		}
		return GetLesson500JSONResponse{InternalErrorJSONResponse(internalError(err))}, nil
	}
	return GetLesson200JSONResponse(toLesson(l)), nil
}

func (s *Server) UpdateLesson(ctx context.Context, request UpdateLessonRequestObject) (UpdateLessonResponseObject, error) {
	l := &domain.Lesson{
		ID:        request.Id,
		ChapterID: request.Body.ChapterId,
		Title:     request.Body.Title,
		SortOrder: derefI32(request.Body.SortOrder),
	}
	if err := s.store.UpdateLesson(ctx, l); err != nil {
		if isNotFound(err) {
			return UpdateLesson404JSONResponse{NotFoundJSONResponse(errBody(err))}, nil
		}
		return UpdateLesson500JSONResponse{InternalErrorJSONResponse(internalError(err))}, nil
	}
	return UpdateLesson200JSONResponse(toLesson(l)), nil
}

func (s *Server) DeleteLesson(ctx context.Context, request DeleteLessonRequestObject) (DeleteLessonResponseObject, error) {
	if err := s.store.DeleteLesson(ctx, request.Id); err != nil {
		if isNotFound(err) {
			return DeleteLesson404JSONResponse{NotFoundJSONResponse(errBody(err))}, nil
		}
		return DeleteLesson500JSONResponse{InternalErrorJSONResponse(internalError(err))}, nil
	}
	return DeleteLesson204Response{}, nil
}

// ---- Video metadata --------------------------------------------------------

func (s *Server) CreateVideoMetadata(ctx context.Context, request CreateVideoMetadataRequestObject) (CreateVideoMetadataResponseObject, error) {
	v := &domain.VideoMetadata{
		LessonID:     request.Body.LessonId,
		Title:        request.Body.Title,
		Description:  derefStr(request.Body.Description),
		FileID:       request.Body.FileId,
		SubtitleText: request.Body.SubtitleText,
	}
	if err := s.store.CreateVideoMetadata(ctx, v); err != nil {
		switch {
		case isConflict(err):
			return CreateVideoMetadata409JSONResponse{ConflictJSONResponse(errBody(err))}, nil
		case isInvalidRef(err):
			return CreateVideoMetadata422JSONResponse{UnprocessableEntityJSONResponse(errBody(err))}, nil
		default:
			return CreateVideoMetadata500JSONResponse{InternalErrorJSONResponse(internalError(err))}, nil
		}
	}
	return CreateVideoMetadata201JSONResponse(toVideo(v)), nil
}

func (s *Server) GetVideoMetadata(ctx context.Context, request GetVideoMetadataRequestObject) (GetVideoMetadataResponseObject, error) {
	v, err := s.store.GetVideoMetadata(ctx, request.Id)
	if err != nil {
		if isNotFound(err) {
			return GetVideoMetadata404JSONResponse{NotFoundJSONResponse(errBody(err))}, nil
		}
		return GetVideoMetadata500JSONResponse{InternalErrorJSONResponse(internalError(err))}, nil
	}
	return GetVideoMetadata200JSONResponse(toVideo(v)), nil
}

func (s *Server) UpdateVideoMetadata(ctx context.Context, request UpdateVideoMetadataRequestObject) (UpdateVideoMetadataResponseObject, error) {
	v := &domain.VideoMetadata{
		ID:           request.Id,
		Title:        request.Body.Title,
		Description:  derefStr(request.Body.Description),
		FileID:       request.Body.FileId,
		SubtitleText: request.Body.SubtitleText,
	}
	if err := s.store.UpdateVideoMetadata(ctx, v); err != nil {
		if isNotFound(err) {
			return UpdateVideoMetadata404JSONResponse{NotFoundJSONResponse(errBody(err))}, nil
		}
		return UpdateVideoMetadata500JSONResponse{InternalErrorJSONResponse(internalError(err))}, nil
	}
	return UpdateVideoMetadata200JSONResponse(toVideo(v)), nil
}

func (s *Server) DeleteVideoMetadata(ctx context.Context, request DeleteVideoMetadataRequestObject) (DeleteVideoMetadataResponseObject, error) {
	if err := s.store.DeleteVideoMetadata(ctx, request.Id); err != nil {
		if isNotFound(err) {
			return DeleteVideoMetadata404JSONResponse{NotFoundJSONResponse(errBody(err))}, nil
		}
		return DeleteVideoMetadata500JSONResponse{InternalErrorJSONResponse(internalError(err))}, nil
	}
	return DeleteVideoMetadata204Response{}, nil
}
