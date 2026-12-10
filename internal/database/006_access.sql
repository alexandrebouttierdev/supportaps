CREATE TABLE administrator_applications (
 administrator_id INTEGER NOT NULL REFERENCES administrators(id) ON DELETE CASCADE,
 application_id INTEGER NOT NULL REFERENCES applications(id) ON DELETE CASCADE,
 PRIMARY KEY (administrator_id, application_id)
);

CREATE INDEX sessions_administrator_expiry ON sessions(administrator_id,expires_at);
