--
-- Name: warehouse_shelves; Type: TABLE; Schema: -; Owner: -
--

CREATE TABLE IF NOT EXISTS warehouse_shelves (
    id BIGSERIAL,
    name text NOT NULL,
    created_at timestamptz DEFAULT now() NOT NULL,
    CONSTRAINT warehouse_shelves_pkey PRIMARY KEY (id)
);

--
-- Name: idx_warehouse_shelves_name_btrim; Type: INDEX; Schema: -; Owner: -
--

CREATE UNIQUE INDEX IF NOT EXISTS idx_warehouse_shelves_name_btrim ON warehouse_shelves (lower(btrim(name)));
