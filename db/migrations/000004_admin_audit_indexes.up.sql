BEGIN;

-- Support case-normalized email prefix search within one organization.
CREATE INDEX users_org_email_prefix_idx
    ON gomarket.users (organization_id, email text_pattern_ops);

-- Audit history is traversed by descending event ID. Keep the optional filters
-- usable without scanning unrelated organizations or the whole event stream.
CREATE INDEX audit_events_org_action_id_idx
    ON gomarket.audit_events (organization_id, action_key, id DESC);

CREATE INDEX audit_events_org_entity_id_idx
    ON gomarket.audit_events (organization_id, entity_type, id DESC);

CREATE INDEX audit_events_org_actor_id_idx
    ON gomarket.audit_events (organization_id, actor_user_id, id DESC)
    WHERE actor_user_id IS NOT NULL;

COMMIT;
