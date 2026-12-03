# Supabase PostgreSQL setup and hosted learning environment

Supabase is an optional managed PostgreSQL host for GoMarket. The Go API connects to PostgreSQL directly using `DATABASE_URL`; the web app calls the Go API. GoMarket does **not** use Supabase Auth, the Supabase Data API, `supabase-js`, or Firebase. The SQL files under `db/migrations/` remain the schema source of truth and continue to enforce the same 3NF model and ledger constraints.

## Current account / project status

Created a dedicated **Free** project named `gomarket-learning` in Mumbai (`ap-south-1`), project reference `rvhzzfyrgrvqsybvbvdo`. Dashboard: [GoMarket Supabase project](https://supabase.com/dashboard/project/rvhzzfyrgrvqsybvbvdo). The account's other inactive projects were left untouched. The Go API reaches PostgreSQL directly using the Mumbai session pooler; the browser talks only to the Go API hosted on Vercel.

## Why the roles are separate

- `gomarket_migrator` owns the `gomarket` schema and runs the versioned migration command. It has the narrowly scoped database `CREATE` privilege needed for the first `CREATE SCHEMA` migration.
- `gomarket_runtime` is a `NOLOGIN` permission group. It receives explicit schema/table/sequence/function access and default privileges for future objects.
- `gomarket_app` is the login used by the long-running Go API and inherits only `gomarket_runtime`. It cannot create schemas or change the schema.
- The one-time admin bootstrap uses the migration-owner connection. Do not give that credential to the API or browser.

The application schema is named `gomarket`, not `public`, and the initial migration revokes `PUBLIC` access to it. Supabase's Data API and Supabase Auth are not the request path. Do not grant `anon`, `authenticated`, or `service_role` access to GoMarket tables. The `public.schema_migrations` table is also denied to those API roles and protected with RLS by the post-migration grants script.

## Applied setup

1. [`supabase-roles.sql`](supabase-roles.sql) was applied with unique passwords. It creates the migration owner and runtime role group; the hosted SQL execution role was granted membership in `gomarket_migrator` so it could apply default privileges. Do not put real passwords in this checked-in template.
2. The private migration metadata schema is `gomarket_meta`; the role setup places it outside exposed `public`. Migration connections used the **session** pooler (Mumbai, port 5432), because the migration runner needs stable PostgreSQL session semantics and advisory locks.
3. The checked-in migrations were applied from the repository through version 5:

   ```powershell
   $env:MIGRATIONS_DATABASE_URL = "<migrator connection string>&x-migrations-table=%22gomarket_meta%22.%22schema_migrations%22&x-migrations-table-quoted=1"
   cd api
   go run ./cmd/migrate
   ```

   If the copied connection URI has no query parameters yet, replace the first `&` after `postgres` with `?` (for example, `.../postgres?sslmode=require&x-migrations-table=...`). If it already has `?sslmode=...`, keep `&`.

   The migration runner records version 5 with `dirty=false`; migrations remain the schema source of truth. The CLI project link and Supabase temporary metadata live under ignored `supabase/.temp/`.
4. [`supabase-runtime-grants.sql`](supabase-runtime-grants.sql) was applied, then checked against the app login. The app role has runtime operations but cannot create schemas or tables. `anon` and `authenticated` cannot read `gomarket` tables.
5. The minimal learning seed in [`hosted-learning.sql`](../db/seeds/hosted-learning.sql) created organization `GoMarket Learning` (BDT) and its `MAIN` warehouse. The bootstrap command created an admin in organization 1. The generated password is stored only in ignored `.dev-secrets/supabase.json`; it is not committed and must not be copied into client code.
6. The `gomarket_app` session-pooler URL, access-token signing secret, organization ID, cookie policy, DB connection cap, and exact web origin were set in the Vercel API project's **Production** environment. The database URL and signing secret are Vercel secrets, not browser variables.
7. Hosted checks passed: `gomarket_meta.schema_migrations` is at version 5 with `dirty=false`; there are 17 `gomarket` tables; the API reports `/health/ready` as `ready` while connected to the hosted DB; app-role DDL and Data API table access are denied.

Do not put a database URL, database password, Supabase service-role key, or `AUTH_ACCESS_TOKEN_SECRET` in a `NEXT_PUBLIC_*` variable. The frontend does not need any Supabase API key.

## Current limits and follow-up

- This is a small learning deployment on the Free tier, not a production service. No provider-backed scheduled backup or restore drill has been completed, and production alert notifications are not configured. Keep a separate backup/recovery plan before storing important data.
- The API's connection pool is deliberately capped at one connection for this small serverless deployment. Revisit pooling and load limits before increasing traffic or function concurrency.
- Hosted database migration, role grants, seed, and readiness checks are verified, but a mixed authenticated inventory load run against the hosted provider and a restore exercise remain open WBS 8/9 work.
- Keep all database credentials and the initial admin password in a password manager or ignored local secret file. Rotate the bootstrap admin password before sharing the environment with anyone.
- At the user's request, Vercel Authentication was disabled for the two default `vercel.app` project domains; anonymous HTTP checks to the web app and API health routes passed. The API's own authenticated business routes still require application sign-in and authorization.

## References

- [Supabase: connect to Postgres](https://supabase.com/docs/guides/database/connecting-to-postgres)
- [Supabase: Postgres roles](https://supabase.com/docs/guides/database/postgres/roles)
- [Supabase: secure the Data API](https://supabase.com/docs/guides/api/securing-your-api)
