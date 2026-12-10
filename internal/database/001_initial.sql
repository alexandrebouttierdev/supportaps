CREATE TABLE applications (
 id INTEGER PRIMARY KEY,
 name TEXT NOT NULL,
 slug TEXT NOT NULL UNIQUE,
 prefix TEXT NOT NULL UNIQUE,
 active INTEGER NOT NULL DEFAULT 1
);
CREATE TABLE application_domains (
 host TEXT PRIMARY KEY NOT NULL,
 application_id INTEGER NOT NULL REFERENCES applications(id),
 is_primary INTEGER NOT NULL DEFAULT 0
);
CREATE UNIQUE INDEX application_primary ON application_domains(application_id) WHERE is_primary = 1;
CREATE TABLE administrators (
 id INTEGER PRIMARY KEY,
 email TEXT NOT NULL UNIQUE,
 password_hash TEXT NOT NULL,
 role TEXT NOT NULL CHECK (role IN ('super','admin','agent','reader'))
);
CREATE TABLE sessions (
 digest TEXT PRIMARY KEY NOT NULL,
 administrator_id INTEGER NOT NULL REFERENCES administrators(id),
 host TEXT NOT NULL,
 csrf TEXT NOT NULL,
 expires_at INTEGER NOT NULL
);
CREATE TABLE api_keys (
 id INTEGER PRIMARY KEY,
 application_id INTEGER NOT NULL REFERENCES applications(id),
 digest TEXT NOT NULL UNIQUE,
 permissions TEXT NOT NULL,
 expires_at INTEGER,
 revoked_at INTEGER,
 last_used_at INTEGER
);
CREATE TABLE customers (
 id INTEGER PRIMARY KEY,
 application_id INTEGER NOT NULL REFERENCES applications(id),
 email TEXT NOT NULL,
 name TEXT NOT NULL,
 external_user_id TEXT NOT NULL DEFAULT '',
 UNIQUE(application_id,email),
 UNIQUE(application_id,id)
);
CREATE TABLE ticket_sequences (
 application_id INTEGER PRIMARY KEY REFERENCES applications(id),
 value INTEGER NOT NULL
);
CREATE TABLE tickets (
 id TEXT PRIMARY KEY NOT NULL,
 application_id INTEGER NOT NULL REFERENCES applications(id),
 number TEXT NOT NULL,
 kind TEXT NOT NULL CHECK(kind IN ('customer','internal')),
 customer_id INTEGER,
 subject TEXT NOT NULL,
 description TEXT NOT NULL,
 source TEXT NOT NULL,
 category TEXT NOT NULL,
 priority TEXT NOT NULL CHECK(priority IN ('LOW','NORMAL','HIGH','CRITICAL')),
 status TEXT NOT NULL CHECK(status IN ('OPEN','IN_PROGRESS','WAITING_CUSTOMER','WAITING_INTERNAL','RESOLVED','CLOSED','REOPENED')),
 metadata TEXT NOT NULL DEFAULT '{}',
 created_at INTEGER NOT NULL,
 updated_at INTEGER NOT NULL,
 CHECK ((kind='customer' AND customer_id IS NOT NULL) OR (kind='internal' AND customer_id IS NULL)),
 UNIQUE(application_id,number),
 FOREIGN KEY(application_id,customer_id) REFERENCES customers(application_id,id)
);
CREATE INDEX tickets_application_kind_date ON tickets(application_id,kind,created_at DESC,id);
CREATE INDEX tickets_customer_date ON tickets(customer_id,created_at DESC,id);
CREATE TABLE ticket_messages (
 id TEXT PRIMARY KEY NOT NULL,
 ticket_id TEXT NOT NULL REFERENCES tickets(id),
 body TEXT NOT NULL,
 author TEXT NOT NULL CHECK(author IN ('customer','administrator')),
 internal INTEGER NOT NULL DEFAULT 0 CHECK(internal IN (0,1)),
 created_at INTEGER NOT NULL
);
CREATE INDEX ticket_messages_visible ON ticket_messages(ticket_id,internal,created_at,id);
CREATE TABLE idempotency_keys (
 api_key_id INTEGER NOT NULL REFERENCES api_keys(id),
 request_key TEXT NOT NULL,
 request_hash TEXT NOT NULL,
 ticket_id TEXT NOT NULL REFERENCES tickets(id),
 PRIMARY KEY(api_key_id,request_key)
);
CREATE TABLE ticket_history (
 id INTEGER PRIMARY KEY,
 ticket_id TEXT NOT NULL REFERENCES tickets(id),
 previous_status TEXT NOT NULL,
 status TEXT NOT NULL,
 changed_at INTEGER NOT NULL
);
CREATE TABLE audit_logs (
 id INTEGER PRIMARY KEY,
 actor TEXT NOT NULL,
 action TEXT NOT NULL,
 target TEXT NOT NULL,
 created_at INTEGER NOT NULL
);
