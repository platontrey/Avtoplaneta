--
-- Name: order_items; Type: TABLE; Schema: -; Owner: -
--

CREATE TABLE IF NOT EXISTS order_items (
    id BIGSERIAL,
    order_id bigint NOT NULL,
    part_id bigint NOT NULL,
    price double precision NOT NULL,
    quantity integer NOT NULL,
    part_name_snapshot text DEFAULT '' NOT NULL,
    CONSTRAINT order_items_pkey PRIMARY KEY (id)
);

--
-- Name: idx_order_items_order_id; Type: INDEX; Schema: -; Owner: -
--

CREATE INDEX IF NOT EXISTS idx_order_items_order_id ON order_items (order_id);

--
-- Name: idx_order_items_part_id; Type: INDEX; Schema: -; Owner: -
--

CREATE INDEX IF NOT EXISTS idx_order_items_part_id ON order_items (part_id);
