-- Only use this to roll back the initial migration in a disposable or intentionally
-- reverted database. In production, prefer a forward repair migration after data exists.
BEGIN;
DROP SCHEMA gomarket CASCADE;
COMMIT;
