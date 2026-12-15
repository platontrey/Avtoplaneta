--
-- Name: users; Type: TABLE; Schema: -; Owner: -
--

CREATE TABLE IF NOT EXISTS users (
    id BIGSERIAL,
    email text DEFAULT '',
    name text DEFAULT '' NOT NULL,
    initials text DEFAULT '' NOT NULL,
    inn text DEFAULT '' NOT NULL,
    provider text DEFAULT 'local' NOT NULL,
    role text DEFAULT 'operator' NOT NULL,
    password text DEFAULT '' NOT NULL,
    username text DEFAULT '' NOT NULL,
    avatar_url text DEFAULT '' NOT NULL,
    token_version bigint DEFAULT 1 NOT NULL,
    CONSTRAINT users_pkey PRIMARY KEY (id)
) WITH (fillfactor = 90);

--
-- Name: idx_users_email_lower; Type: INDEX; Schema: -; Owner: -
--

CREATE UNIQUE INDEX IF NOT EXISTS idx_users_email_lower ON users (lower(TRIM(BOTH FROM email))) WHERE (email IS NOT NULL) AND (email <> ''::text);

--
-- Name: idx_users_username_lower; Type: INDEX; Schema: -; Owner: -
--

CREATE UNIQUE INDEX IF NOT EXISTS idx_users_username_lower ON users (lower(TRIM(BOTH FROM username))) WHERE (username <> ''::text);
