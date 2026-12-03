# WBS 5 — Product and Category Vertical Slice

## User workflows

- Sign in or register from the web app.
- Browse active products and categories.
- Search product name/SKU prefixes, filter by category, and page through results.
- Admins and managers create, edit, and archive products.
- Admins create, edit, and archive categories.
- Archival preserves historical rows; a category with active products or active child categories cannot be archived.

## Request flow

1. The browser sends a request to the Go API with an in-memory bearer access token. Requests that need refresh carry the HttpOnly refresh cookie and double-submit CSRF header.
2. Exact-origin CORS is checked for cross-origin browser calls. Preflight only allows configured methods and the small required header set.
3. Authentication middleware verifies the JWT signature/claims and checks the session family and active account against PostgreSQL.
4. Permission middleware checks the permission key from the normalized `user_roles` → `role_permissions` relationship.
5. The catalog service validates the request and the repository uses parameterized SQL. Sort identifiers come from a fixed allowlist.
6. Mutations insert/update the domain row and its audit event in one transaction; uniqueness and foreign-key constraints remain authoritative under races.
7. The UI renders loading, empty, error, permission-denied, and confirmation states for phone and desktop widths.

## API contract

| Method | Endpoint | Permission | Notes |
|---|---|---|---|
| GET | `/api/v1/categories` | `catalog.category.read` | Active categories only |
| POST | `/api/v1/categories` | `catalog.category.manage` | Optional parent category |
| PUT | `/api/v1/categories/{id}` | `catalog.category.manage` | Replaces editable fields |
| POST | `/api/v1/categories/{id}/archive` | `catalog.category.manage` | Blocked while active products/children exist |
| GET | `/api/v1/products` | `catalog.product.read` | Prefix search, category filter, bounded pagination and allowlisted sorting |
| GET | `/api/v1/products/{id}` | `catalog.product.read` | Organization-scoped; archived items return 404 |
| POST | `/api/v1/products` | `catalog.product.create` | Creates current user as creator |
| PUT | `/api/v1/products/{id}` | `catalog.product.update` | Replaces editable fields |
| POST | `/api/v1/products/{id}/archive` | `catalog.product.archive` | Archive instead of destructive delete |

Money crosses the API as a decimal string (for example `"1250.50"`) so JavaScript floating-point conversion cannot alter stored values. PostgreSQL stores it as `NUMERIC(12,2)`.

## Data integrity and performance

- Products reference categories; organization-composite foreign keys prevent cross-organization references.
- SKU and category name uniqueness are case-insensitive and enforced by PostgreSQL unique indexes, so concurrent create/update requests cannot both claim the same value.
- Product creation/update locks and checks the selected category's active state.
- Category tree writes use a transaction-scoped organization lock; recursive cycle detection blocks a parent change that would make a cycle.
- Category archive locks the category and blocks while active products or child categories still reference it.
- Product/category mutations and audit inserts share one transaction; failed audit writes roll back the business change.
- List size is capped at 100; page and sort values are validated. Product prefix lookup has partial `text_pattern_ops` indexes for active rows.
- Search escapes `%`, `_`, and backslash in parameter values; the list query uses only known SQL sort expressions, never request-supplied SQL fragments.

## Frontend behavior

- App Router page is a Client Component because login/session restoration, cookie reads for the CSRF double-submit token, and interactive catalog forms require browser state. Access tokens remain in module memory and are never written to localStorage.
- A single in-flight refresh promise coalesces simultaneous 401 recovery attempts.
- Catalog writes use a side sheet on desktop and bottom sheet on narrow screens. Focus is sent into the editor, Tab is kept inside it, Escape closes it, and focus returns to the opener.
- Product/category permissions are reflected in available actions for usability; every operation is still protected by API middleware.
- Inventory and reports are visibly deferred and have no fake active controls in this phase.

## Learning terms

- **Vertical slice:** one user workflow implemented through UI, HTTP, service, SQL, schema, and authorization rather than completing one technical layer in isolation.
- **Parameterization:** values are sent separately from SQL syntax, preventing user input from becoming executable SQL.
- **Allowlist:** only explicitly supported sort columns/directions are accepted.
- **Idempotent lifecycle action:** archive is an explicit state transition that retains historical references.
- **Race condition:** two requests may pass application checks simultaneously; database uniqueness and row/advisory locks serialize or reject conflicting writes.
- **Exact decimal:** `NUMERIC` and decimal strings preserve money values without binary floating-point rounding.
- **CORS:** browser policy allowing only the configured frontend origin to call the API with credentials; it does not replace authentication or authorization.
- **Focus management:** keyboard users keep context while opening and closing an editor dialog.
