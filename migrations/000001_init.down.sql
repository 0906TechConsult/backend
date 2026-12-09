-- 000001_init.down.sql
-- Cleanly tears down all schema objects in reverse dependency order.

DROP TRIGGER IF EXISTS trg_services_updated_at ON services;
DROP TRIGGER IF EXISTS trg_inquiries_updated_at ON inquiries;
DROP TRIGGER IF EXISTS trg_users_updated_at ON users;

DROP TABLE IF EXISTS audit_logs;
DROP TABLE IF EXISTS outbox_events;
DROP TABLE IF EXISTS attachments;
DROP TABLE IF EXISTS services;
DROP TABLE IF EXISTS inquiries;
DROP TABLE IF EXISTS users;

DROP FUNCTION IF EXISTS set_updated_at();
