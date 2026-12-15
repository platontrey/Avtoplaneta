--
-- Name: notifications; Type: TABLE; Schema: -; Owner: -
--

CREATE TABLE IF NOT EXISTS notifications (
    id BIGSERIAL,
    user_id bigint NOT NULL,
    related_id bigint NOT NULL,
    created_at timestamptz NOT NULL,
    read boolean DEFAULT false NOT NULL,
    type varchar(50) NOT NULL,
    message text NOT NULL,
    CONSTRAINT notifications_pkey PRIMARY KEY (id)
);

--
-- Name: idx_notifications_created_at; Type: INDEX; Schema: -; Owner: -
--

CREATE INDEX IF NOT EXISTS idx_notifications_created_at ON notifications (created_at DESC);

--
-- Name: idx_notifications_user_id; Type: INDEX; Schema: -; Owner: -
--

CREATE INDEX IF NOT EXISTS idx_notifications_user_id ON notifications (user_id);
