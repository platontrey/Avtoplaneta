--
-- Name: user_activity_logs; Type: TABLE; Schema: -; Owner: -
--

CREATE TABLE IF NOT EXISTS user_activity_logs (
    id BIGSERIAL,
    user_id bigint NOT NULL,
    resource_id bigint,
    created_at timestamptz DEFAULT now() NOT NULL,
    action text NOT NULL,
    resource_type text NOT NULL,
    user_name text NOT NULL,
    user_email text NOT NULL,
    details text,
    ip_address text,
    user_agent text,
    CONSTRAINT user_activity_logs_pkey PRIMARY KEY (id)
);

--
-- Name: idx_user_activity_logs_action; Type: INDEX; Schema: -; Owner: -
--

CREATE INDEX IF NOT EXISTS idx_user_activity_logs_action ON user_activity_logs (action);

--
-- Name: idx_user_activity_logs_created_at; Type: INDEX; Schema: -; Owner: -
--

CREATE INDEX IF NOT EXISTS idx_user_activity_logs_created_at ON user_activity_logs (created_at DESC);

--
-- Name: idx_user_activity_logs_created_at_brin; Type: INDEX; Schema: -; Owner: -
--

CREATE INDEX IF NOT EXISTS idx_user_activity_logs_created_at_brin ON user_activity_logs USING brin (created_at);

--
-- Name: idx_user_activity_logs_created_at_id_desc; Type: INDEX; Schema: -; Owner: -
--

CREATE INDEX IF NOT EXISTS idx_user_activity_logs_created_at_id_desc ON user_activity_logs (created_at DESC, id DESC);

--
-- Name: idx_user_activity_logs_resource_type; Type: INDEX; Schema: -; Owner: -
--

CREATE INDEX IF NOT EXISTS idx_user_activity_logs_resource_type ON user_activity_logs (resource_type);

--
-- Name: idx_user_activity_logs_user_id; Type: INDEX; Schema: -; Owner: -
--

CREATE INDEX IF NOT EXISTS idx_user_activity_logs_user_id ON user_activity_logs (user_id);
