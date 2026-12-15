--
-- Name: user_status; Type: TABLE; Schema: -; Owner: -
--

CREATE TABLE IF NOT EXISTS user_status (
    id BIGSERIAL,
    user_id bigint NOT NULL,
    last_seen timestamptz NOT NULL,
    is_online boolean DEFAULT false NOT NULL,
    CONSTRAINT user_status_pkey PRIMARY KEY (id),
    CONSTRAINT user_status_user_id_key UNIQUE (user_id)
) WITH (fillfactor = 85);

--
-- Name: idx_user_status_user_id; Type: INDEX; Schema: -; Owner: -
--

CREATE INDEX IF NOT EXISTS idx_user_status_user_id ON user_status (user_id);
