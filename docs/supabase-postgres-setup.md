# Optional Supabase PostgreSQL setup

Supabase is an optional managed PostgreSQL host for GoMarket. The Go API connects to PostgreSQL directly using `DATABASE_URL`; the web app calls the Go API. GoMarket does **not** use Supabase Auth, the Supabase Data API, `supabase-js`, or Firebase. The SQL files under `db/migrations/` remain the schema source of truth and continue to enforce the same 3NF model and ledger constraints.

## Current account / project status

The connected Supabase account currently has three projects, all inactive; none is a GoMarket project. Do not resume or repurpose one of those databases for GoMarket. Create a dedicated project after choosing the billing plan and region. A separate project isolates GoMarket data, secrets, backups, migration history, and cost monitoring.

## Why the roles are separate

- `gomarket_migrator` owns the `gomarket` schema and runs the versioned migration command. It has the narrowly scoped database `CREATE` privilege needed for the first `CREATE SCHEMA` migration.
- `gomarket_runtime` is a `NOLOGIN` permission group. It receives explicit schema/table/sequence/function access and default privileges for future objects.
- `gomarket_app` is the login used by the long-running Go API and inherits only `gomarket_runtime`. It cannot create schemas or change the schema.
- The one-time admin bootstrap uses the migration-owner connection. Do not give that credential to the API or browser.

The application schema is named `gomarket`, not `public`, and the initial migration revokes `PUBLIC` access to it. Supabase's Data API and Supabase Auth are not the request path. Do not grant `anon`, `authenticated`, or `service_role` access to GoMarket tables. The `public.schema_migrations` table is also denied to those API roles and protected with RLS by the post-migration grants script.

## Setup sequence

1. Create a **dedicated** Supabase PostgreSQL 17 project. Use a region near the eventual GoMarket users/runtime, and check the current project pricing before selecting a plan. Do not pick one of the account's inactive unrelated projects.
2. In the project SQL editor, run [`supabase-roles.sql`](supabase-roles.sql) after replacing the two password placeholders with separate, unique secrets. Keep them in a password manager/secret store. Do not commit a filled-in file.
3. In the Dashboard's **Connect** dialog, copy a connection string for the `gomarket_migrator` role and use it as `MIGRATIONS_DATABASE_URL`. If the role is not listed, keep the copied host/port/database settings and substitute the database username with the role in the format shown by the dashboard (the shared pooler username includes the project reference). Append the golang-migrate options `x-migrations-table=%22gomarket_meta%22.%22schema_migrations%22&x-migrations-table-quoted=1`; the role setup creates this private metadata schema before migrations. For persistent container/VM traffic, use the direct endpoint when the host network supports its IP family; otherwise use the **session** pooler. The migration tool uses PostgreSQL advisory locks; do not use the transaction pooler for migrations. GoMarket's pgx client uses prepared statements, so do not use transaction mode unless the client is deliberately configured and tested for that mode.
4. Apply the checked-in migrations from the repository root using the built migration image or local Go command:

   ```powershell
   $env:MIGRATIONS_DATABASE_URL = "<migrator connection string>&x-migrations-table=%22gomarket_meta%22.%22schema_migrations%22&x-migrations-table-quoted=1"
   cd api
   go run ./cmd/migrate
   ```

   If the copied connection URI has no query parameters yet, replace the first `&` after `postgres` with `?` (for example, `.../postgres?sslmode=require&x-migrations-table=...`). If it already has `?sslmode=...`, keep `&`.

   The migration command does not require `supabase init` or the Supabase CLI. It reads the repository's ordered SQL files and records the migration version in PostgreSQL.
5. Connect as `gomarket_migrator` and run [`supabase-runtime-grants.sql`](supabase-runtime-grants.sql). It grants the API login the runtime operations while preserving migrations as a separate owner. Review the grants after every schema change.
6. Set `DATABASE_URL` to the `gomarket_app` connection string from Supabase's Connect dialog. Use the direct endpoint if reachable from the app host, otherwise the IPv4 session pooler. Ensure TLS is required; percent-encode reserved characters in the password as part of the URL. Keep the URL server-side only.
7. Set `BOOTSTRAP_DATABASE_URL` temporarily to the migration-owner connection and run `go run ./cmd/bootstrap-admin` once, with the production organization ID and initial admin credentials supplied through a protected environment. Remove the bootstrap credential from the deployment environment after the command succeeds.
8. Verify `gomarket_meta.schema_migrations` reports the expected version and `dirty=false`, `information_schema.tables` lists all 17 `gomarket` tables, the app role can perform readiness/auth/catalog/inventory operations, the app role cannot create tables or schemas, the Data API roles cannot read GoMarket tables, and the inventory reconciliation query returns no mismatch.

Do not put a database URL, database password, Supabase service-role key, or `AUTH_ACCESS_TOKEN_SECRET` in a `NEXT_PUBLIC_*` variable. The frontend does not need any Supabase API key.

## Limits

- No GoMarket Supabase project has been created or configured yet. The connected projects are inactive and unrelated; this guide has not been executed against a live GoMarket database.
- A new Supabase project can incur charges. Confirm the plan and region before creation; provide its ready project reference and connection URI through protected local environment configuration, not chat.
- Supabase Postgres 17 compatibility still needs the real project migration/role/permission checks. Prior local PostgreSQL 17 migration and transaction regression results do not prove provider-specific connection, permission, backup, or networking behavior.

## References

- [Supabase: connect to Postgres](https://supabase.com/docs/guides/database/connecting-to-postgres)
- [Supabase: Postgres roles](https://supabase.com/docs/guides/database/postgres/roles)
- [Supabase: secure the Data API](https://supabase.com/docs/guides/api/securing-your-api)
