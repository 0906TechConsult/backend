-- 000002_add_training_inquiry_type.up.sql
-- Allow 'training' inquiries for corporate & team training requests.

ALTER TABLE inquiries
    DROP CONSTRAINT IF EXISTS inquiries_inquiry_type_check;

ALTER TABLE inquiries
    ADD CONSTRAINT inquiries_inquiry_type_check
    CHECK (inquiry_type IN ('investor', 'founder', 'enterprise_client', 'training', 'general'));
