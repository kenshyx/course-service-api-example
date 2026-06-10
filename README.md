# Multi-Tenant Online Course Service

> A Go backend where multiple **providers** manage their own
> **courses → chapters (nested) → lessons → video metadata**, with tenant
> isolation enforced in the database by **PostgreSQL Row Level Security (RLS)**.

`Go 1.26` · `OpenAPI 3.0` · `oapi-codegen` (strict server) · `Echo` ·
`PostgreSQL 16` · `pgx/v5`

The API is generated from a single source of truth — [`openapi.yaml`](./openapi.yaml) —
so the spec and the code cannot drift.

---

## ⚡ Quick start

**Prerequisites:** Go 1.26+ and Docker (with Compose).

```bash
make db-up     # 1. start PostgreSQL (also creates the non-superuser app_user)
make seed      # 2. load sample data: 3 tenants with full course hierarchies
make run       # 3. run the API on http://localhost:8080  (auto-applies schema + RLS)
```

Then open the interactive docs: **http://localhost:8080/docs**

That's it. `make seed` prints ready-to-paste `curl` commands and the provider IDs below.

---

## 🎮 Try it

Every request carries the tenant as the `X-Provider-ID` header. The seed creates
three tenants:

| Tenant | `X-Provider-ID` | Catalog |
|---|---|---|
| **Acme Academy** | `11111111-1111-1111-1111-111111111111` | Go Fundamentals · Databases with PostgreSQL |
| **Globex Learning** | `22222222-2222-2222-2222-222222222222` | Introduction to Kubernetes |
| **Tralgo LLC** | `33333333-3333-3333-3333-333333333333` | Trading Fundamentals · Algorithmic Trading with Go |

```bash
A="11111111-1111-1111-1111-111111111111"

# List a provider's courses
curl -s -H "X-Provider-ID: $A" localhost:8080/courses | jq

# Get the nested chapter tree of the first course
CID=$(curl -s -H "X-Provider-ID: $A" localhost:8080/courses | jq -r '.[0].id')
curl -s -H "X-Provider-ID: $A" localhost:8080/courses/$CID/tree | jq

# Tenant isolation in action — another provider gets 404 for that course
B="22222222-2222-2222-2222-222222222222"
curl -s -o /dev/null -w '%{http_code}\n' -H "X-Provider-ID: $B" localhost:8080/courses/$CID

# Create your own course
curl -s -H "X-Provider-ID: $A" -H "Content-Type: application/json" \
  -d '{"title":"Go 101","description":"Intro to Go"}' localhost:8080/courses | jq
```

> ℹ️ Requests with a body must send `Content-Type: application/json`.

---

## 📡 API reference

All resource endpoints require `X-Provider-ID: <uuid>`. Discovery endpoints are open.

| Resource | Endpoints |
|---|---|
| **Discovery** | `GET /healthz` · `GET /openapi.json` · `GET /docs` (Swagger UI) |
| **Courses** | `POST /courses` · `GET /courses` · `GET·PUT·DELETE /courses/{id}` |
| **Chapter tree** | `GET /courses/{id}/tree` — nested hierarchy of a course |
| **Chapters** | `POST /chapters` · `GET·PUT·DELETE /chapters/{id}` |
| **Lessons** | `POST /lessons` · `GET·PUT·DELETE /lessons/{id}` |
| **Video metadata** | `POST /video-metadata` · `GET·PUT·DELETE /video-metadata/{id}` |

**Status codes** — success: `201` create · `200` read/update · `204` delete.
Errors share one shape: `{ "code": "...", "message": "..." }`.

