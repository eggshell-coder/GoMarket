-- Run as gomarket_migrator after all current migrations have completed.
-- Re-run after migrations only if objects were created by a different owner.

GRANT USAGE ON SCHEMA gomarket TO gomarket_runtime;
REVOKE CREATE ON SCHEMA gomarket FROM gomarket_runtime;

GRANT SELECT, INSERT, UPDATE, DELETE ON ALL TABLES IN SCHEMA gomarket TO gomarket_runtime;
GRANT USAGE, SELECT ON ALL SEQUENCES IN SCHEMA gomarket TO gomarket_runtime;
GRANT EXECUTE ON ALL FUNCTIONS IN SCHEMA gomarket TO gomarket_runtime;

-- Future objects created by gomarket_migrator inherit the API runtime grants.
ALTER DEFAULT PRIVILEGES FOR ROLE gomarket_migrator IN SCHEMA gomarket
    GRANT SELECT, INSERT, UPDATE, DELETE ON TABLES TO gomarket_runtime;
ALTER DEFAULT PRIVILEGES FOR ROLE gomarket_migrator IN SCHEMA gomarket
    GRANT USAGE, SELECT ON SEQUENCES TO gomarket_runtime;
ALTER DEFAULT PRIVILEGES FOR ROLE gomarket_migrator IN SCHEMA gomarket
    GRANT EXECUTE ON FUNCTIONS TO gomarket_runtime;

-- Migration history lives in gomarket_meta, which is not exposed to Supabase's Data API.
REVOKE ALL ON SCHEMA gomarket_meta FROM PUBLIC;
