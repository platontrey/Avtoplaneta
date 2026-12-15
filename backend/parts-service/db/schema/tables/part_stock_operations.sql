--
-- Name: part_stock_operations; Type: TABLE; Schema: -; Owner: -
--

CREATE TABLE IF NOT EXISTS part_stock_operations (
    id BIGSERIAL,
    part_id bigint NOT NULL,
    created_at timestamptz DEFAULT now() NOT NULL,
    amount integer NOT NULL,
    operation_id text NOT NULL,
    operation_type text NOT NULL,
    CONSTRAINT part_stock_operations_pkey PRIMARY KEY (id),
    CONSTRAINT uq_part_stock_operation UNIQUE (operation_id, part_id, operation_type)
);

--
-- Name: idx_part_stock_operations_op_id; Type: INDEX; Schema: -; Owner: -
--

CREATE INDEX IF NOT EXISTS idx_part_stock_operations_op_id ON part_stock_operations (operation_id);