| Code | Meaning | Typical cause |
|---|---|---|
| `400` | Bad request | Body fails spec validation (missing field, `minLength`, wrong type) |
| `401` | Unauthorized | Missing or non-UUID `X-Provider-ID` |
| `404` | Not found | No such row **for this tenant** (another tenant's row is invisible) |
| `409` | Conflict | Second video on a lesson (1:1 unique constraint) |
| `422` | Unprocessable | References a resource that doesn't exist for this tenant |
| `500` | Internal | Unexpected server/database error (logged, never leaks detail) |

---

## 🏗️ Architecture

### Tech stack & rationale

| Concern | Choice | Why |
|---|---|---|
| Language | **Go 1.26** | Required by the brief. |
| API contract | **OpenAPI 3.0** | Declarative, language-agnostic; drives codegen and is served for tooling. |
| Codegen | **`oapi-codegen`** — models + echo-server + **strict-server** + embedded spec | Type-safe handlers (parsed request in, typed response out) generated from the spec. |
| Router | **`labstack/echo`** | Ergonomic `net/http` router; codegen registers operations onto it. |
| Validation | **`oapi-codegen/echo-middleware`** | Validates each request against the embedded spec → `400` before any handler runs. |
| Database | **PostgreSQL 16** | RLS is the cornerstone; PostgreSQL's RLS is mature. |
| Driver | **`jackc/pgx/v5` + `pgxpool`** | First-class `context` and explicit transactions (needed to scope the tenant per transaction). |
| Migrations | **Embedded SQL** (`//go:embed`), idempotent on startup | Self-contained binary; no extra migration tool. |
| Logging | **`log/slog`** + **`samber/slog-echo`** | One structured (JSON) logger; slog-echo emits a per-request access log (method, path, status, latency, request id) with client errors at WARN and server errors at ERROR. |

### Request lifecycle

![Request lifecycle: auth, validation, then an RLS-scoped transaction](docs/diagrams/request-lifecycle.svg)

<details>
<summary>Mermaid source</summary>

```mermaid
sequenceDiagram
    autonumber
    participant C as Client
    participant E as Echo + middleware
    participant H as Strict handler
    participant S as Store
    participant DB as PostgreSQL RLS

    C->>E: HTTP request + X-Provider-ID
    E->>E: providerAuth — validate UUID into ctx
    Note right of E: 401 if missing / invalid
    E->>E: OpenAPI validator — body vs spec
    Note right of E: 400 if invalid
    E->>H: typed request object
    H->>S: domain struct
    S->>DB: BEGIN then set_config app.current_tenant (transaction-local)
    DB-->>S: RLS-filtered rows only
    S-->>H: domain result or sentinel error
    H-->>C: typed JSON response (2xx / 4xx)
```

</details>

Auth runs **before** validation, so an unauthenticated request gets `401`
without leaking which fields would have failed. Transport-level errors (auth,
validation, routing) are rendered through one Echo error handler into the same
`Error` shape the strict responders use.

### Layering & code ownership

The spec generates the transport; everything below the strict interface is
hand-written and owns the database/tenant logic.

![Layering: spec generates transport; hand-written layers own DB and tenancy](docs/diagrams/architecture.svg)

<details>
<summary>Mermaid source</summary>

```mermaid
flowchart TD
    spec["openapi.yaml"] -->|make generate| gen["api.gen.go"]
    gen -. implements .-> srv["server.go"]
    subgraph T["internal/api — transport"]
        gen
        srv
        conv["convert.go — models ↔ domain"]
        rtr["router.go — Echo, auth, validation"]
    end
    srv --> store["internal/store — RLS-scoped pgx repo"]
    store --> db[("PostgreSQL")]
    srv -. uses .-> domain["internal/domain — entities, errors, tree"]
    store -. uses .-> domain
    store -. uses .-> tenant["internal/tenant — provider id in ctx"]

    classDef src fill:#fde68a,stroke:#b45309,color:#000
    classDef genc fill:#e5e7eb,stroke:#6b7280,color:#000
    classDef hand fill:#bfdbfe,stroke:#1d4ed8,color:#000
    classDef dbc fill:#bbf7d0,stroke:#15803d,color:#000
    class spec src
    class gen genc
    class srv,conv,rtr,store,domain,tenant hand
    class db dbc
```

</details>

| Layer | Files | Generated? | Responsibility |
|---|---|---|---|
| Transport | `internal/api/api.gen.go` | ✅ yes | Models, routing, strict interface, request/response objects, embedded spec |
| Transport seam | `internal/api/{server,convert,router}.go` | ✍️ hand | Implement the interface, map models ↔ domain, wire Echo + middleware |
| Domain | `internal/domain/` | ✍️ hand | Entities, sentinel errors, pure tree-building (no I/O) |
| Store | `internal/store/` | ✍️ hand | pgx repository — every op in an RLS-scoped transaction |
| Tenant | `internal/tenant/` | ✍️ hand | Carries the provider id through `context.Context` |
| Entrypoints | `cmd/server`, `cmd/seed` | ✍️ hand | Server bootstrap; sample-data loader |

> `internal/api/api.gen.go` is **generated — never edit it by hand.** Change
> [`openapi.yaml`](./openapi.yaml) and run `make generate`; the hand-written
> files in `internal/api/` are preserved.

---

## 🗄️ Data model

![Data model: providers own courses, chapters nest, video_metadata is 1:1 with a lesson](docs/diagrams/data-model.svg)

<details>
<summary>Mermaid source</summary>

```mermaid
erDiagram
    providers   ||--o{ courses        : owns
    courses     ||--o{ chapters       : contains
    chapters    ||--o{ chapters       : "nests via parent_id"
    chapters    ||--o{ lessons        : contains
    lessons     ||--|| video_metadata : has

    providers {
        uuid id PK
        text name
    }
    courses {
        uuid id PK
        uuid provider_id FK
        text title
    }
    chapters {
        uuid id PK
        uuid provider_id FK
        uuid course_id FK
        uuid parent_id FK "nullable, top-level"
        int  sort_order
    }
    lessons {
        uuid id PK
        uuid provider_id FK
        uuid chapter_id FK
    }
    video_metadata {
        uuid id PK
        uuid provider_id FK
        uuid lesson_id FK "unique, 1:1"
        text subtitle_text
        tsvector search_vector "generated"
    }
```

</details>

- **`provider_id`** is a non-nullable column on every tenant-scoped table — no
  joins needed to resolve ownership.
- **Nested chapters** use a self-referential `parent_id` adjacency list; the tree
  is read with a recursive CTE and assembled by `domain.BuildChapterTree`.
- **Video metadata** is 1:1 with a lesson. `subtitle_text` is plain text, but the
  table also has a `search_vector tsvector GENERATED ALWAYS … STORED` + GIN
  index, so full-text subtitle search can be enabled later **without a migration**.

---

## 🔒 Multi-tenancy & RLS

Tenant isolation is a property of the **database engine**, not of remembering to
add `WHERE provider_id = ?` to every query. RLS **fails closed**: if the tenant
context isn't set, policies evaluate false and queries return zero rows.

```sql
CREATE POLICY courses_tenant_isolation ON courses
  FOR ALL
  USING      (provider_id = current_setting('app.current_tenant', true)::uuid)
  WITH CHECK (provider_id = current_setting('app.current_tenant', true)::uuid);
```

Five mechanisms work together — each closes a specific hole:

| Guardrail | What it guarantees | Guarded by |
|---|---|---|
| App connects as **non-superuser `app_user`** (no `BYPASSRLS`) | RLS actually applies — superusers ignore it entirely | `deploy/initdb` · `TestTenantIsolation` |
| **`FORCE ROW LEVEL SECURITY`** | Policies apply even to the table **owner** | `001_init.sql` |
| **Transaction-local** `set_config(..., true)` | Tenant can't leak across pooled connections | `Store.inTx` |
| **`USING` + `WITH CHECK`** policies | Reads/writes are scoped to the current tenant | `001_init.sql` |
| **Composite FKs** `(provider_id, parent_id)` | Can't reference another tenant's rows — FK checks bypass RLS | `001_init.sql` · `TestCrossTenantReferenceBlocked` |

The two subtle ones are worth calling out:

- **Non-superuser is mandatory.** Superusers and `BYPASSRLS` roles ignore RLS
  *regardless* of `FORCE`. Connecting as the default `postgres` superuser — easy
  to do by accident — silently disables all isolation. `TestTenantIsolation` is
  the regression guard.
- **Composite foreign keys are defense in depth.** PostgreSQL runs FK checks
  with RLS bypassed, so children reference parents on `(provider_id, parent_id)`
  (backed by `UNIQUE (provider_id, id)` on parents). With the `WITH CHECK`
  pinning a new row's `provider_id` to the caller, a tenant can't graft content
  onto another tenant's course even if it knows the UUID.

---

## ✅ Testing

```bash
make test-unit          # pure unit tests — no database needed
make test-integration   # database-backed (needs `make db-up`)
make test               # everything (integration tests skip without a DB)
```

| Test | Kind | Asserts |
|---|---|---|
| `domain.TestBuildChapterTree` / `…Empty` | unit | Flat rows assemble into the correct nested tree |
| `store.TestTenantIsolation` | integration | Provider B can't read/update/delete Provider A's course |
| `store.TestCrossTenantReferenceBlocked` | integration | Provider B can't attach a chapter to Provider A's course |
| `store.TestChapterTree` | integration | Recursive CTE + tree assembly end to end |

---

## ⚙️ Configuration & commands

| Env var | Default | Purpose |
|---|---|---|
| `ADDR` | `:8080` | Server listen address |
| `DATABASE_URL` | `postgres://app_user:securepassword@localhost:5432/course_service?sslmode=disable` | Connects as the **non-superuser** role |
| `AUTO_MIGRATE` | `true` | Apply schema + RLS on startup |

| Command | Does |
|---|---|
| `make db-up` / `make db-down` | Start / tear down the PostgreSQL container |
| `make seed` | Load sample data (idempotent — re-running resets it) |
| `make run` | Run the API server |
| `make generate` | Regenerate `internal/api/api.gen.go` from `openapi.yaml` |
| `make test` · `make test-unit` · `make test-integration` | Run tests |
| `make fmt` · `make vet` | Format · vet |
| `make tools` | Install the `oapi-codegen` CLI |

**Adding or changing an endpoint:** edit `openapi.yaml` → `make generate` →
implement the new method on `*Server` in `internal/api/server.go` (it won't
compile until every operation is implemented).

---

## 📝 Assumptions & scope

**Assumptions / simplifications**

- **Provider identity = trusted `X-Provider-ID` header**, validated as a UUID.
  Real authentication is out of scope; in production this id would come from a
  verified principal (JWT/mTLS/gateway). It's modeled as an `apiKey` security
  scheme, so swapping the source is a one-middleware change.
- **Providers are seeded out of band** (no provider CRUD) — onboarding/billing is
  outside the content-management focus.
- The app role **owns** the tables (it runs the auto-migration); `FORCE RLS`
  keeps it subject to policies. In production, migrations would run as a separate
  role and the runtime role would hold only DML privileges.
- `sort_order` is a plain integer; order collision/rebalancing isn't handled.

**Out of scope** : video upload/transcoding/streaming, an  auth/login system,
user management, full-text search **execution** (the schema
is prepared for it), a frontend, background jobs, and deployment/infra.
