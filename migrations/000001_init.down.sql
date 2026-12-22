-- 000001_init.down.sql
-- Cleanly tears down all schema objects in reverse dependency order.

DROP TRIGGER IF EXISTS trg_incident_tickets_updated_at ON incident_tickets;
DROP TRIGGER IF EXISTS trg_client_subscriptions_updated_at ON client_subscriptions;
DROP TRIGGER IF EXISTS trg_subscription_plans_updated_at ON subscription_plans;
DROP TRIGGER IF EXISTS trg_managed_platforms_updated_at ON managed_platforms;
DROP TRIGGER IF EXISTS trg_chat_conversations_updated_at ON chat_conversations;
DROP TRIGGER IF EXISTS trg_financial_records_updated_at ON financial_records;
DROP TRIGGER IF EXISTS trg_client_onboardings_updated_at ON client_onboardings;
DROP TRIGGER IF EXISTS trg_subscribers_updated_at ON subscribers;
DROP TRIGGER IF EXISTS trg_faqs_updated_at ON faqs;
DROP TRIGGER IF EXISTS trg_team_members_updated_at ON team_members;
DROP TRIGGER IF EXISTS trg_projects_updated_at ON projects;
DROP TRIGGER IF EXISTS trg_site_settings_updated_at ON site_settings;
DROP TRIGGER IF EXISTS trg_services_updated_at ON services;
DROP TRIGGER IF EXISTS trg_inquiries_updated_at ON inquiries;
DROP TRIGGER IF EXISTS trg_users_updated_at ON users;

DROP TABLE IF EXISTS client_reports;
DROP TABLE IF EXISTS platform_metrics_daily;
DROP TABLE IF EXISTS engineering_work_logs;
DROP TABLE IF EXISTS incident_tickets;
DROP TABLE IF EXISTS client_subscriptions;
DROP TABLE IF EXISTS subscription_plans;
DROP TABLE IF EXISTS managed_platforms;
DROP TABLE IF EXISTS chat_messages;
DROP TABLE IF EXISTS chat_conversations;
DROP TABLE IF EXISTS financial_records;
DROP TABLE IF EXISTS email_campaigns;
DROP TABLE IF EXISTS client_onboardings;
DROP TABLE IF EXISTS onboarding_invites;
DROP TABLE IF EXISTS subscribers;
DROP TABLE IF EXISTS faqs;
DROP TABLE IF EXISTS team_members;
DROP TABLE IF EXISTS projects;
DROP TABLE IF EXISTS site_settings;
DROP TABLE IF EXISTS audit_logs;
DROP TABLE IF EXISTS outbox_events;
DROP TABLE IF EXISTS attachments;
DROP TABLE IF EXISTS services;
DROP TABLE IF EXISTS inquiries;
DROP TABLE IF EXISTS auth_otps;
DROP TABLE IF EXISTS staff_invites;
DROP TABLE IF EXISTS users;

DROP FUNCTION IF EXISTS set_updated_at();
