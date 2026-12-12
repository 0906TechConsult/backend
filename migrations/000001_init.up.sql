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
    role TEXT NOT NULL CHECK (role IN ('admin', 'staff', 'partner')),
    is_active BOOLEAN NOT NULL DEFAULT TRUE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TRIGGER trg_users_updated_at
    BEFORE UPDATE ON users
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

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

-- 12. Initial Client Case Studies (Idempotent Seed)
INSERT INTO projects (
    slug,
    title,
    client_name,
    industry,
    summary,
    challenge,
    solution,
    outcomes,
    cover_s3_key,
    is_featured,
    is_published,
    sort_order
)
VALUES
    (
        'dexta-africa',
        'Modern Real Estate Website, Client Portals & Email Marketing',
        'Dexta Africa',
        'Real Estate',
        'Redeveloped Dexta Africa''s website into a modern, user-centered real estate platform, integrated structured email marketing, and introduced digital portals to simplify client communication and internal workflows.',
        'Prospective property buyers and partners needed a clearer, more trustworthy digital experience, while internal teams spent significant time handling manual client follow-ups and scattered property inquiries.',
        'We redesigned the company website around buyer clarity and mobile speed, integrated automated email marketing journeys, and built dedicated digital portals that connect client requests directly to internal team workflows.',
        '["User-centered real estate website","Integrated email marketing","Client communication portals","Streamlined internal processes"]'::jsonb,
        '/images/studio-team.jpg',
        true,
        true,
        1
    ),
    (
        'claudygod-music-ministry',
        'Official Web Platform, Mobile App & Digital Visibility',
        'ClaudyGod Music & Ministry',
        'Media & Ministry',
        'Built the official website and dedicated mobile application for ClaudyGod Music & Ministry, strengthening digital visibility and connecting their content seamlessly with a global audience.',
        'Audiences across regions needed one dependable home to discover releases, follow ministry updates, and engage on both web and mobile without fragmented links.',
        'We designed and delivered a cohesive web platform paired with a dedicated mobile application, structured content publishing, and search-ready visibility across key digital channels.',
        '["Official web platform launch","Dedicated mobile application","Expanded global digital visibility"]'::jsonb,
        '/images/advisory-session.jpg',
        true,
        true,
        2
    ),
    (
        'wisdom-church',
        'Digital Presence & Connected Member Communication Systems',
        'Wisdom Church',
        'Faith & Community',
        'Elevated Wisdom Church''s digital presence and introduced reliable online communication channels that keep members and newcomers connected throughout the week.',
        'Important announcements, events, and community updates needed a clearer, more accessible online channel so members and first-time visitors could stay informed effortlessly.',
        'We refreshed their digital presence with an approachable web experience, clear visitor pathways, and structured online communication tools built for consistent weekly engagement.',
        '["Modern community web presence","Clearer member communication","Accessible visitor pathways"]'::jsonb,
        '/images/cloud-infrastructure.jpg',
        false,
        true,
        3
    ),
    (
        'merp-services',
        'Custom E-Learning Portal for Structured Digital Training',
        'MERP Services',
        'Corporate Training',
        'Designing and building a tailored E-Learning Portal for MERP Services to support structured course delivery, smooth learner onboarding, and scalable online training.',
        'Delivering structured corporate and professional training online required a dependable portal where learners could enroll, access course materials cleanly, and progress without technical friction.',
        'We are engineering a dedicated E-Learning Portal tailored to MERP Services'' curriculum—combining intuitive learner onboarding, organized course modules, and simple administrative management.',
        '["Custom E-Learning Portal","Smooth learner onboarding","Scalable course delivery"]'::jsonb,
        '/images/workflow-systems.jpg',
        false,
        true,
        4
    )
ON CONFLICT (slug) DO NOTHING;

-- 13. Client Onboarding & Business Registration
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

-- 14. Email Marketing Campaigns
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

-- 15. Financials, Invoices & Revenue Tracking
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
