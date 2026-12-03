# GoMarket — V1 Requirements and Domain Glossary

Status: Initial baseline for implementation; revisit decisions when product needs change.

## 1. V1 objective

GoMarket v1 is a mobile-accessible web application for managing products and stock across multiple warehouses belonging to one organization. The web app is the primary interface. A Go REST API owns authorization and business rules; PostgreSQL is the system of record.

The core demo flow is: a manager signs in on a phone, receives stock into a warehouse against a supplier lot, sees the new balance, makes a reasoned adjustment, and traces the stock's recorded history. An administrator can manage staff roles and warehouse scope and review audit events.

## 2. Actors and workflows

### Administrator

1. Sign in and view operational overview.
2. Create or deactivate a staff account.
3. Assign approved roles and warehouse scopes.
4. Review audit events and basic inventory reports.

### Manager

1. Sign in and see only warehouses assigned to them.
2. Search and inspect active products and their warehouse balances.
3. Create or edit products and categories within authorized scope.
4. Receive stock: choose supplier and warehouse, enter product, quantity, supplier lot reference, and optional expiry; submit once and receive a traceable receipt.
5. Adjust stock with a required reason; the system records actor, time, lot, warehouse, and quantity delta.
6. Inspect the movement history for a product or lot.

### Normal user

1. Register or sign in.
2. Browse and search active products and categories.
3. View permitted catalog information and manage their own profile.
4. Cannot mutate products, categories, users, roles, warehouse scope, or stock.

## 3. Initial business rules

- V1 has one organization and multiple warehouses. Use an organization boundary in the domain model so the decision can evolve without mixing data, but do not build tenant administration or billing.
- A product has an organization-unique SKU, a non-empty name, a category, and an explicit active/archived lifecycle. Historical references prevent destructive deletion.
- Price uses one configured organization currency in v1. Persist a currency code with the price or organization configuration before supporting multiple currencies; do not silently interpret floating-point input as money.
- Stock is tracked per product, warehouse, and lot. A receipt creates a lot with supplier provenance. Lot expiry is optional.
- Every receipt and manual adjustment in v1 is an inventory movement. A movement cannot be edited or deleted through normal application workflows; corrections use compensating movements. Transfers and depletion workflows are later additions and must introduce explicit source/destination or depletion semantics rather than overloading a generic adjustment.
- Manual adjustment requires a non-zero quantity delta and a non-empty reason. Stock cannot become negative.
- Retried inventory write requests must not apply twice; the client supplies an idempotency key and the server stores its result.
- Manager access is limited to assigned warehouses. Product catalog write access follows the manager's organization and explicit permissions; stock writes additionally require warehouse scope.
- Category archive is blocked while active products use it, until those products are reassigned or archived.
- Audit events are append-only and recorded in the same database transaction as the business mutation. Secrets and password material are never recorded.
- A public registration request always creates the normal-user role. Only an authorized administrative workflow can grant higher roles.
- The API is authoritative. UI visibility and client-side validation improve usability but never replace API authorization or validation.

## 4. V1 feature boundary

### Included

- Authentication and own-profile management.
- Admin, Manager, and Normal User permissions.
- Warehouse scope assignment for managers.
- Product/category management and catalog search.
- Supplier records and basic stock receiving.
- Lot-level inventory provenance and movement history.
- Reasoned stock adjustments, audit trail, and basic overview/reporting.
- Responsive accessible web interface.

### Deferred

- Orders, checkout, payments, shipping, and customer storefront purchasing.
- Purchase order approvals, accounting, tax, and multiple currencies.
- Offline inventory writes, complex synchronization, serial-number tracking, barcode hardware integration.
- Multi-organization self-service SaaS, microservices, Kubernetes, event streaming, and direct database CLI access.

## 5. Acceptance criteria

1. A new local environment can be built from documented setup steps and database migrations.
2. A manager can use a narrow mobile viewport to sign in, search products, receive stock into a warehouse lot, view the balance and lot history, and make a reasoned adjustment.
3. A normal user cannot mutate catalog or inventory through direct API requests, even if they bypass the web interface.
4. A manager cannot adjust stock in an unassigned warehouse.
5. Two concurrent adjustments cannot create negative stock or silently lose a movement.
6. Replaying an inventory request with the same idempotency key does not duplicate the change.
7. The mutation, movement, audit event, and idempotency result either all commit or all roll back.
8. Lot history identifies supplier/source receipt and subsequent movements without copying mutable supplier or product descriptions into every movement.
9. Archived records remain available where required for historical references.
10. Every critical workflow has loading, empty, validation-error, permission-denied, unavailable, and retry UI states.
11. Keyboard focus, form labels, semantic controls, contrast, and usable touch targets are supported on mobile and desktop.
12. Backup and restore steps are documented and restore is exercised before calling the release production-ready.

## 6. Domain glossary

| Term | Meaning in GoMarket |
|---|---|
| Organization | Business boundary that owns users, catalog, suppliers, and warehouses in v1. |
| Warehouse | Physical or logical location where stock is held. |
| Product | Catalog identity, such as a particular model/SKU; it is not a unit of stock. |
| Lot | Group of units received together and tracked with supplier/source information, optionally expiry. |
| Inventory movement | Immutable record of stock entering, leaving, or changing location, with quantity delta and reason. |
| Inventory balance | Current quantity for product/warehouse/lot; a derived value or transactionally maintained projection, not an unexplained editable field. |
| Provenance | Trace of where stock came from and which recorded movements affected it. |
| Audit event | Record of who performed a meaningful system action, what entity it affected, when, and under which request. |
| Role | Named bundle of permissions assigned to a user. |
| Permission | Named operation the system may authorize, such as `inventory.adjust`. |
| Scope | Resource boundary restricting where an otherwise-permitted operation applies, such as assigned warehouses. |
| Idempotency key | Client-provided operation identifier that lets a retry return the original result without applying the mutation again. |
| 3NF | Relational design rule that avoids storing facts redundantly when they depend on something other than the key; it reduces update anomalies but does not replace business constraints or transaction design. |

## 7. Decisions and remaining confirmations

- Final browser session deployment topology (same-origin reverse proxy vs. separate origins) and corresponding cookie/CORS/CSRF setup.
- Confirm with the business owner that BDT is the correct currency before production use.
- Current application policy: users with catalog permission see organization-wide catalog; stock reads and writes require warehouse scope.
- Current inventory policy: every stocked product is lot-tracked; expiry and receipt external reference are optional.
- Transfers and depletion are deferred. When needed, model them as explicit operations with paired/source-destination semantics rather than unrelated adjustments.
- The current receipt endpoint is one operation and one movement. If a multi-line receiving document is required, add a normalized document header/line model before expanding the endpoint.
