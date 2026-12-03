BEGIN;

DROP INDEX IF EXISTS gomarket.audit_events_org_actor_id_idx;
DROP INDEX IF EXISTS gomarket.audit_events_org_entity_id_idx;
DROP INDEX IF EXISTS gomarket.audit_events_org_action_id_idx;
DROP INDEX IF EXISTS gomarket.users_org_email_prefix_idx;

COMMIT;
