ALTER TABLE email_outbox ADD COLUMN application_id INTEGER REFERENCES applications(id);
ALTER TABLE email_outbox ADD COLUMN purpose TEXT NOT NULL DEFAULT '';
CREATE INDEX email_outbox_application_recipient ON email_outbox(application_id,recipient);
CREATE TABLE privacy_requests (
 application_id INTEGER NOT NULL REFERENCES applications(id),
 customer_id INTEGER NOT NULL,
 requested_at INTEGER NOT NULL,
 PRIMARY KEY(application_id,customer_id),
 FOREIGN KEY(application_id,customer_id) REFERENCES customers(application_id,id)
);
CREATE TABLE attachment_garbage (
 id TEXT PRIMARY KEY NOT NULL,
 delete_after INTEGER NOT NULL
);
CREATE INDEX attachment_garbage_due ON attachment_garbage(delete_after,id);
