--
-- Name: outbox_events; Type: TABLE; Schema: -; Owner: -
--

CREATE TABLE IF NOT EXISTS outbox_events (
    id BIGSERIAL,
    aggregate_id bigint NOT NULL,
    created_at timestamptz DEFAULT now() NOT NULL,
    processed_at timestamptz,
    retry_count integer DEFAULT 0 NOT NULL,
    status varchar(32) DEFAULT 'pending' NOT NULL,
    aggregate_type varchar(64) DEFAULT 'order' NOT NULL,
    event_type varchar(64) NOT NULL,
    payload jsonb DEFAULT '{}' NOT NULL,
    last_error text,
    locked_until timestamptz,
    next_retry_at timestamptz,
    CONSTRAINT outbox_events_pkey PRIMARY KEY (id)
) WITH (
    fillfactor = 85,
    autovacuum_vacuum_threshold = 100,
    autovacuum_vacuum_scale_factor = 0.01
);

--
-- Name: idx_orders_outbox_aggregate; Type: INDEX; Schema: -; Owner: -
--

CREATE INDEX IF NOT EXISTS idx_orders_outbox_aggregate ON outbox_events (aggregate_type, aggregate_id);

--
-- Name: idx_orders_outbox_claimable; Type: INDEX; Schema: -; Owner: -
--

CREATE INDEX IF NOT EXISTS idx_orders_outbox_claimable ON outbox_events (status, next_retry_at, locked_until, id) WHERE (status)::text IN ('pending'::character varying, 'processing'::character varying);

--
-- Name: idx_orders_outbox_pending; Type: INDEX; Schema: -; Owner: -
--

CREATE INDEX IF NOT EXISTS idx_orders_outbox_pending ON outbox_events (status, created_at) WHERE ((status)::text = 'pending'::text);

--
-- Name: trigger_notify_orders_outbox; Type: TRIGGER; Schema: -; Owner: -
--

CREATE OR REPLACE TRIGGER trigger_notify_orders_outbox
    AFTER INSERT ON outbox_events
    FOR EACH ROW
    EXECUTE FUNCTION notify_orders_outbox_event();
