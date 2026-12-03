# WBS 6 — Inventory, lot provenance, and ledger workflows

## Implemented scope

- Supplier list and administrator-only supplier creation.
- Warehouse-scoped stock receipt, reasoned stock adjustment, current lot balances, and recent movement history.
- Each receipt creates an `inventory_lots` row with product, supplier, supplier lot code, and optional expiry, then adds a positive movement.
- Each operation stores an organization-scoped idempotency key and SHA-256 request fingerprint. Repeating the same key and payload returns the original result; reusing the key for another payload returns HTTP 409.
- Every business mutation, immutable movement, balance projection update, and audit event participates in one PostgreSQL transaction.
- The database movement trigger first ensures a zero-valued projection row exists, then conditionally updates it by the signed delta. Concurrent decrements serialize on that balance row and cannot reduce stock below zero.
- Admins have all-warehouse scope. Other users need an explicit active warehouse grant. API permissions are checked independently from warehouse scope.

## API

| Route | Permission | Notes |
|---|---|---|
| `GET /api/v1/warehouses` | `inventory.read` | Lists active warehouses the signed-in user can access; admins see all |
| `GET /api/v1/suppliers` | `inventory.receive` | Active organization suppliers for receipt selection |
| `POST /api/v1/suppliers` | `suppliers.manage` | Admin only in the seeded roles |
| `POST /api/v1/inventory/receipts` | `inventory.receive` | Requires `Idempotency-Key`; quantity is an exact decimal string |
| `POST /api/v1/inventory/adjustments` | `inventory.adjust` | Requires `Idempotency-Key`, signed non-zero delta, and reason |
| `GET /api/v1/inventory/balances?warehouse_id=…` | `inventory.read` | Lot-level positive balances, with supplier provenance |
| `GET /api/v1/inventory/movements?warehouse_id=…&limit=…` | `inventory.read` | Newest 1–100 movements, with actor and source lot |

Warehouse-scope failures return 404, avoiding disclosure of whether another warehouse exists. Permission failures return 403. Bad decimal or identifier input returns 400; insufficient stock and key reuse conflicts return 409. Data and audit failures roll back the whole operation.

## Receipt transaction flow

1. Validate the bounded JSON payload and `Idempotency-Key` header.
2. Hash the normalized request. Acquire a transaction-scoped advisory lock for organization + key; this prevents two simultaneous retries from both passing the replay check.
3. If a prior operation exists, compare its fingerprint. Return the original transaction/movement on equality; reject a different fingerprint.
4. Check active warehouse scope, product, and supplier.
5. Insert operation header, supplier-provenance lot, positive movement, and audit event.
6. The movement trigger updates `inventory_balances` in the same transaction.
7. Commit and return identifiers. If the client disconnects after commit, it safely retries with the same key.

Adjustments follow the same protocol and refer to an existing lot. The ledger and audit tables are append-only; corrections are compensating deltas with a new reason and key. The stock balance is a projection, not independently editable inventory truth.

## Reconciliation

Run [inventory-reconciliation.sql](inventory-reconciliation.sql) using a read-only reporting role. It compares the balance projection with the sum of immutable movements grouped by organization, warehouse, and lot. An empty result means the projection matches the ledger. Do not repair a mismatch by editing movements or balances manually; investigate and use a reviewed repair procedure.

## Deliberately deferred

- Warehouse transfers: the current transaction header has one warehouse. Transfer support needs an explicit source/destination operation and paired outgoing/incoming movements committed together.
- Depletion/sales: no order fulfillment domain exists yet.
- Receipt documents with multiple lines: one receipt call is one idempotent inventory operation and one movement. A multi-line receiving document needs a separate header/line model before release needs it.
- Supplier edit/archive endpoints and the mobile receiving/adjustment screens follow in later WBS work.

## Learning terms

- **Ledger:** append-only movement history that explains how quantities changed.
- **Projection:** precomputed balance for fast reads; must reconcile against its authoritative ledger.
- **Provenance:** references from a movement to a lot, supplier, product, warehouse, actor, and operation.
- **Idempotency:** safe replay behavior after timeouts or lost responses.
- **Request fingerprint:** hash of the semantic request used to detect misuse of an idempotency key.
- **Atomicity:** all related database writes commit or roll back together.
- **Row-level concurrency:** PostgreSQL serializes updates to one balance key, while the non-negative predicate prevents overselling. The trigger inserts a zero balance row first so a negative delta never attempts to insert a negative value that violates the column check before conflict handling runs.
- **Authorization vs. scope:** permission says what action is allowed; warehouse scope says on which warehouse it is allowed.

## Responsive client flow (WBS 7 inventory slice)

- The inventory tab first requests the user's scoped warehouse list, supplier list, and up to 100 products. It then requests balances or movement history for the selected warehouse. Search in the receipt sheet uses the catalog's bounded prefix-search endpoint.
- The interface shows distinct loading, empty, missing-warehouse, missing-supplier, API-error, refresh, and success states. Warehouse changes clear the prior warehouse's rows immediately so the user cannot act on stale lot data.
- Receipt and adjustment quantities remain strings from form input through JSON and PostgreSQL `NUMERIC`; JavaScript numeric conversion is used only for a client-side non-zero/positive check. The server remains authoritative.
- An idempotency key is created for the exact submitted form payload and retained after an uncertain failure. Retrying unchanged fields reuses the key; changing fields produces a new key, which avoids silently replaying the wrong operation.
- Dialogs work at desktop and narrow mobile widths, trap Tab focus, close with Escape, return focus to the launching control, and keep action buttons at mobile touch sizes. Negative adjustments require a confirmation step.
- The audit tab is administrator-only in the UI and uses a descending-ID cursor to fetch older events, with exact action, entity-type, and actor filters. The API still performs the permission check, so hiding a tab never acts as authorization. Organization-leading indexes support the filter and cursor access paths.
- No stock-transfer form is shown: transfers require a source and destination warehouse plus paired movements, which the current operation schema does not yet represent.
