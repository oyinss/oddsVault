-- Profile photos. Stored in the row because they are a single small square the
-- uploader already resized (the API refuses anything large), and served from a
-- public endpoint keyed by the account name. avatar_updated_at doubles as the
-- cache-busting version.
ALTER TABLE users ADD COLUMN avatar bytea;
ALTER TABLE users ADD COLUMN avatar_mime text;
ALTER TABLE users ADD COLUMN avatar_updated_at timestamptz;
