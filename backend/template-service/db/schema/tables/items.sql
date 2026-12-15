--
-- Name: items; Type: TABLE; Schema: -; Owner: -
--

CREATE TABLE IF NOT EXISTS items (
    id BIGSERIAL,
    created_at timestamptz DEFAULT now() NOT NULL,
    updated_at timestamptz DEFAULT now() NOT NULL,
    deleted_at timestamptz,
    status varchar(50) DEFAULT 'active' NOT NULL,
    name varchar(255) NOT NULL,
    description text DEFAULT '' NOT NULL,
    metadata jsonb DEFAULT '{}' NOT NULL,
    CONSTRAINT items_pkey PRIMARY KEY (id)
) WITH (fillfactor = 85);

--
-- Name: idx_items_active; Type: INDEX; Schema: -; Owner: -
--

CREATE INDEX IF NOT EXISTS idx_items_active ON items (id) WHERE (deleted_at IS NULL);

--
-- Name: idx_items_active_created_id; Type: INDEX; Schema: -; Owner: -
--

CREATE INDEX IF NOT EXISTS idx_items_active_created_id ON items (created_at DESC, id DESC) WHERE (deleted_at IS NULL);

--
-- Name: idx_items_created_at; Type: INDEX; Schema: -; Owner: -
--

CREATE INDEX IF NOT EXISTS idx_items_created_at ON items (created_at DESC);

--
-- Name: idx_items_status; Type: INDEX; Schema: -; Owner: -
--

CREATE INDEX IF NOT EXISTS idx_items_status ON items (status);
