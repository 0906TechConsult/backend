-- 000002_seed_services.up.sql
INSERT INTO services (slug, title, summary, deliverables, is_published, sort_order)
VALUES
  (
    'enterprise-architecture',
    'Enterprise Backend & Cloud Architecture',
    'High-throughput Go microservices, PostgreSQL data modeling, Redis synchronization, and zero-downtime cloud deployments.',
    '["System Architecture Blueprint", "Go & PostgreSQL Core", "CI/CD & Observability"]'::jsonb,
    TRUE,
    1
  ),
  (
    'ai-data-platforms',
    'AI & Data Engineering Platforms',
    'Production data pipelines, vector & event-driven synchronization, and secure enterprise API integrations.',
    '["Event-Driven Pipelines", "Security & Compliance Controls", "SLA Monitoring"]'::jsonb,
    TRUE,
    2
  ),
  (
    'fractional-cto-advisory',
    'Technical Due Diligence & Advisory',
    'Architecture audits, scalability roadmaps, and engineering leadership for founders and institutional investors.',
    '["Architecture Audit", "Scalability & Cost Review", "Executive Roadmap"]'::jsonb,
    TRUE,
    3
  )
ON CONFLICT (slug) DO NOTHING;
