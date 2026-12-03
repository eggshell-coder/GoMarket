# GoMarket API

The Go API owns authentication, authorization, validation, and inventory business rules. It is a Go module; `example.com/gomarket/api` is a local module path placeholder and should be changed if the repository gets a canonical remote URL.

## Configuration

The API reads process environment variables; it does not load `.env` files itself. For local work, copy the root `.env.example` and set values into your shell or use a local environment loader. Never commit real credentials.

Required values:

| Variable | Purpose |
|---|---|
| `DATABASE_URL` | PostgreSQL connection string with a least-privilege application role. |
| `AUTH_ACCESS_TOKEN_SECRET` | Random secret of at least 32 bytes for signing short-lived access tokens. |
| `APP_ORIGIN` | Exact browser origin, including scheme and port, such as `http://localhost:3000`. |

Optional values:

| Variable | Default | Purpose |
|---|---:|---|
| `HTTP_ADDR` | `:8080` | Listen address. |
| `DB_MAX_CONNECTIONS` | `10` | pgx connection pool maximum; accepted range 1–100. |
| `AUTH_ORGANIZATION_ID` | `1` | Initial organization context for public registration/login. |
| `AUTH_COOKIE_SECURE` | `true` | Set false only for local HTTP development; production must use HTTPS. |

The SQL schema and demo organization must be created before the API can authenticate users. For local PowerShell development, start PostgreSQL and run the version-tracked migration command from the API directory:

```powershell
cd ..
docker compose up -d postgres
cd api
$env:MIGRATIONS_DATABASE_URL = "postgres://gomarket_dev:gomarket_local_only@localhost:5432/gomarket_dev?sslmode=disable"
go run ./cmd/migrate
```

### PostgreSQL integration regression check

`go test ./...` runs the unit suite and skips database integration checks by default. To opt in, point the following variables at a **disposable, migrated test database** that contains an active administrator, warehouse, product, and supplier in the selected organization:

```powershell
$env:GOMARKET_TEST_DATABASE_URL = "postgres://gomarket_app:...@localhost:5432/gomarket_test?sslmode=disable"
$env:GOMARKET_TEST_ORGANIZATION_ID = "1"
go test ./internal/inventory -run '^TestPostgresConcurrentAdjustmentsDoNotOverdraw$' -count=1 -v
```

The check verifies receipt idempotency, payload mismatch rejection, concurrent negative adjustments, the nonnegative balance invariant, and atomic persistence of operation headers, movements, and audit events. It writes one unique receipt and the successful adjustment to the append-only ledger; failed concurrent operations roll back. Use a disposable database because the ledger rows are intentionally not deleted.

The migration runner records applied versions and is a separate command; the API does not migrate at startup. Set `MIGRATIONS_DATABASE_URL` to a schema-owner/migration account in production. Do not use the long-running API runtime role for DDL. For local development only, seed the demo organization and warehouse from the repository root:

```powershell
cd ..
Get-Content -Raw db/seeds/local.sql | docker compose exec -T postgres psql -U gomarket_dev -d gomarket_dev
```

The local seed creates organization `GoMarket Demo` and warehouse `MAIN`; `AUTH_ORGANIZATION_ID` must point at that organization's generated ID (normally `1` in a new database).

To create the first administrator, run `go run ./cmd/bootstrap-admin` once with `BOOTSTRAP_DATABASE_URL`, `AUTH_ORGANIZATION_ID`, `BOOTSTRAP_ADMIN_EMAIL`, and `BOOTSTRAP_ADMIN_PASSWORD` set in the process environment. The command uses a per-organization advisory lock and refuses to run after an admin already exists. Use a separate privileged bootstrap connection in production; do not give that credential to the long-running API.

## Implemented authentication routes

- `POST /api/v1/auth/register`: creates an account with the `normal_user` role only and records the registration event in the audit ledger in the same transaction. Passwords must be 12–128 bytes. Request JSON is limited to 16 KiB and rejects unknown fields.
- `POST /api/v1/auth/login`: generic invalid-credential response, Argon2id password verification, short-lived JWT access token, rotating refresh session, and CSRF cookie/token.
- `POST /api/v1/auth/refresh`: requires exact configured Origin, refresh cookie, and matching CSRF header/cookie; rotates the refresh token. Reuse of an old rotated token revokes that token family.
- `POST /api/v1/auth/logout`: requires Origin and CSRF verification; revokes the refresh-token family and clears cookies.
- `GET /api/v1/users/me`: bearer authentication, active session/account check, and `profile.read_own` permission check.
- Product/category routes under `/api/v1/products` and `/api/v1/categories` apply the matching catalog permissions on the server. Product query `q` is a case-insensitive name or SKU prefix; sort columns are allowlisted, page size is capped at 100, and prices travel as exact decimal strings.

Refresh tokens are random opaque credentials; only SHA-256 hashes are stored in PostgreSQL. Access tokens last 15 minutes; refresh sessions last 30 days. Access-token validation checks session-family revocation in PostgreSQL on each protected request so logout/deactivation takes effect immediately.

Browser refresh tokens are `HttpOnly`, `Secure` in production, `SameSite=Strict`, and path-limited to auth routes. The CSRF token uses the double-submit-cookie pattern and must be sent in `X-CSRF-Token`. Keep the access token in short-lived in-memory frontend state; do not put tokens in localStorage or logs.

Successful login, refresh, logout, and refresh-token replay detection produce audit events without logging passwords, refresh-token values, or access tokens. Refresh rotation and its audit event share one transaction.

