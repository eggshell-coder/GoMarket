-- Run once in the SQL editor of a NEW, dedicated GoMarket Supabase project.
-- Replace both password placeholders with unique generated secrets before execution.
-- Keep these passwords in a secret manager; never commit the substituted SQL.
-- Supabase's standard database name is `postgres`.

CREATE ROLE gomarket_runtime NOLOGIN INHERIT;
CREATE ROLE gomarket_migrator LOGIN INHERIT PASSWORD 'REPLACE_WITH_UNIQUE_MIGRATOR_PASSWORD';
CREATE ROLE gomarket_app LOGIN INHERIT PASSWORD 'REPLACE_WITH_UNIQUE_RUNTIME_PASSWORD';

-- Allow Supabase's postgres administrator to assume the migration owner when
-- applying ALTER DEFAULT PRIVILEGES through the hosted SQL execution API.
GRANT gomarket_migrator TO postgres;

GRANT gomarket_runtime TO gomarket_app;
GRANT CONNECT ON DATABASE postgres TO gomarket_migrator, gomarket_app;
GRANT CREATE ON DATABASE postgres TO gomarket_migrator;
CREATE SCHEMA gomarket_meta AUTHORIZATION gomarket_migrator;
REVOKE ALL ON SCHEMA gomarket_meta FROM PUBLIC;

-- The API login has no database/schema ownership or DDL privileges.
