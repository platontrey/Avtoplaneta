--
-- Name: orders; Type: TABLE; Schema: -; Owner: -
--

CREATE TABLE IF NOT EXISTS orders (
    id BIGSERIAL,
    customer_id bigint NOT NULL,
    seller_id bigint NOT NULL,
    part_id bigint NOT NULL,
    created_at timestamptz DEFAULT now() NOT NULL,
    auto_deleted boolean DEFAULT false NOT NULL,
    status varchar(50) DEFAULT 'red' NOT NULL,
    seller varchar(255) DEFAULT '' NOT NULL,
    part text DEFAULT '' NOT NULL,
    location text DEFAULT '' NOT NULL,
    buyer_number text DEFAULT '' NOT NULL,
    status_text text DEFAULT '' NOT NULL,
    order_number text DEFAULT '' NOT NULL,
    source varchar(50) DEFAULT '' NOT NULL,
    payment_status varchar(50) DEFAULT 'unpaid' NOT NULL,
    warehouse_status varchar(50) DEFAULT 'inspecting' NOT NULL,
    delivery_method varchar(50) DEFAULT 'pickup' NOT NULL,
    transport_company text DEFAULT '' NOT NULL,
    tracking_number text DEFAULT '' NOT NULL,
    notes text DEFAULT '' NOT NULL,
    discount double precision DEFAULT 0 NOT NULL,
    completed_at timestamptz,
    updated_at timestamptz DEFAULT now() NOT NULL,
    CONSTRAINT orders_pkey PRIMARY KEY (id)
) WITH (fillfactor = 90);

--
-- Name: idx_orders_auto_deleted; Type: INDEX; Schema: -; Owner: -
--

CREATE INDEX IF NOT EXISTS idx_orders_auto_deleted ON orders (auto_deleted);

--
-- Name: idx_orders_completed_at; Type: INDEX; Schema: -; Owner: -
--

CREATE INDEX IF NOT EXISTS idx_orders_completed_at ON orders (completed_at DESC);

--
-- Name: idx_orders_created_at; Type: INDEX; Schema: -; Owner: -
--

CREATE INDEX IF NOT EXISTS idx_orders_created_at ON orders (created_at DESC);

--
-- Name: idx_orders_customer_id; Type: INDEX; Schema: -; Owner: -
--

CREATE INDEX IF NOT EXISTS idx_orders_customer_id ON orders (customer_id);

--
-- Name: idx_orders_payment_status; Type: INDEX; Schema: -; Owner: -
--

CREATE INDEX IF NOT EXISTS idx_orders_payment_status ON orders (payment_status);

--
-- Name: idx_orders_status; Type: INDEX; Schema: -; Owner: -
--

CREATE INDEX IF NOT EXISTS idx_orders_status ON orders (status);

--
-- Name: idx_orders_warehouse_status; Type: INDEX; Schema: -; Owner: -
--

CREATE INDEX IF NOT EXISTS idx_orders_warehouse_status ON orders (warehouse_status);
