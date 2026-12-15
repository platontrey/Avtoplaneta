--
-- Name: processed_order_earnings; Type: TABLE; Schema: -; Owner: -
--

CREATE TABLE IF NOT EXISTS processed_order_earnings (
    order_id bigint,
    amount double precision NOT NULL,
    processed_at timestamptz DEFAULT now() NOT NULL,
    reversed_at timestamptz,
    CONSTRAINT processed_order_earnings_pkey PRIMARY KEY (order_id)
) WITH (fillfactor = 85);

--
-- Name: idx_processed_order_earnings_active; Type: INDEX; Schema: -; Owner: -
--

CREATE INDEX IF NOT EXISTS idx_processed_order_earnings_active ON processed_order_earnings (processed_at) WHERE (reversed_at IS NULL);
