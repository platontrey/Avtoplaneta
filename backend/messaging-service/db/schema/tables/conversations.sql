--
-- Name: conversations; Type: TABLE; Schema: -; Owner: -
--

CREATE TABLE IF NOT EXISTS conversations (
    id BIGSERIAL,
    created_at timestamptz NOT NULL,
    last_message_at timestamptz NOT NULL,
    title varchar(255) DEFAULT '' NOT NULL,
    last_message text DEFAULT '' NOT NULL,
    participants bigint[] NOT NULL,
    CONSTRAINT conversations_pkey PRIMARY KEY (id)
);

--
-- Name: idx_conversations_participants; Type: INDEX; Schema: -; Owner: -
--

CREATE INDEX IF NOT EXISTS idx_conversations_participants ON conversations USING gin (participants);
