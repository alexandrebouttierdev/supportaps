CREATE TABLE application_smtp (
 application_id INTEGER PRIMARY KEY REFERENCES applications(id),
 configuration TEXT NOT NULL
);
