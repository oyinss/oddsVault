-- People who record bets and paper picks. The attribution strings already in
-- use (emife, oyins) become real rows first, so a profile can hang off them
-- without rewriting any history. A row may exist without a password: those are
-- attribution-only identities that cannot sign in.
CREATE TABLE users (
    id            bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    username      text NOT NULL,
    email         text,
    display_name  text NOT NULL,
    password_hash text,
    role          text NOT NULL DEFAULT 'member',
    is_active     boolean NOT NULL DEFAULT true,
    created_at    timestamptz NOT NULL DEFAULT now(),
    updated_at    timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT users_username_key UNIQUE (username),
    CONSTRAINT users_email_key UNIQUE (email),
    CONSTRAINT users_username_check CHECK (username ~ '^[a-z0-9_-]{2,32}$'),
    CONSTRAINT users_role_check CHECK (role IN ('member', 'admin'))
);

CREATE UNIQUE INDEX users_email_lower_idx ON users (lower(email)) WHERE email IS NOT NULL;

CREATE TABLE user_sessions (
    id           bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    user_id      bigint NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    token_hash   text NOT NULL,
    created_at   timestamptz NOT NULL DEFAULT now(),
    last_seen_at timestamptz NOT NULL DEFAULT now(),
    expires_at   timestamptz NOT NULL,
    user_agent   text,
    CONSTRAINT user_sessions_token_key UNIQUE (token_hash)
);

CREATE INDEX user_sessions_user_idx ON user_sessions (user_id, expires_at DESC);

-- The identities that already exist in the journal. Emife and paper stay
-- password-less until a person claims them; oyins is the account being set up.
INSERT INTO users (username, display_name) VALUES
    ('emife', 'Emife'),
    ('oyins', 'Oyins'),
    ('paper', 'Paper')
ON CONFLICT (username) DO NOTHING;

UPDATE users SET email = 'oyinbra@gmail.com' WHERE username = 'oyins' AND email IS NULL;
