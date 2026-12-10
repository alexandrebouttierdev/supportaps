CREATE TABLE application_settings (
 application_id INTEGER PRIMARY KEY REFERENCES applications(id),
 description TEXT NOT NULL DEFAULT '',
 primary_color TEXT NOT NULL DEFAULT '#4338ca',
 secondary_color TEXT NOT NULL DEFAULT '#eef2ff',
 logo BLOB,
 logo_type TEXT NOT NULL DEFAULT '',
 favicon BLOB,
 favicon_type TEXT NOT NULL DEFAULT '',
 archived_at INTEGER
);
CREATE TABLE canned_responses (
 id INTEGER PRIMARY KEY,
 application_id INTEGER NOT NULL REFERENCES applications(id),
 title TEXT NOT NULL,
 body TEXT NOT NULL,
 UNIQUE(application_id,title)
);
