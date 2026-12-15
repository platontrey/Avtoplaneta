--
-- Name: messages; Type: TABLE; Schema: -; Owner: -
--

CREATE TABLE IF NOT EXISTS messages (
    id BIGSERIAL,
    conversation_id bigint NOT NULL,
    sender_id bigint NOT NULL,
    created_at timestamptz NOT NULL,
    message_type varchar(50) DEFAULT 'text' NOT NULL,
    voice_url text DEFAULT '' NOT NULL,
    content text DEFAULT '' NOT NULL,
    read_by bigint[] DEFAULT '{}'::bigint[] NOT NULL,
    attachments text[] DEFAULT '{}' NOT NULL,
    search_vector tsvector,
    CONSTRAINT messages_pkey PRIMARY KEY (id)
) WITH (fillfactor = 85);

--
-- Name: idx_messages_content_trgm; Type: INDEX; Schema: -; Owner: -
--

CREATE INDEX IF NOT EXISTS idx_messages_content_trgm ON messages USING gin (content gin_trgm_ops);

--
-- Name: idx_messages_conv_created; Type: INDEX; Schema: -; Owner: -
--

CREATE INDEX IF NOT EXISTS idx_messages_conv_created ON messages (conversation_id, id DESC);

--
-- Name: idx_messages_conversation_id; Type: INDEX; Schema: -; Owner: -
--

CREATE INDEX IF NOT EXISTS idx_messages_conversation_id ON messages (conversation_id);

--
-- Name: idx_messages_created_at; Type: INDEX; Schema: -; Owner: -
--

CREATE INDEX IF NOT EXISTS idx_messages_created_at ON messages (created_at DESC);

--
-- Name: idx_messages_read_by; Type: INDEX; Schema: -; Owner: -
--

CREATE INDEX IF NOT EXISTS idx_messages_read_by ON messages USING gin (read_by);

--
-- Name: idx_messages_search; Type: INDEX; Schema: -; Owner: -
--

CREATE INDEX IF NOT EXISTS idx_messages_search ON messages USING gin (search_vector);

--
-- Name: idx_messages_sender_id; Type: INDEX; Schema: -; Owner: -
--

CREATE INDEX IF NOT EXISTS idx_messages_sender_id ON messages (sender_id);

--
-- Name: tsvectorupdate; Type: TRIGGER; Schema: -; Owner: -
--

CREATE OR REPLACE TRIGGER tsvectorupdate
    BEFORE INSERT OR UPDATE ON messages
    FOR EACH ROW
    EXECUTE FUNCTION messages_search_vector_trigger();
