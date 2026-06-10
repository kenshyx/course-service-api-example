-- Runs once, as the postgres superuser, when the database cluster is first
-- initialised (postgres image executes files in /docker-entrypoint-initdb.d).
--
-- It creates the least-privileged role the application connects as. This role
-- is deliberately NOT a superuser and does NOT have BYPASSRLS, so Row Level
-- Security is actually enforced for it — the whole point of the design. It is
-- granted enough privilege to create and own the application tables (which it
-- does via the auto-migration on first startup), and as their owner it remains
-- subject to RLS because the tables are declared FORCE ROW LEVEL SECURITY.

CREATE ROLE app_user WITH LOGIN PASSWORD 'securepassword';

GRANT CONNECT ON DATABASE course_service TO app_user;
GRANT USAGE, CREATE ON SCHEMA public TO app_user;
