--
-- Name: reactions; Type: TABLE; Schema: -; Owner: -
--

CREATE TABLE IF NOT EXISTS reactions (
    id BIGSERIAL,
    message_id bigint NOT NULL,
    user_id bigint NOT NULL,
    emoji varchar(50) NOT NULL,
    CONSTRAINT reactions_pkey PRIMARY KEY (id)
);

--
-- Name: idx_reactions_message_id; Type: INDEX; Schema: -; Owner: -
--

CREATE INDEX IF NOT EXISTS idx_reactions_message_id ON reactions (message_id);

--
-- Name: idx_reactions_unique; Type: INDEX; Schema: -; Owner: -
--

CREATE UNIQUE INDEX IF NOT EXISTS idx_reactions_unique ON reactions (message_id, user_id, emoji);
