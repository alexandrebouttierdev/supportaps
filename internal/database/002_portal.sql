CREATE TABLE magic_link_tokens (
 digest TEXT PRIMARY KEY NOT NULL,
 application_id INTEGER NOT NULL REFERENCES applications(id),
 host TEXT NOT NULL REFERENCES application_domains(host),
 email TEXT NOT NULL,
 expires_at INTEGER NOT NULL
);
CREATE INDEX magic_link_expiry ON magic_link_tokens(expires_at);
CREATE TABLE portal_sessions (
 digest TEXT PRIMARY KEY NOT NULL,
 application_id INTEGER NOT NULL,
 customer_id INTEGER NOT NULL,
 host TEXT NOT NULL REFERENCES application_domains(host),
 csrf TEXT NOT NULL,
 expires_at INTEGER NOT NULL,
 FOREIGN KEY(application_id,customer_id) REFERENCES customers(application_id,id)
);
CREATE INDEX portal_session_expiry ON portal_sessions(expires_at);
CREATE TABLE email_outbox (
 id TEXT PRIMARY KEY NOT NULL,
 recipient TEXT NOT NULL,
 subject TEXT NOT NULL,
 body TEXT NOT NULL,
 attempts INTEGER NOT NULL DEFAULT 0,
 next_attempt INTEGER NOT NULL,
 state TEXT NOT NULL DEFAULT 'pending'
);
CREATE INDEX outbox_due ON email_outbox(state,next_attempt);
CREATE TABLE portal_login_limits (
 application_id INTEGER NOT NULL REFERENCES applications(id),
 email TEXT NOT NULL,
 next_allowed INTEGER NOT NULL,
 PRIMARY KEY(application_id,email)
);
