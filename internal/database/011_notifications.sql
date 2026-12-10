ALTER TABLE application_settings ADD COLUMN notify_customer INTEGER NOT NULL DEFAULT 1 CHECK(notify_customer IN (0,1));
ALTER TABLE email_outbox ADD COLUMN expires_at INTEGER;
