ALTER TABLE administrators ADD COLUMN totp_secret TEXT NOT NULL DEFAULT '';
ALTER TABLE administrators ADD COLUMN totp_step INTEGER NOT NULL DEFAULT -1;
CREATE TABLE administrator_recovery_codes (
 digest TEXT PRIMARY KEY NOT NULL,
 administrator_id INTEGER NOT NULL REFERENCES administrators(id)
);
