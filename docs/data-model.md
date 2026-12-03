# GoMarket — Initial Data Model

## Modeling decisions

- The initial model supports one organization with multiple warehouses. Organization foreign keys are present on organization-owned rows so records cannot be accidentally mixed across boundaries.
- Operational tables use `BIGINT GENERATED ALWAYS AS IDENTITY` primary keys. This fits the single PostgreSQL database and avoids a UUID extension. Resource IDs are identifiers, never authorization secrets.
- User email is stored in canonical lowercase form and unique per organization.
- Roles and permissions are normalized reference data. `user_roles`, `role_permissions`, and `user_warehouse_scopes` represent many-to-many relationships explicitly.
- Product catalog facts live on `products`; warehouse and lot stock do not.
- `inventory_lots` stores supplier provenance. `inventory_transactions` records the user-visible operation and idempotency identity. `inventory_movements` is the append-only quantity ledger.
- `inventory_balances` is a transactionally maintained read projection keyed by organization, warehouse, and lot. The movement ledger remains authoritative; the projection must be reconcilable by summing movements. This is deliberate derived data for safe/fast balance reads, not a second source of truth.
- A PostgreSQL trigger applies every inserted movement to `inventory_balances` atomically and rejects receipt movements with a negative delta or any movement that would make a balance negative. The Go service still owns the larger transaction: transaction header + movements + audit event must commit or roll back together.
- Database triggers reject `UPDATE`, `DELETE`, and `TRUNCATE` against the movement and audit ledgers. The application role should receive no schema-owner privileges.
- Audit event details use JSONB only as an immutable event snapshot. They are not used as authoritative product/user/inventory data.
- V1 inventory transactions currently support receipts and adjustments at one warehouse. A transfer must be implemented through an explicit transfer operation with source and destination warehouses and paired movements in one transaction; do not represent it as two unrelated adjustments.
- Physical deletion is restricted by foreign keys. Normal workflows archive/deactivate records and preserve history.

## ER diagram

```mermaid
erDiagram
  ORGANIZATIONS ||--o{ USERS : contains
  ORGANIZATIONS ||--o{ WAREHOUSES : contains
  ORGANIZATIONS ||--o{ CATEGORIES : contains
  ORGANIZATIONS ||--o{ PRODUCTS : owns
  ORGANIZATIONS ||--o{ SUPPLIERS : works_with
  USERS ||--o{ USER_ROLES : assigned
  ROLES ||--o{ USER_ROLES : grants
  ROLES ||--o{ ROLE_PERMISSIONS : includes
  PERMISSIONS ||--o{ ROLE_PERMISSIONS : defines
  USERS ||--o{ USER_WAREHOUSE_SCOPES : receives
  WAREHOUSES ||--o{ USER_WAREHOUSE_SCOPES : grants_access
  CATEGORIES ||--o{ PRODUCTS : classifies
  PRODUCTS ||--o{ INVENTORY_LOTS : tracked_as
  SUPPLIERS ||--o{ INVENTORY_LOTS : sourced_from
  WAREHOUSES ||--o{ INVENTORY_TRANSACTIONS : location
  USERS ||--o{ INVENTORY_TRANSACTIONS : performs
  INVENTORY_TRANSACTIONS ||--o{ INVENTORY_MOVEMENTS : records
  INVENTORY_LOTS ||--o{ INVENTORY_MOVEMENTS : affects
  WAREHOUSES ||--o{ INVENTORY_BALANCES : holds
  INVENTORY_LOTS ||--o{ INVENTORY_BALANCES : summarized_as
  USERS ||--o{ REFRESH_SESSIONS : owns
  USERS ||--o{ AUDIT_EVENTS : performs
```

## Core constraints and invariants

1. Composite foreign keys pair `organization_id` with referenced IDs so cross-organization references fail in PostgreSQL.
2. Product SKUs and warehouse codes are case-insensitively unique within an organization.
3. Lot supplier codes are unique per organization, product, and supplier when a supplier code is present.
4. A movement references exactly one transaction and one lot. The transaction supplies the warehouse; the lot supplies the product and supplier provenance.
5. Movement deltas cannot be zero. A balance cannot be negative.
6. An inventory transaction has a unique organization-scoped idempotency key and request fingerprint. The service must reject reuse of a key with a different fingerprint.
7. Adjustments require a reason. Receipt operations must include positive movement quantities; adjustment sign and balance rules are enforced by the transactional service and later hardened with database-side safeguards if the implementation needs direct SQL writers.
8. The service commits the transaction header, movement rows, balance projection, idempotency result, and audit event atomically.
9. Refresh token hashes are unique; at most one unrevoked refresh token exists per session family.
10. Audit events and movements are append-only for the application database role. The migration owner remains separate from the runtime application role.

## Table inventory

| Area | Tables | Normalized facts |
|---|---|---|
| Identity/access | `organizations`, `users`, `roles`, `permissions`, `user_roles`, `role_permissions`, `warehouses`, `user_warehouse_scopes`, `refresh_sessions` | Identity, role membership, permission grants, and manager warehouse scope are stored separately. |
| Catalog/sourcing | `categories`, `products`, `suppliers`, `inventory_lots` | Product facts, category facts, supplier facts, and lot provenance each have one authoritative row. |
| Inventory | `inventory_transactions`, `inventory_movements`, `inventory_balances` | Operation header, immutable quantity delta, and derived current balance are distinct. |
| Governance | `audit_events` | Append-only action record; JSONB contains event context rather than live business facts. |

## Migration operation

`db/migrations/000001_initial_schema.up.sql` creates the schema and seeded reference roles/permissions. `000001_initial_schema.down.sql` drops the initial schema and is only appropriate when rolling back the initial migration in a disposable or intentionally reverted database. Production rollback policy should normally use a forward repair migration after data exists.

The runtime API must not connect as a PostgreSQL superuser or schema owner. Create a separate least-privilege role before deployment; runtime DML grants will be refined alongside query needs.
