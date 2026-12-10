ALTER TABLE tickets ADD COLUMN assigned_to INTEGER REFERENCES administrators(id);
ALTER TABLE tickets ADD COLUMN due_at INTEGER;
ALTER TABLE tickets ADD COLUMN first_reply_at INTEGER;
ALTER TABLE tickets ADD COLUMN resolved_at INTEGER;
ALTER TABLE tickets ADD COLUMN closed_at INTEGER;
ALTER TABLE tickets ADD COLUMN git_commit TEXT NOT NULL DEFAULT '';
ALTER TABLE tickets ADD COLUMN app_version TEXT NOT NULL DEFAULT '';
ALTER TABLE tickets ADD COLUMN github_url TEXT NOT NULL DEFAULT '';
CREATE INDEX tickets_application_due ON tickets(application_id,due_at,id) WHERE due_at IS NOT NULL;
CREATE INDEX tickets_application_assignee ON tickets(application_id,assigned_to,created_at DESC,id DESC);

CREATE TABLE ticket_relations (
 internal_ticket_id TEXT NOT NULL REFERENCES tickets(id),
 customer_ticket_id TEXT NOT NULL REFERENCES tickets(id),
 PRIMARY KEY(internal_ticket_id,customer_ticket_id),
 UNIQUE(customer_ticket_id)
);

CREATE TABLE ticket_checklist_items (
 id TEXT PRIMARY KEY NOT NULL,
 ticket_id TEXT NOT NULL REFERENCES tickets(id),
 content TEXT NOT NULL,
 completed INTEGER NOT NULL DEFAULT 0 CHECK(completed IN (0,1)),
 created_at INTEGER NOT NULL
);
CREATE INDEX ticket_checklist_items_order ON ticket_checklist_items(ticket_id,created_at,id);

CREATE TABLE reminders (
 id TEXT PRIMARY KEY NOT NULL,
 ticket_id TEXT NOT NULL REFERENCES tickets(id),
 administrator_id INTEGER NOT NULL REFERENCES administrators(id),
 due_at INTEGER NOT NULL,
 delivered_at INTEGER
);
CREATE INDEX reminders_due ON reminders(due_at,id) WHERE delivered_at IS NULL;
CREATE INDEX reminders_administrator_date ON reminders(administrator_id,due_at DESC);

CREATE TABLE recurring_tasks (
 template_ticket_id TEXT PRIMARY KEY NOT NULL REFERENCES tickets(id),
 interval_days INTEGER NOT NULL CHECK(interval_days BETWEEN 1 AND 365),
 next_at INTEGER NOT NULL,
 active INTEGER NOT NULL DEFAULT 1 CHECK(active IN (0,1))
);
CREATE INDEX recurring_tasks_due ON recurring_tasks(next_at,template_ticket_id) WHERE active=1;

CREATE TABLE categories (
 application_id INTEGER NOT NULL REFERENCES applications(id),
 slug TEXT NOT NULL,
 label TEXT NOT NULL,
 PRIMARY KEY(application_id,slug)
);
CREATE TABLE labels (
 application_id INTEGER NOT NULL REFERENCES applications(id),
 slug TEXT NOT NULL,
 label TEXT NOT NULL,
 PRIMARY KEY(application_id,slug)
);
CREATE UNIQUE INDEX tickets_id_application ON tickets(id,application_id);
CREATE TABLE ticket_labels (
 ticket_id TEXT NOT NULL REFERENCES tickets(id),
 application_id INTEGER NOT NULL,
 slug TEXT NOT NULL,
 PRIMARY KEY(ticket_id,slug),
 FOREIGN KEY(ticket_id,application_id) REFERENCES tickets(id,application_id),
 FOREIGN KEY(application_id,slug) REFERENCES labels(application_id,slug)
);
