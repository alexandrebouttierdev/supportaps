CREATE TABLE authentication_limits (
 scope TEXT NOT NULL,
 bucket TEXT NOT NULL,
 window_start INTEGER NOT NULL,
 attempts INTEGER NOT NULL,
 PRIMARY KEY(scope,bucket)
);
CREATE INDEX authentication_limits_expiry ON authentication_limits(window_start);
