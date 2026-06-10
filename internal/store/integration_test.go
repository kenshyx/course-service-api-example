package store

import (
	"context"
	"errors"
	"os"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"course-service/internal/domain"
	"course-service/internal/tenant"
)

// setupStore connects to the database named by TEST_DATABASE_URL (or
// DATABASE_URL), applies the schema, and returns a ready Store. The test is
// skipped when no database is configured so the unit-test suite stays runnable
// without infrastructure.
func setupStore(t *testing.T) *Store {
	t.Helper()

	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		url = os.Getenv("DATABASE_URL")
	}
	if url == "" {
		t.Skip("set TEST_DATABASE_URL or DATABASE_URL to run store integration tests")
	}

	ctx := context.Background()
	pool, err := pgxpool.New(ctx, url)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	t.Cleanup(pool.Close)

	if err := pool.Ping(ctx); err != nil {
		t.Skipf("database not reachable (%v); skipping integration tests", err)
	}

	s := New(pool)
	if err := s.Migrate(ctx); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	return s
}

// seedProvider inserts a provider row directly (providers is the tenant root
// and carries no RLS).
func seedProvider(t *testing.T, s *Store, id, name string) {
	t.Helper()
	_, err := s.pool.Exec(context.Background(),
		`INSERT INTO providers (id, name) VALUES ($1, $2) ON CONFLICT (id) DO NOTHING`, id, name)
	if err != nil {
		t.Fatalf("seed provider: %v", err)
	}
}

const (
	tenantA = "11111111-1111-1111-1111-111111111111"
	tenantB = "22222222-2222-2222-2222-222222222222"
)

// TestTenantIsolation proves that Row Level Security prevents one provider from
// reading or mutating another provider's data.
func TestTenantIsolation(t *testing.T) {
	s := setupStore(t)
	seedProvider(t, s, tenantA, "Tenant A")
	seedProvider(t, s, tenantB, "Tenant B")

	ctxA := tenant.WithProviderID(context.Background(), tenantA)
	ctxB := tenant.WithProviderID(context.Background(), tenantB)

	// Tenant A creates a course.
	course := &domain.Course{Title: "Sensitive IP Course", Description: "protected"}
	if err := s.CreateCourse(ctxA, course); err != nil {
		t.Fatalf("tenant A create course: %v", err)
	}

	// Tenant A reads it back.
	got, err := s.GetCourse(ctxA, course.ID)
	if err != nil {
		t.Fatalf("tenant A read own course: %v", err)
	}
	if got.Title != course.Title {
		t.Errorf("title mismatch: got %q want %q", got.Title, course.Title)
	}

	// Tenant B must NOT be able to read it.
	if _, err := s.GetCourse(ctxB, course.ID); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("tenant B read tenant A course: got %v, want ErrNotFound", err)
	}

	// Tenant B must NOT be able to overwrite it.
	hijack := &domain.Course{ID: course.ID, Title: "Hijacked"}
	if err := s.UpdateCourse(ctxB, hijack); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("tenant B update tenant A course: got %v, want ErrNotFound", err)
	}

	// Tenant B must NOT be able to delete it.
	if err := s.DeleteCourse(ctxB, course.ID); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("tenant B delete tenant A course: got %v, want ErrNotFound", err)
	}

	// And the course is still intact for tenant A.
	if _, err := s.GetCourse(ctxA, course.ID); err != nil {
		t.Fatalf("tenant A course was affected by tenant B: %v", err)
	}
}

// TestCrossTenantReferenceBlocked proves that the composite foreign keys stop a
// tenant from attaching a chapter to another tenant's course, even though
// foreign-key checks run with RLS bypassed.
func TestCrossTenantReferenceBlocked(t *testing.T) {
	s := setupStore(t)
	seedProvider(t, s, tenantA, "Tenant A")
	seedProvider(t, s, tenantB, "Tenant B")

	ctxA := tenant.WithProviderID(context.Background(), tenantA)
	ctxB := tenant.WithProviderID(context.Background(), tenantB)

	// Tenant A owns a course.
	course := &domain.Course{Title: "A's course"}
	if err := s.CreateCourse(ctxA, course); err != nil {
		t.Fatalf("tenant A create course: %v", err)
	}

	// Tenant B, knowing the course UUID, tries to graft a chapter onto it.
	chapter := &domain.Chapter{CourseID: course.ID, Title: "B's intrusion"}
	err := s.CreateChapter(ctxB, chapter)
	if !errors.Is(err, domain.ErrInvalidReference) {
		t.Fatalf("tenant B chapter on tenant A course: got %v, want ErrInvalidReference", err)
	}
}

// TestChapterTree exercises the recursive tree query end to end.
func TestChapterTree(t *testing.T) {
	s := setupStore(t)
	seedProvider(t, s, tenantA, "Tenant A")
	ctx := tenant.WithProviderID(context.Background(), tenantA)

	course := &domain.Course{Title: "Tree course"}
	if err := s.CreateCourse(ctx, course); err != nil {
		t.Fatalf("create course: %v", err)
	}

	root := &domain.Chapter{CourseID: course.ID, Title: "Root", SortOrder: 0}
	if err := s.CreateChapter(ctx, root); err != nil {
		t.Fatalf("create root chapter: %v", err)
	}
	child := &domain.Chapter{CourseID: course.ID, ParentID: &root.ID, Title: "Child", SortOrder: 0}
	if err := s.CreateChapter(ctx, child); err != nil {
		t.Fatalf("create child chapter: %v", err)
	}

	tree, err := s.GetChapterTree(ctx, course.ID)
	if err != nil {
		t.Fatalf("get tree: %v", err)
	}
	if len(tree) != 1 {
		t.Fatalf("expected 1 root, got %d", len(tree))
	}
	if tree[0].ID != root.ID {
		t.Fatalf("unexpected root: %s", tree[0].ID)
	}
	if len(tree[0].Children) != 1 || tree[0].Children[0].ID != child.ID {
		t.Fatalf("expected child under root, got %+v", tree[0].Children)
	}
	if tree[0].Children[0].Level != 2 {
		t.Errorf("expected child level 2, got %d", tree[0].Children[0].Level)
	}
}
