-- 000001_init.up.sql
-- Unified enterprise schema for 0906 Technologies.

CREATE EXTENSION IF NOT EXISTS pgcrypto;

-- Automatic updated_at trigger function
CREATE OR REPLACE FUNCTION set_updated_at()
RETURNS TRIGGER AS $$
BEGIN
    NEW.updated_at = NOW();
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

-- 1. Users & RBAC
CREATE TABLE IF NOT EXISTS users (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    email TEXT NOT NULL UNIQUE,
    full_name TEXT NOT NULL,
    password_hash TEXT NOT NULL,
    role TEXT NOT NULL CHECK (role IN ('super_admin', 'admin', 'account_manager', 'support', 'staff', 'partner')),
    is_active BOOLEAN NOT NULL DEFAULT TRUE,
    email_verified_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TRIGGER trg_users_updated_at
    BEFORE UPDATE ON users
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

CREATE TABLE IF NOT EXISTS staff_invites (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    email TEXT NOT NULL,
    role TEXT NOT NULL CHECK (role IN ('super_admin', 'admin', 'account_manager', 'support', 'staff', 'partner')),
    token_hash TEXT NOT NULL UNIQUE,
    invited_by UUID REFERENCES users(id) ON DELETE SET NULL,
    expires_at TIMESTAMPTZ NOT NULL,
    used_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_staff_invites_email ON staff_invites (email);
CREATE INDEX IF NOT EXISTS idx_staff_invites_created ON staff_invites (created_at DESC);

CREATE TABLE IF NOT EXISTS auth_otps (
    id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    email       TEXT NOT NULL,
    purpose     TEXT NOT NULL CHECK (purpose IN ('verify_email', 'reset_password')),
    code_hash   TEXT NOT NULL,
    attempts    INT NOT NULL DEFAULT 0,
    expires_at  TIMESTAMPTZ NOT NULL,
    consumed_at TIMESTAMPTZ,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_auth_otps_email_purpose_created
    ON auth_otps (email, purpose, created_at DESC);

-- 2. Business Inquiries (Investors, Founders, Enterprise Clients, Corporate Training)
CREATE TABLE IF NOT EXISTS inquiries (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    inquiry_type TEXT NOT NULL CHECK (inquiry_type IN ('investor', 'founder', 'enterprise_client', 'training', 'general')),
    full_name TEXT NOT NULL,
    email TEXT NOT NULL,
    company TEXT NOT NULL DEFAULT '',
    role_title TEXT NOT NULL DEFAULT '',
    budget_tier TEXT NOT NULL DEFAULT '',
    message TEXT NOT NULL,
    status TEXT NOT NULL DEFAULT 'new' CHECK (status IN ('new', 'reviewing', 'contacted', 'archived')),
    assigned_to UUID REFERENCES users(id) ON DELETE SET NULL,
    idempotency_key TEXT UNIQUE,
    metadata JSONB NOT NULL DEFAULT '{}'::jsonb,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_inquiries_status_created ON inquiries (status, created_at DESC);
CREATE INDEX IF NOT EXISTS idx_inquiries_type_created ON inquiries (inquiry_type, created_at DESC);
CREATE INDEX IF NOT EXISTS idx_inquiries_email ON inquiries (email);

CREATE TRIGGER trg_inquiries_updated_at
    BEFORE UPDATE ON inquiries
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

-- 3. Company Services Catalog
CREATE TABLE IF NOT EXISTS services (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    slug TEXT NOT NULL UNIQUE,
    title TEXT NOT NULL,
    summary TEXT NOT NULL,
    deliverables JSONB NOT NULL DEFAULT '[]'::jsonb,
    is_published BOOLEAN NOT NULL DEFAULT TRUE,
    sort_order INT NOT NULL DEFAULT 0,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_services_published_order ON services (is_published, sort_order ASC);

CREATE TRIGGER trg_services_updated_at
    BEFORE UPDATE ON services
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

-- 4. S3 Attachments (Pitch Decks, RFPs, Architecture Docs)
CREATE TABLE IF NOT EXISTS attachments (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    inquiry_id UUID REFERENCES inquiries(id) ON DELETE SET NULL,
    s3_key TEXT NOT NULL UNIQUE,
    filename TEXT NOT NULL,
    content_type TEXT NOT NULL,
    size_bytes BIGINT NOT NULL CHECK (size_bytes >= 0),
    status TEXT NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'verified', 'deleted')),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_attachments_inquiry ON attachments (inquiry_id) WHERE inquiry_id IS NOT NULL;
CREATE INDEX IF NOT EXISTS idx_attachments_pending ON attachments (status, created_at) WHERE status = 'pending';

-- 5. Transactional Outbox (Guaranteed Event Delivery)
CREATE TABLE IF NOT EXISTS outbox_events (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    aggregate_type TEXT NOT NULL,
    aggregate_id TEXT NOT NULL,
    event_type TEXT NOT NULL,
    payload JSONB NOT NULL,
    status TEXT NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'processed', 'failed')),
    attempts INT NOT NULL DEFAULT 0,
    next_retry_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_outbox_pending_retry ON outbox_events (status, next_retry_at ASC) WHERE status = 'pending';

-- 6. Immutable Audit Logs
CREATE TABLE IF NOT EXISTS audit_logs (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    actor_id UUID REFERENCES users(id) ON DELETE SET NULL,
    action TEXT NOT NULL,
    resource_type TEXT NOT NULL,
    resource_id TEXT NOT NULL,
    ip_address TEXT NOT NULL DEFAULT '',
    user_agent TEXT NOT NULL DEFAULT '',
    changes JSONB NOT NULL DEFAULT '{}'::jsonb,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_audit_logs_resource ON audit_logs (resource_type, resource_id, created_at DESC);
CREATE INDEX IF NOT EXISTS idx_audit_logs_created ON audit_logs (created_at DESC);

-- 7. Site Settings (Hero, Company Info, SEO, Social Links)
CREATE TABLE IF NOT EXISTS site_settings (
    key TEXT PRIMARY KEY,
    value JSONB NOT NULL DEFAULT '{}'::jsonb,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TRIGGER trg_site_settings_updated_at
    BEFORE UPDATE ON site_settings
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

-- 8. Case Studies / Projects Portfolio
CREATE TABLE IF NOT EXISTS projects (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    slug TEXT NOT NULL UNIQUE,
    title TEXT NOT NULL,
    client_name TEXT NOT NULL DEFAULT '',
    industry TEXT NOT NULL DEFAULT '',
    summary TEXT NOT NULL,
    challenge TEXT NOT NULL DEFAULT '',
    solution TEXT NOT NULL DEFAULT '',
    outcomes JSONB NOT NULL DEFAULT '[]'::jsonb,
    cover_s3_key TEXT NOT NULL DEFAULT '',
    is_featured BOOLEAN NOT NULL DEFAULT FALSE,
    is_published BOOLEAN NOT NULL DEFAULT TRUE,
    sort_order INT NOT NULL DEFAULT 0,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_projects_published_order ON projects (is_published, is_featured DESC, sort_order ASC);

CREATE TRIGGER trg_projects_updated_at
    BEFORE UPDATE ON projects
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

-- 9. Leadership & Team Members
CREATE TABLE IF NOT EXISTS team_members (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    full_name TEXT NOT NULL,
    role_title TEXT NOT NULL,
    bio TEXT NOT NULL DEFAULT '',
    avatar_s3_key TEXT NOT NULL DEFAULT '',
    linkedin_url TEXT NOT NULL DEFAULT '',
    is_published BOOLEAN NOT NULL DEFAULT TRUE,
    sort_order INT NOT NULL DEFAULT 0,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_team_published_order ON team_members (is_published, sort_order ASC);

CREATE TRIGGER trg_team_members_updated_at
    BEFORE UPDATE ON team_members
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

-- 10. Frequently Asked Questions
CREATE TABLE IF NOT EXISTS faqs (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    category TEXT NOT NULL DEFAULT 'general',
    question TEXT NOT NULL,
    answer TEXT NOT NULL,
    is_published BOOLEAN NOT NULL DEFAULT TRUE,
    sort_order INT NOT NULL DEFAULT 0,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_faqs_published_order ON faqs (is_published, sort_order ASC);

CREATE TRIGGER trg_faqs_updated_at
    BEFORE UPDATE ON faqs
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

-- 11. Investor & Newsletter Subscribers
CREATE TABLE IF NOT EXISTS subscribers (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    email TEXT NOT NULL UNIQUE,
    subscriber_type TEXT NOT NULL DEFAULT 'general' CHECK (subscriber_type IN ('investor', 'founder', 'enterprise', 'general')),
    status TEXT NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'unsubscribed')),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TRIGGER trg_subscribers_updated_at
    BEFORE UPDATE ON subscribers
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

-- 12. Client Onboarding & Business Registration
CREATE TABLE IF NOT EXISTS onboarding_invites (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    token TEXT NOT NULL UNIQUE,
    company_name TEXT NOT NULL DEFAULT '',
    contact_email TEXT NOT NULL DEFAULT '',
    preset_scope JSONB NOT NULL DEFAULT '[]'::jsonb,
    notes TEXT NOT NULL DEFAULT '',
    expires_at TIMESTAMPTZ NOT NULL,
    used_at TIMESTAMPTZ,
    created_by UUID REFERENCES users(id) ON DELETE SET NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_onboarding_invites_token ON onboarding_invites (token);

CREATE TABLE IF NOT EXISTS client_onboardings (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    invite_token TEXT NOT NULL DEFAULT '',
    company_name TEXT NOT NULL,
    industry TEXT NOT NULL DEFAULT '',
    website TEXT NOT NULL DEFAULT '',
    contact_name TEXT NOT NULL,
    contact_email TEXT NOT NULL,
    contact_phone TEXT NOT NULL DEFAULT '',
    location TEXT NOT NULL DEFAULT '',
    project_scope JSONB NOT NULL DEFAULT '[]'::jsonb,
    goals TEXT NOT NULL DEFAULT '',
    timeline TEXT NOT NULL DEFAULT '',
    budget_tier TEXT NOT NULL DEFAULT '',
    marketing_opt_in BOOLEAN NOT NULL DEFAULT FALSE,
    status TEXT NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'reviewing', 'active', 'completed')),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_client_onboardings_status_created ON client_onboardings (status, created_at DESC);
CREATE INDEX IF NOT EXISTS idx_client_onboardings_email ON client_onboardings (contact_email);

CREATE TRIGGER trg_client_onboardings_updated_at
    BEFORE UPDATE ON client_onboardings
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

-- 13. Email Marketing Campaigns
CREATE TABLE IF NOT EXISTS email_campaigns (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    subject TEXT NOT NULL,
    audience_segment TEXT NOT NULL DEFAULT 'all' CHECK (audience_segment IN ('all', 'investor', 'founder', 'enterprise', 'general')),
    headline TEXT NOT NULL,
    body_html TEXT NOT NULL,
    cta_label TEXT NOT NULL DEFAULT '',
    cta_url TEXT NOT NULL DEFAULT '',
    recipient_count INT NOT NULL DEFAULT 0,
    status TEXT NOT NULL DEFAULT 'sent' CHECK (status IN ('draft', 'sent', 'failed')),
    sent_by UUID REFERENCES users(id) ON DELETE SET NULL,
    sent_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_email_campaigns_created ON email_campaigns (created_at DESC);

-- 14. Financials, Invoices & Revenue Tracking
CREATE TABLE IF NOT EXISTS financial_records (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    invoice_number TEXT NOT NULL UNIQUE,
    client_name TEXT NOT NULL,
    description TEXT NOT NULL,
    currency TEXT NOT NULL DEFAULT 'NGN' CHECK (currency IN ('NGN', 'USD', 'GBP', 'EUR')),
    amount_cents BIGINT NOT NULL CHECK (amount_cents >= 0),
    status TEXT NOT NULL DEFAULT 'pending' CHECK (status IN ('paid', 'pending', 'overdue')),
    due_date DATE NOT NULL,
    paid_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_financial_records_status_due ON financial_records (status, due_date DESC);

CREATE TRIGGER trg_financial_records_updated_at
    BEFORE UPDATE ON financial_records
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

-- 15. Live Support & WhatsApp Cloud API Chat
CREATE TABLE IF NOT EXISTS chat_conversations (
    id                UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    visitor_token     TEXT NOT NULL UNIQUE,
    channel           TEXT NOT NULL DEFAULT 'web' CHECK (channel IN ('web', 'whatsapp')),
    whatsapp_wa_id    TEXT NOT NULL DEFAULT '',
    visitor_name      TEXT NOT NULL DEFAULT '',
    visitor_email     TEXT NOT NULL DEFAULT '',
    visitor_phone     TEXT NOT NULL DEFAULT '',
    company_name      TEXT NOT NULL DEFAULT '',
    topic             TEXT NOT NULL DEFAULT '',
    status            TEXT NOT NULL DEFAULT 'bot' CHECK (status IN ('bot', 'open', 'assigned', 'resolved')),
    assigned_admin_id UUID REFERENCES users(id) ON DELETE SET NULL,
    last_message_at   TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    created_at        TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at        TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_chat_conversations_status_last_msg
    ON chat_conversations (status, last_message_at DESC);

CREATE INDEX IF NOT EXISTS idx_chat_conversations_whatsapp_wa_id
    ON chat_conversations (whatsapp_wa_id)
    WHERE whatsapp_wa_id <> '';

CREATE TRIGGER trg_chat_conversations_updated_at
    BEFORE UPDATE ON chat_conversations
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

CREATE TABLE IF NOT EXISTS chat_messages (
    id                  UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    conversation_id     UUID NOT NULL REFERENCES chat_conversations(id) ON DELETE CASCADE,
    sender_type         TEXT NOT NULL CHECK (sender_type IN ('visitor', 'bot', 'agent', 'system')),
    sender_name         TEXT NOT NULL DEFAULT '',
    body                TEXT NOT NULL,
    external_message_id TEXT UNIQUE,
    metadata            JSONB NOT NULL DEFAULT '{}'::jsonb,
    created_at          TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_chat_messages_conversation_created
    ON chat_messages (conversation_id, created_at ASC);

-- 16. Managed Client Platforms (Live Monitoring & Client Transparency Portals)
CREATE TABLE IF NOT EXISTS managed_platforms (
    id                    UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    client_name           TEXT NOT NULL,
    project_id            UUID REFERENCES projects(id) ON DELETE SET NULL,
    base_url              TEXT NOT NULL,
    health_path           TEXT NOT NULL DEFAULT '/healthz',
    probe_interval_sec    INT NOT NULL DEFAULT 60 CHECK (probe_interval_sec >= 15),
    telemetry_secret_hash TEXT NOT NULL DEFAULT '',
    portal_token_hash     TEXT NOT NULL UNIQUE,
    alert_emails          JSONB NOT NULL DEFAULT '[]'::jsonb,
    status                TEXT NOT NULL DEFAULT 'healthy' CHECK (status IN ('healthy', 'degraded', 'down', 'maintenance')),
    last_checked_at       TIMESTAMPTZ,
    last_uptime_pct       NUMERIC(5,2) NOT NULL DEFAULT 100.00,
    ssl_expires_at        TIMESTAMPTZ,
    created_at            TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at            TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TRIGGER trg_managed_platforms_updated_at
    BEFORE UPDATE ON managed_platforms
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

-- 17. Subscription Plans & Client Subscriptions (Paystack + Stripe + Dunning)
CREATE TABLE IF NOT EXISTS subscription_plans (
    id               UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    slug             TEXT NOT NULL UNIQUE,
    name             TEXT NOT NULL,
    currency         TEXT NOT NULL DEFAULT 'NGN' CHECK (currency IN ('NGN', 'USD', 'GBP', 'EUR')),
    amount_cents     BIGINT NOT NULL CHECK (amount_cents >= 0),
    billing_interval TEXT NOT NULL DEFAULT 'monthly' CHECK (billing_interval IN ('monthly', 'quarterly', 'annual')),
    features         JSONB NOT NULL DEFAULT '[]'::jsonb,
    is_active        BOOLEAN NOT NULL DEFAULT TRUE,
    created_at       TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at       TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TRIGGER trg_subscription_plans_updated_at
    BEFORE UPDATE ON subscription_plans
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

CREATE TABLE IF NOT EXISTS client_subscriptions (
    id                       UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    client_name              TEXT NOT NULL,
    client_email             TEXT NOT NULL,
    plan_id                  UUID REFERENCES subscription_plans(id) ON DELETE SET NULL,
    platform_id              UUID REFERENCES managed_platforms(id) ON DELETE SET NULL,
    gateway                  TEXT NOT NULL DEFAULT 'manual' CHECK (gateway IN ('paystack', 'stripe', 'manual')),
    external_subscription_id TEXT NOT NULL DEFAULT '',
    status                   TEXT NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'past_due', 'grace_period', 'paused', 'canceled', 'trialing')),
    dunning_step             INT NOT NULL DEFAULT 0,
    dunning_next_at          TIMESTAMPTZ,
    enabled_features         JSONB NOT NULL DEFAULT '[]'::jsonb,
    current_period_start     TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    current_period_end       TIMESTAMPTZ NOT NULL DEFAULT NOW() + INTERVAL '30 days',
    created_at               TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at               TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_client_subscriptions_status ON client_subscriptions (status, dunning_next_at);
CREATE INDEX IF NOT EXISTS idx_client_subscriptions_email ON client_subscriptions (client_email);

CREATE TRIGGER trg_client_subscriptions_updated_at
    BEFORE UPDATE ON client_subscriptions
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

-- 18. Incident Tickets (Auto-created on Downtime + Auto-Client Comms)
CREATE TABLE IF NOT EXISTS incident_tickets (
    id                 UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    ticket_number      TEXT NOT NULL UNIQUE,
    platform_id        UUID NOT NULL REFERENCES managed_platforms(id) ON DELETE CASCADE,
    severity           TEXT NOT NULL DEFAULT 'P1' CHECK (severity IN ('P1', 'P2', 'P3')),
    status             TEXT NOT NULL DEFAULT 'open' CHECK (status IN ('open', 'investigating', 'resolved')),
    title              TEXT NOT NULL,
    reason             TEXT NOT NULL,
    detected_at        TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    resolved_at        TIMESTAMPTZ,
    client_notified_at TIMESTAMPTZ,
    created_at         TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at         TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_incident_tickets_platform_status ON incident_tickets (platform_id, status, detected_at DESC);

CREATE TRIGGER trg_incident_tickets_updated_at
    BEFORE UPDATE ON incident_tickets
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

-- 19. Behind-the-Scenes Engineering Work Logs (Auto GitHub/Incident + Manual Care Hours)
CREATE TABLE IF NOT EXISTS engineering_work_logs (
    id                UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    platform_id       UUID NOT NULL REFERENCES managed_platforms(id) ON DELETE CASCADE,
    incident_id       UUID REFERENCES incident_tickets(id) ON DELETE SET NULL,
    source            TEXT NOT NULL DEFAULT 'manual' CHECK (source IN ('github_deploy', 'incident_fix', 'manual')),
    category          TEXT NOT NULL DEFAULT 'maintenance' CHECK (category IN ('deployment', 'bugfix', 'security', 'infrastructure', 'optimization', 'maintenance')),
    title             TEXT NOT NULL,
    impact_summary    TEXT NOT NULL,
    hours_spent       NUMERIC(6,2) NOT NULL DEFAULT 0 CHECK (hours_spent >= 0),
    commit_sha        TEXT NOT NULL DEFAULT '',
    performed_by      TEXT NOT NULL DEFAULT '',
    is_client_visible BOOLEAN NOT NULL DEFAULT TRUE,
    created_at        TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_work_logs_platform_created ON engineering_work_logs (platform_id, created_at DESC);

-- 20. Platform Daily Resource & Reliability Rollups
CREATE TABLE IF NOT EXISTS platform_metrics_daily (
    id                UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    platform_id       UUID NOT NULL REFERENCES managed_platforms(id) ON DELETE CASCADE,
    metric_date       DATE NOT NULL,
    uptime_pct        NUMERIC(5,2) NOT NULL DEFAULT 100.00,
    avg_latency_ms    INT NOT NULL DEFAULT 0,
    p95_latency_ms    INT NOT NULL DEFAULT 0,
    checks_total      INT NOT NULL DEFAULT 0,
    checks_failed     INT NOT NULL DEFAULT 0,
    db_storage_mb     NUMERIC(10,2) NOT NULL DEFAULT 0,
    media_storage_mb  NUMERIC(10,2) NOT NULL DEFAULT 0,
    bandwidth_gb      NUMERIC(10,2) NOT NULL DEFAULT 0,
    requests_served   BIGINT NOT NULL DEFAULT 0,
    backups_completed INT NOT NULL DEFAULT 0,
    emails_sent       INT NOT NULL DEFAULT 0,
    tickets_resolved  INT NOT NULL DEFAULT 0,
    engineering_hours NUMERIC(6,2) NOT NULL DEFAULT 0,
    UNIQUE (platform_id, metric_date)
);

-- 21. Client Accountability Reports (Plain-English Value & Usage PDF + Email)
CREATE TABLE IF NOT EXISTS client_reports (
    id           UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    client_name  TEXT NOT NULL,
    client_email TEXT NOT NULL,
    platform_id  UUID NOT NULL REFERENCES managed_platforms(id) ON DELETE CASCADE,
    period_start DATE NOT NULL,
    period_end   DATE NOT NULL,
    summary      JSONB NOT NULL DEFAULT '{}'::jsonb,
    pdf_s3_key   TEXT NOT NULL DEFAULT '',
    sent_at      TIMESTAMPTZ,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_client_reports_platform ON client_reports (platform_id, period_end DESC);

-- Executive Approval Queue (CEO / MD sign-off before sensitive GM/AM actions go live)
CREATE TABLE IF NOT EXISTS approval_requests (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    action_type     TEXT NOT NULL,
    target_type     TEXT NOT NULL DEFAULT '',
    target_id       TEXT NOT NULL DEFAULT '',
    title           TEXT NOT NULL,
    payload         JSONB NOT NULL DEFAULT '{}'::jsonb,
    status          TEXT NOT NULL DEFAULT 'pending'
                    CHECK (status IN ('pending', 'approved', 'rejected')),
    requested_by    UUID REFERENCES users(id) ON DELETE SET NULL,
    reviewed_by     UUID REFERENCES users(id) ON DELETE SET NULL,
    review_note     TEXT NOT NULL DEFAULT '',
    reviewed_at     TIMESTAMPTZ,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_approval_requests_status ON approval_requests (status, created_at DESC);
