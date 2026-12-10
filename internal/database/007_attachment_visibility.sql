ALTER TABLE ticket_attachments ADD COLUMN internal INTEGER NOT NULL DEFAULT 0 CHECK(internal IN (0,1));
CREATE INDEX ticket_attachments_tenant_visible ON ticket_attachments(ticket_id,internal,id);
