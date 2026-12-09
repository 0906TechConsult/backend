-- 000002_seed_services.down.sql
DELETE FROM services WHERE slug IN ('enterprise-architecture', 'ai-data-platforms', 'fractional-cto-advisory');
