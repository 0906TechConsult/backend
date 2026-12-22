-- 000003_rbac_signup.down.sql
DROP TABLE IF EXISTS staff_invites;

ALTER TABLE users DROP CONSTRAINT IF EXISTS users_role_check;
ALTER TABLE users ADD CONSTRAINT users_role_check
    CHECK (role IN ('admin', 'staff', 'partner'));
