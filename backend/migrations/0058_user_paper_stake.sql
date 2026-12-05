-- A paper pick carries no stake, but a person wants to read their record as if
-- they had staked a flat amount on each one. The amount belongs to the account
-- so it follows them across devices; 1000 is the starting default and remains
-- the value until they change it.
ALTER TABLE users
    ADD COLUMN paper_stake numeric(12, 2) NOT NULL DEFAULT 1000
        CHECK (paper_stake > 0 AND paper_stake <= 1000000);
