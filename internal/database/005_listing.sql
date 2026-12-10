CREATE INDEX tickets_application_date ON tickets(application_id,created_at DESC,id DESC);
CREATE INDEX tickets_public_application_date ON tickets(application_id,created_at DESC,id DESC) WHERE kind='customer';
CREATE INDEX tickets_owner_date ON tickets(application_id,customer_id,created_at DESC,id DESC) WHERE kind='customer';
