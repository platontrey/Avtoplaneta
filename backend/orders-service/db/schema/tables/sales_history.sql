--
-- Name: sales_history; Type: TABLE; Schema: -; Owner: -
--

CREATE TABLE IF NOT EXISTS sales_history (
    id BIGSERIAL,
    sales double precision NOT NULL,
    created_at timestamptz DEFAULT now() NOT NULL,
    month varchar(7) NOT NULL,
    CONSTRAINT sales_history_pkey PRIMARY KEY (id)
);

--
-- Name: idx_sales_history_created_at; Type: INDEX; Schema: -; Owner: -
--

CREATE INDEX IF NOT EXISTS idx_sales_history_created_at ON sales_history (created_at DESC);
