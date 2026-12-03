# PostgreSQL backup and restore

This runbook describes a logical backup that can be restored into a new database and validated before an application is pointed at it. Commands use PostgreSQL client tools (`pg_dump`, `pg_restore`, `psql`) and PowerShell syntax. Supply credentials through a protected environment or secret manager; do not commit connection strings or dump files.

## Create a backup

Use a role that can read every application table. The API runtime role is intentionally least-privileged and should not be reused as the backup identity. A custom-format dump is compressed and supports selective inspection and restore.

```powershell
$env:PGHOST = "localhost"
$env:PGPORT = "5432"
$env:PGDATABASE = "gomarket_dev"
$env:PGUSER = "gomarket_backup"
$env:PGPASSWORD = "<retrieve from your local secret store>"
$backupFile = Join-Path $PWD ("gomarket-" + (Get-Date -Format "yyyyMMdd-HHmmss") + ".dump")

pg_dump --format=custom --no-owner --no-acl --file $backupFile
if ($LASTEXITCODE -ne 0) { throw "pg_dump failed" }
Get-FileHash -Algorithm SHA256 $backupFile
```

Store the dump encrypted with restricted access and the required retention period. Keep its checksum, capture time, PostgreSQL major version, application release, and migration version in the backup record. `pg_dump` contains database data but does not back up cluster-wide roles; provision roles and grants from your protected infrastructure configuration during recovery.

## Restore into a new database

Do not restore over the current database. Provision a new empty database and the required owner/runtime roles first. Use a PostgreSQL major version supported by the application and validate version compatibility before restoring across major versions.

```powershell
$env:PGHOST = "localhost"
$env:PGPORT = "5432"
$env:PGUSER = "gomarket_restore"
$env:PGPASSWORD = "<retrieve from your local secret store>"
$targetDatabase = "gomarket_restore_check"
$backupFile = "C:\secure-backups\gomarket-latest.dump"

createdb --owner gomarket_migrator $targetDatabase
if ($LASTEXITCODE -ne 0) { throw "createdb failed" }
pg_restore --exit-on-error --no-owner --no-acl --dbname $targetDatabase $backupFile
if ($LASTEXITCODE -ne 0) { throw "pg_restore failed" }
```

Because ownership and ACLs are omitted for portability, reapply the environment's intended schema/table grants before starting the API. Keep the original database untouched while validating the restored copy. Apply newer migrations only as part of the corresponding application release procedure.

## Validate before cutover

Check the restored migration version and table count:

```sql
SELECT version, dirty FROM public.schema_migrations;
SELECT count(*) FROM information_schema.tables WHERE table_schema = 'gomarket';
```

Run the read-only [inventory reconciliation query](inventory-reconciliation.sql); it must return no mismatches. Then point a test API process at the restored database and require `/health/ready` to return HTTP 200. Validate an authenticated read and authorization boundary before changing the production connection string. Record the restore duration and any data loss window against the recovery objectives.

## Recovery notes

- Keep backup schedules, retention, encryption, key recovery, and restore ownership in the deployment runbook for the actual hosting environment.
- A logical dump is not point-in-time recovery. For a smaller recovery-point objective, configure and test PostgreSQL base backups plus WAL archiving with the chosen provider.
- Test restoration regularly. A successful `pg_dump` alone does not establish that the backup is complete or restorable.
- Leave the old primary available until the restored database passes validation and the cutover is approved by the service owner.

## WBS 8 local restore exercise

On 2026-12-02, the local PostgreSQL 18.6 `gomarket_dev` database was dumped in custom format and restored into a fresh temporary database. The restored copy reported migration `5`, `dirty=false`, 17 application tables, 9 movements, 36 audit events, and zero inventory reconciliation mismatches. The temporary database and dump were removed after validation. This verified the local PostgreSQL toolchain; it does not replace a scheduled production restore drill or a PostgreSQL 17 compatibility run.
