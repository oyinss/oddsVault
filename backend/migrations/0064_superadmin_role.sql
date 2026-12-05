-- Add a superadmin role. Only the designated owner account should hold it;
-- the upload/journal admin surface is restricted to superadmins.
ALTER TABLE users DROP CONSTRAINT IF EXISTS users_role_check;
ALTER TABLE users ADD CONSTRAINT users_role_check
    CHECK (role IN ('member', 'admin', 'superadmin'));

UPDATE users
SET role = 'superadmin', updated_at = now()
WHERE lower(username) = 'oyins';