Login and registration currently use an in-process per-IP fixed-window throttle of 10 requests per minute. Behind a reverse proxy, configure the proxy to preserve the client address safely; the API deliberately does not trust arbitrary `X-Forwarded-For` headers. For multiple API replicas, replace this limiter with a shared rate-limit store or enforce limits at a trusted ingress.

Refresh is strict: if a refresh succeeds on the server but the response is lost and the client retries the old token, reuse detection revokes the session family and the user must sign in again. The browser client should serialize refresh attempts and avoid automatic retry of a refresh request whose outcome is unknown.

## Learning concepts in WBS 4

- **Authentication:** proving which user is acting.
- **Authorization:** deciding whether that user may perform an operation.
- **RBAC:** roles grant named permissions; users receive roles through a join table.
- **Resource scope:** warehouse assignments further limit where inventory permissions apply (inventory endpoints are introduced later).
- **Password hashing:** Argon2id is intentionally expensive and salted; it is not encryption and cannot be reversed.
- **Access/refresh session split:** short-lived signed access credentials limit exposure; opaque rotating refresh credentials establish a new session.
- **Token rotation and replay detection:** each refresh consumes the old token; replay revokes its session family.
- **CSRF defense:** origin validation, SameSite cookies, and a double-submit token protect cookie-authenticated refresh/logout actions.
- **Least privilege:** registration cannot set a role; server-side permission middleware protects even handcrafted API calls.
- **Rate limiting:** bound repeated login/registration attempts; local in-memory limiting is process-local and not a multi-replica solution.

## WBS 5: catalog concepts

- **Vertical slice:** UI, HTTP route, permission, service validation, SQL, constraints, audit write, and error state are implemented for one coherent product/category workflow.
- **3NF:** product, category, and organization currency facts remain in their owning tables; the API joins related facts for display rather than copying their names into product rows.
- **Exact decimal:** prices are validated as decimal strings and persisted as PostgreSQL `NUMERIC`, avoiding IEEE-754 money rounding.
- **Race-safe uniqueness:** application validation improves errors, but unique indexes decide conflicts under concurrent writes.
- **Parameterized search:** search text is a bind parameter; wildcard metacharacters are escaped. Sort expressions come from an allowlist because SQL identifiers cannot be safely bound as values.
- **Hierarchy integrity:** category re-parenting is serialized per organization, recursive cycle detection rejects loops, and archival respects active descendants/products.
- **Audit atomicity:** product/category mutation and audit insert share one database transaction.
- **CORS:** exact-origin browser cross-origin access and credentialed preflight are configured separately from identity and permission checks.
- **Migration tracking:** schema changes run as a separate deployment operation and record versions; API startup never races DDL across replicas.

## WBS 6: inventory and provenance

The inventory API routes, transaction flow, edge cases, reconciliation query, and learning vocabulary are documented in [`docs/inventory-workflows.md`](../docs/inventory-workflows.md). The read-only balance-versus-ledger query is [`docs/inventory-reconciliation.sql`](../docs/inventory-reconciliation.sql).

- `POST /api/v1/inventory/receipts` requires `inventory.receive`, an authorized active warehouse, an active product and supplier, and an `Idempotency-Key` header. It creates one supplier-provenance lot and one positive movement.
- `POST /api/v1/inventory/adjustments` requires `inventory.adjust`, an authorized warehouse, an existing lot, a signed non-zero quantity delta, a reason, and an idempotency key.
- `GET /api/v1/inventory/balances` and `/api/v1/inventory/movements` require `inventory.read` plus warehouse scope. Administrators have organization-wide warehouse access; other users need explicit grants.
- `GET /api/v1/warehouses` requires `inventory.read` and returns only active warehouses available to the caller, so the client never has to guess or expose warehouse IDs.
- `GET /api/v1/audit-events` requires `audit.read` and uses descending event IDs with an optional `before_id` cursor. Audit detail JSON contains business context only; never put credentials or session tokens in details.
- Audit history also supports exact `action`, `entity_type`, and `actor_user_id` filters. Migration `000004_admin_audit_indexes` adds organization-leading filter indexes aligned to descending event-ID pagination.
- Administrator account management is under `/api/v1/admin`: list users with a bounded page and case-insensitive email-prefix search, list system roles, create an account with initial role and optional manager warehouse grants, replace an account's roles/scopes atomically, and activate/disable accounts. Routes require `users.manage`, `roles.assign`, and/or `warehouse_scopes.manage`; these permissions are checked server-side on every request.
- Account and access changes write audit rows in the same transaction. Manager grants must reference active warehouses in the actor's organization. The API prevents removing or disabling the final active administrator and prevents an administrator from locking themself out. Status changes revoke refresh sessions; reactivation does not restore old sessions. Role and scope data stays normalized in role assignments and warehouse-scope tables, while the audit event records the before/after access snapshot for investigation.
- `GET /api/v1/suppliers` requires `inventory.receive`; `POST /api/v1/suppliers` requires `suppliers.manage` (administrator role).
- Identical retries return the original operation IDs. Reusing an idempotency key for a different payload returns 409. The operation header, ledger movement, balance trigger update, and audit event commit in one transaction.
- The database trigger is the final negative-stock guard. PostgreSQL's row conflict handling serializes concurrent writes to the same organization/warehouse/lot balance, and a conditional update rejects a result below zero.
- Quantities are decimal strings with at most three fractional digits. This avoids binary floating-point conversion and matches `NUMERIC(14,3)` in PostgreSQL.
