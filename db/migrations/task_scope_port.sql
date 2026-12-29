-- Optional destination port on task_scope rows. NULL preserves legacy
-- all-ports behavior; 1..65535 restricts the row's egress grant to that port.
ALTER TABLE task_scope ADD COLUMN IF NOT EXISTS port INTEGER;
DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint
        WHERE conrelid = 'task_scope'::regclass
          AND conname = 'task_scope_port_check'
    ) THEN
        ALTER TABLE task_scope ADD CONSTRAINT task_scope_port_check
            CHECK (port IS NULL OR (port >= 1 AND port <= 65535));
    END IF;
END $$;
-- Include port in the uniqueness key so host:port entries and portless entries
-- for the same host/net do not collide or overwrite each other.
DROP INDEX IF EXISTS uq_task_scope_v2;
CREATE UNIQUE INDEX IF NOT EXISTS uq_task_scope_v3 ON task_scope(
    task_id, kind, COALESCE(domain,''), COALESCE(net::text,''), COALESCE(company_id,0), COALESCE(value,''), COALESCE(port,0));
