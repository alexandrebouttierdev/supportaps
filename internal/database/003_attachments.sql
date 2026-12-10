CREATE TABLE ticket_attachments (
 id TEXT PRIMARY KEY NOT NULL,
 ticket_id TEXT NOT NULL REFERENCES tickets(id),
 name TEXT NOT NULL,
 size INTEGER NOT NULL CHECK(size>0),
 content_type TEXT NOT NULL,
 created_at INTEGER NOT NULL
);
CREATE INDEX ticket_attachments_ticket ON ticket_attachments(ticket_id,id);
