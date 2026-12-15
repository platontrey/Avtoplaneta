--
-- Name: earnings; Type: TABLE; Schema: -; Owner: -
--

CREATE TABLE IF NOT EXISTS earnings (
    id BIGSERIAL,
    total_amount double precision DEFAULT 0 NOT NULL,
    updated_at timestamptz DEFAULT now() NOT NULL,
    CONSTRAINT earnings_pkey PRIMARY KEY (id),
    CONSTRAINT earnings_single_row_check CHECK (id = 1)
) WITH (fillfactor = 85);
