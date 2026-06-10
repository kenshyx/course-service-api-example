-- Schema, indexes and Row Level Security policies for the course service.
-- The script is idempotent: it uses IF NOT EXISTS / DROP-then-CREATE so it can
-- be applied repeatedly (including automatically on server startup in dev).
--
-- IMPORTANT: this migration is expected to run as a NON-superuser role
-- (app_user). Superusers and roles with BYPASSRLS ignore Row Level Security
-- entirely, so the application must never connect as one. gen_random_uuid() is
-- a built-in (PostgreSQL 13+), avoiding the superuser-only uuid-ossp extension.

-- ---------------------------------------------------------------------------
-- 1. Providers — the tenant root. Has no provider_id and no RLS of its own.
-- ---------------------------------------------------------------------------
CREATE TABLE IF NOT EXISTS providers (
    id         UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    name       VARCHAR(255) NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- ---------------------------------------------------------------------------
-- 2. Courses
-- The UNIQUE (provider_id, id) lets child tables reference courses with a
-- composite foreign key, which pins a child to its parent's tenant.
-- ---------------------------------------------------------------------------
CREATE TABLE IF NOT EXISTS courses (
    id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    provider_id UUID NOT NULL REFERENCES providers(id) ON DELETE CASCADE,
    title       VARCHAR(255) NOT NULL,
    description TEXT NOT NULL DEFAULT '',
    created_at  TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (provider_id, id)
);

-- ---------------------------------------------------------------------------
-- 3. Chapters — self-referential hierarchy via parent_id.
-- Composite foreign keys on (provider_id, course_id) and (provider_id,
-- parent_id) ensure a chapter's course and parent belong to the SAME tenant.
-- This matters because PostgreSQL evaluates foreign-key checks with RLS
-- bypassed; without the provider_id in the key, a tenant who guessed another
-- tenant's course UUID could otherwise attach a chapter to it.
-- ---------------------------------------------------------------------------
CREATE TABLE IF NOT EXISTS chapters (
    id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    provider_id UUID NOT NULL REFERENCES providers(id) ON DELETE CASCADE,
    course_id   UUID NOT NULL,
    parent_id   UUID,
    title       VARCHAR(255) NOT NULL,
    sort_order  INT NOT NULL DEFAULT 0,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (provider_id, id),
    FOREIGN KEY (provider_id, course_id) REFERENCES courses(provider_id, id) ON DELETE CASCADE,
    FOREIGN KEY (provider_id, parent_id) REFERENCES chapters(provider_id, id) ON DELETE CASCADE
);

-- ---------------------------------------------------------------------------
-- 4. Lessons
-- ---------------------------------------------------------------------------
CREATE TABLE IF NOT EXISTS lessons (
    id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    provider_id UUID NOT NULL REFERENCES providers(id) ON DELETE CASCADE,
    chapter_id  UUID NOT NULL,
    title       VARCHAR(255) NOT NULL,
    sort_order  INT NOT NULL DEFAULT 0,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (provider_id, id),
    FOREIGN KEY (provider_id, chapter_id) REFERENCES chapters(provider_id, id) ON DELETE CASCADE
);

-- ---------------------------------------------------------------------------
-- 5. Video metadata — 1:1 with a lesson.
-- subtitle_text is stored as plain text; search_vector is a generated tsvector
-- so full-text search over subtitles can be added later without a backfill.
-- ---------------------------------------------------------------------------
CREATE TABLE IF NOT EXISTS video_metadata (
    id            UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    provider_id   UUID NOT NULL REFERENCES providers(id) ON DELETE CASCADE,
    lesson_id     UUID NOT NULL,
    title         VARCHAR(255) NOT NULL,
    description   TEXT NOT NULL DEFAULT '',
    file_id       VARCHAR(255) NOT NULL,
    subtitle_text TEXT NOT NULL,
    search_vector tsvector GENERATED ALWAYS AS (
        setweight(to_tsvector('english', coalesce(title, '')), 'A') ||
        setweight(to_tsvector('english', coalesce(subtitle_text, '')), 'B')
    ) STORED,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (lesson_id),
    FOREIGN KEY (provider_id, lesson_id) REFERENCES lessons(provider_id, id) ON DELETE CASCADE
);

-- ---------------------------------------------------------------------------
-- Indexes: composite (provider_id, ...) keys keep the RLS predicate an index
-- scan, and the GIN index backs future subtitle search.
-- ---------------------------------------------------------------------------
CREATE INDEX IF NOT EXISTS idx_courses_provider          ON courses(provider_id);
CREATE INDEX IF NOT EXISTS idx_chapters_provider_course  ON chapters(provider_id, course_id);
CREATE INDEX IF NOT EXISTS idx_chapters_parent           ON chapters(parent_id);
CREATE INDEX IF NOT EXISTS idx_lessons_provider_chapter  ON lessons(provider_id, chapter_id);
CREATE INDEX IF NOT EXISTS idx_video_provider_lesson     ON video_metadata(provider_id, lesson_id);
CREATE INDEX IF NOT EXISTS idx_video_search              ON video_metadata USING GIN(search_vector);

-- ---------------------------------------------------------------------------
-- Row Level Security.
-- ENABLE turns policies on; FORCE makes them apply even to the table owner.
-- FORCE is essential here: in a typical dev setup the connecting role also owns
-- the tables, and RLS is bypassed for table owners unless FORCE is set — which
-- would silently disable all isolation.
-- ---------------------------------------------------------------------------
ALTER TABLE courses        ENABLE ROW LEVEL SECURITY;
ALTER TABLE courses        FORCE  ROW LEVEL SECURITY;
ALTER TABLE chapters       ENABLE ROW LEVEL SECURITY;
ALTER TABLE chapters       FORCE  ROW LEVEL SECURITY;
ALTER TABLE lessons        ENABLE ROW LEVEL SECURITY;
ALTER TABLE lessons        FORCE  ROW LEVEL SECURITY;
ALTER TABLE video_metadata ENABLE ROW LEVEL SECURITY;
ALTER TABLE video_metadata FORCE  ROW LEVEL SECURITY;

-- Isolation policies. USING filters reads/updates/deletes to the current
-- tenant; WITH CHECK prevents writing a row stamped with someone else's
-- provider_id. The setting is read with missing_ok = true so an unset context
-- yields NULL → the predicate is false → zero rows (fail closed).
DROP POLICY IF EXISTS courses_tenant_isolation ON courses;
CREATE POLICY courses_tenant_isolation ON courses
    FOR ALL
    USING (provider_id = current_setting('app.current_tenant', true)::uuid)
    WITH CHECK (provider_id = current_setting('app.current_tenant', true)::uuid);

DROP POLICY IF EXISTS chapters_tenant_isolation ON chapters;
CREATE POLICY chapters_tenant_isolation ON chapters
    FOR ALL
    USING (provider_id = current_setting('app.current_tenant', true)::uuid)
    WITH CHECK (provider_id = current_setting('app.current_tenant', true)::uuid);

DROP POLICY IF EXISTS lessons_tenant_isolation ON lessons;
CREATE POLICY lessons_tenant_isolation ON lessons
    FOR ALL
    USING (provider_id = current_setting('app.current_tenant', true)::uuid)
    WITH CHECK (provider_id = current_setting('app.current_tenant', true)::uuid);

DROP POLICY IF EXISTS video_metadata_tenant_isolation ON video_metadata;
CREATE POLICY video_metadata_tenant_isolation ON video_metadata
    FOR ALL
    USING (provider_id = current_setting('app.current_tenant', true)::uuid)
    WITH CHECK (provider_id = current_setting('app.current_tenant', true)::uuid);
