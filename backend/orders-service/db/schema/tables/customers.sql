--
-- Name: customers; Type: TABLE; Schema: -; Owner: -
--

CREATE TABLE IF NOT EXISTS customers (
    id BIGSERIAL,
    discount_percent double precision DEFAULT 0 NOT NULL,
    created_at timestamptz DEFAULT now() NOT NULL,
    updated_at timestamptz DEFAULT now() NOT NULL,
    category varchar(32) DEFAULT 'regular' NOT NULL,
    name text DEFAULT '' NOT NULL,
    phone varchar(64) DEFAULT '' NOT NULL,
    city text DEFAULT '' NOT NULL,
    preferred_tk text DEFAULT '' NOT NULL,
    passport_or_inn text DEFAULT '' NOT NULL,
    notes text DEFAULT '' NOT NULL,
    CONSTRAINT customers_pkey PRIMARY KEY (id)
);

--
-- Name: idx_customers_category; Type: INDEX; Schema: -; Owner: -
--

CREATE INDEX IF NOT EXISTS idx_customers_category ON customers (category);

--
-- Name: idx_customers_name; Type: INDEX; Schema: -; Owner: -
--

CREATE INDEX IF NOT EXISTS idx_customers_name ON customers (name);

--
-- Name: idx_customers_phone; Type: INDEX; Schema: -; Owner: -
--

CREATE INDEX IF NOT EXISTS idx_customers_phone ON customers (phone);

--
-- Name: idx_customers_unique_phone; Type: INDEX; Schema: -; Owner: -
--

CREATE UNIQUE INDEX IF NOT EXISTS idx_customers_unique_phone ON customers (TRIM(BOTH FROM phone)) WHERE (phone IS NOT NULL) AND (TRIM(BOTH FROM phone) <> ''::text);
