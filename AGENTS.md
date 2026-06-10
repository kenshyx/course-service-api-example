# AGENTS.md

Operating guide for AI agents working in this repo. Keep changes consistent
with the conventions below. The [README](./README.md) has the full architecture
narrative; this file is the short, do/don't version.

## What this is

A multi-tenant online course service in **Go 1.26**. Providers (tenants) own
courses → chapters (nested) → lessons → video metadata. Tenant isolation is
enforced by **PostgreSQL Row Level Security (RLS)**. The HTTP API is **generated
from an OpenAPI 3.0 spec with `oapi-codegen`** (strict server) and served on
**Echo**.

## Commands

```bash
make db-up            # start PostgreSQL (creates the non-superuser app_user)
make seed             # load sample data: 3 tenants (idempotent)
make run              # run the API on :8080 (auto-migrates on startup)
make generate         # regenerate internal/api/api.gen.go from openapi.yaml
make test             # full suite (integration tests skip without a DB)
make test-unit        # tests that need no database
make fmt vet          # format + vet
make tools            # install the oapi-codegen CLI
```

Always run `gofmt`/`make fmt` and `make test` before considering a change done.
The default `DATABASE_URL` points at the Compose database as `app_user`.

## Layout

```
openapi.yaml              source of truth for the HTTP API (OpenAPI 3.0)
oapi-codegen.yaml         codegen config
internal/api/api.gen.go   GENERATED — do not edit by hand
internal/api/server.go    implements the generated StrictServerInterface
internal/api/convert.go   domain <-> generated-model mapping, error classification
internal/api/router.go    Echo router: middleware, auth, validation, /docs
internal/domain/          entities, sentinel errors, pure tree-building (no I/O)
internal/store/           pgx repository; every op runs in an RLS-scoped tx
internal/store/migrations/ embedded schema + indexes + RLS policies
internal/tenant/          provider id carried through context.Context
deploy/initdb/            creates the non-superuser app_user
cmd/server/               main entrypoint
cmd/seed/                 sample-data loader
```

Layering is strict: `api → store → database`. `domain` depends on nothing;
`tenant` is a tiny context helper. The store returns domain sentinel errors;
only `internal/api` knows about HTTP.

## The spec is the source of truth

To add or change an endpoint:

1. Edit **`openapi.yaml`**.
2. Run **`make generate`** (this also validates the spec and fails on errors).
3. Implement/adjust the method on `*Server` in `internal/api/server.go` — the
   generated `StrictServerInterface` will not compile until every operation is
   implemented (there is a `var _ StrictServerInterface = (*Server)(nil)` guard).
4. Add request/response conversions in `internal/api/convert.go` if new models
   were introduced.

Do **not** hand-edit `internal/api/api.gen.go`; it is overwritten by
`make generate`. The other files in `internal/api/` are hand-written and are
preserved across regeneration.

Use **`GetSpec()`**, never the deprecated `GetSwagger()` wrapper.

## RLS invariants — do not break these

Tenant isolation lives in the database. If you touch the store, the schema, or
the connection setup, preserve all of the following:

- The app connects as **`app_user`, a non-superuser without `BYPASSRLS`**.
  Superusers/`BYPASSRLS` roles ignore RLS entirely, which silently disables all
  isolation. Never change the runtime connection to a superuser.
- Tables are `ENABLE` **and** `FORCE ROW LEVEL SECURITY` (FORCE so the table
  owner is also subject to policies).
- Every tenant-scoped query goes through `Store.inTx`, which binds the tenant
  with `SELECT set_config('app.current_tenant', $1, true)` — the `true` makes it
  **transaction-local** so it cannot leak across pooled connections. Do not add
  store methods that query tenant tables outside `inTx`.
- The provider id comes from the request context via `tenant.ProviderID(ctx)`;
  a missing provider must fail closed (return `ErrNotFound`, never run unscoped).
- Child tables use **composite foreign keys** `(provider_id, parent_id)` so a
  tenant cannot reference another tenant's rows (FK checks bypass RLS). Keep the
  `UNIQUE (provider_id, id)` on parent tables that backs them.
- `internal/store/integration_test.go` guards these. Run it (needs a DB) after
  any change here.

Migrations (`001_init.sql`) are idempotent and auto-applied on startup; keep new
DDL idempotent (`IF NOT EXISTS`, `DROP POLICY IF EXISTS` before `CREATE POLICY`).

## Conventions

- **Errors:** the store returns sentinel errors from `internal/domain`
  (`ErrNotFound`, `ErrConflict`, `ErrInvalidReference`). Map PostgreSQL codes in
  `store.translateError` (`23505` unique → conflict, `23503` FK → invalid
  reference). The API layer maps sentinels to status codes (404/409/422) and
  never leaks driver detail; unknown errors are logged and become 500.
- **Auth:** the tenant is the `X-Provider-ID` header (an `apiKey` security
  scheme), validated as a UUID in `providerAuth` middleware. Real authentication
  is intentionally out of scope; keep the seam in that one middleware.
- **Validation:** request validation is spec-driven via the Echo OpenAPI
  validator middleware — express constraints (`required`, `minLength`, types) in
  `openapi.yaml`, not in handlers.
- **IDs** are UUID strings; **timestamps** are `time.Time`/`date-time`.
- **Logging:** one `*slog.Logger` (JSON) created in `cmd/server`, threaded into
  `api.NewRouter` and set as the slog default. HTTP access logs come from the
  `samber/slog-echo` middleware (don't add a second request logger); app-level
  events and the underlying cause of a 500 use `slog` directly.
- Follow the surrounding style: small focused files, table-driven tests, doc
  comments on exported identifiers.

## Out of scope (do not implement unless asked)

Video upload/transcoding/streaming, an auth/login system, user management,
full-text search execution (the schema is prepared for it via a `tsvector`
column + GIN index), a frontend, background jobs, deployment/infra.
