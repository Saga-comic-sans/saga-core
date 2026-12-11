-- Outbox relay support (docs/events.md): wake the relay on insert, read unpublished
-- rows in (created_at, event_id) order, seed the HLC and prune old rows by index.
-- The envelope's origin is not stored: every outbox row was written by this node.

-- +goose Up
-- +goose StatementBegin
CREATE FUNCTION outbox_notify() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    PERFORM pg_notify('outbox', '');
    RETURN NULL;
END;
$$;
-- +goose StatementEnd

CREATE TRIGGER outbox_notify AFTER INSERT ON outbox
    FOR EACH STATEMENT EXECUTE FUNCTION outbox_notify();

DROP INDEX outbox_unpublished;
CREATE INDEX outbox_unpublished ON outbox (created_at, event_id) WHERE published_at IS NULL;
CREATE INDEX outbox_published_at ON outbox (published_at) WHERE published_at IS NOT NULL;
CREATE INDEX outbox_hlc ON outbox (hlc);
CREATE INDEX inbox_applied_at ON inbox (applied_at);
CREATE INDEX inbox_hlc ON inbox (hlc);

-- +goose Down
DROP INDEX inbox_hlc;
DROP INDEX inbox_applied_at;
DROP INDEX outbox_hlc;
DROP INDEX outbox_published_at;
DROP INDEX outbox_unpublished;
CREATE INDEX outbox_unpublished ON outbox (created_at) WHERE published_at IS NULL;
DROP TRIGGER outbox_notify ON outbox;
DROP FUNCTION outbox_notify();
