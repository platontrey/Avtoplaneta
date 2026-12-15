--
-- Name: mentions; Type: TABLE; Schema: -; Owner: -
--

CREATE TABLE IF NOT EXISTS mentions (
    id BIGSERIAL,
    message_id bigint NOT NULL,
    resource_id bigint NOT NULL,
    type varchar(50) NOT NULL,
    text text NOT NULL,
    CONSTRAINT mentions_pkey PRIMARY KEY (id)
);

--
-- Name: idx_mentions_message_id; Type: INDEX; Schema: -; Owner: -
--

CREATE INDEX IF NOT EXISTS idx_mentions_message_id ON mentions (message_id);
