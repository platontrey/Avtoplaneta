--
-- Name: parts; Type: TABLE; Schema: -; Owner: -
--

CREATE TABLE IF NOT EXISTS parts (
    id BIGSERIAL,
    seller_id bigint DEFAULT 0 NOT NULL,
    price double precision DEFAULT 0 NOT NULL,
    created_at timestamptz DEFAULT now() NOT NULL,
    updated_at timestamptz DEFAULT now() NOT NULL,
    deleted_at timestamptz,
    to_delete_at timestamptz,
    quantity integer DEFAULT 0 NOT NULL,
    status boolean DEFAULT false NOT NULL,
    name text DEFAULT '' NOT NULL,
    description text DEFAULT '' NOT NULL,
    category text DEFAULT '' NOT NULL,
    salesman text DEFAULT '' NOT NULL,
    location text DEFAULT '' NOT NULL,
    address text DEFAULT '' NOT NULL,
    brand text DEFAULT '' NOT NULL,
    model text DEFAULT '' NOT NULL,
    photos jsonb DEFAULT '[]',
    vin text DEFAULT '' NOT NULL,
    body_brand text DEFAULT '' NOT NULL,
    engine_brand text DEFAULT '' NOT NULL,
    car_release_date text DEFAULT '' NOT NULL,
    front_rear text DEFAULT '' NOT NULL,
    left_right text DEFAULT '' NOT NULL,
    top_bottom text DEFAULT '' NOT NULL,
    number text DEFAULT '' NOT NULL,
    manufacturer text DEFAULT '' NOT NULL,
    manufacturer_code text DEFAULT '' NOT NULL,
    oem_code text DEFAULT '' NOT NULL,
    color text DEFAULT '' NOT NULL,
    condition text DEFAULT '' NOT NULL,
    supplier_code text DEFAULT '' NOT NULL,
    defect text DEFAULT '' NOT NULL,
    transmission text DEFAULT '' NOT NULL,
    transmission_model text DEFAULT '' NOT NULL,
    drive text DEFAULT '' NOT NULL,
    wear_percentage text DEFAULT '' NOT NULL,
    season text DEFAULT '' NOT NULL,
    diameter text DEFAULT '' NOT NULL,
    width text DEFAULT '' NOT NULL,
    profile text DEFAULT '' NOT NULL,
    tire_quantity text DEFAULT '' NOT NULL,
    drilling text DEFAULT '' NOT NULL,
    "offset" text DEFAULT '' NOT NULL,
    center_hole_diameter text DEFAULT '' NOT NULL,
    tire_model text DEFAULT '' NOT NULL,
    car_release_period text DEFAULT '' NOT NULL,
    CONSTRAINT parts_pkey PRIMARY KEY (id),
    CONSTRAINT chk_parts_price CHECK (price >= 0::double precision),
    CONSTRAINT chk_parts_quantity CHECK (quantity >= '-1'::integer)
) WITH (fillfactor = 90);

--
-- Name: idx_parts_active_id_desc; Type: INDEX; Schema: -; Owner: -
--

CREATE INDEX IF NOT EXISTS idx_parts_active_id_desc ON parts (id DESC) WHERE (deleted_at IS NULL) AND (to_delete_at IS NULL) AND (quantity >= 0);

--
-- Name: idx_parts_address; Type: INDEX; Schema: -; Owner: -
--

CREATE INDEX IF NOT EXISTS idx_parts_address ON parts (address);

--
-- Name: idx_parts_address_trgm; Type: INDEX; Schema: -; Owner: -
--

CREATE INDEX IF NOT EXISTS idx_parts_address_trgm ON parts USING gin (address gin_trgm_ops) WHERE (deleted_at IS NULL);

--
-- Name: idx_parts_body_brand_trgm; Type: INDEX; Schema: -; Owner: -
--

CREATE INDEX IF NOT EXISTS idx_parts_body_brand_trgm ON parts USING gin (body_brand gin_trgm_ops) WHERE (deleted_at IS NULL);

--
-- Name: idx_parts_brand; Type: INDEX; Schema: -; Owner: -
--

CREATE INDEX IF NOT EXISTS idx_parts_brand ON parts (brand);

--
-- Name: idx_parts_brand_trgm; Type: INDEX; Schema: -; Owner: -
--

CREATE INDEX IF NOT EXISTS idx_parts_brand_trgm ON parts USING gin (brand gin_trgm_ops) WHERE (deleted_at IS NULL);

--
-- Name: idx_parts_car_release_date_trgm; Type: INDEX; Schema: -; Owner: -
--

CREATE INDEX IF NOT EXISTS idx_parts_car_release_date_trgm ON parts USING gin (car_release_date gin_trgm_ops) WHERE (deleted_at IS NULL);

--
-- Name: idx_parts_car_release_period_trgm; Type: INDEX; Schema: -; Owner: -
--

CREATE INDEX IF NOT EXISTS idx_parts_car_release_period_trgm ON parts USING gin (car_release_period gin_trgm_ops) WHERE (deleted_at IS NULL);

--
-- Name: idx_parts_category; Type: INDEX; Schema: -; Owner: -
--

CREATE INDEX IF NOT EXISTS idx_parts_category ON parts (category);

--
-- Name: idx_parts_category_trgm; Type: INDEX; Schema: -; Owner: -
--

CREATE INDEX IF NOT EXISTS idx_parts_category_trgm ON parts USING gin (category gin_trgm_ops) WHERE (deleted_at IS NULL);

--
-- Name: idx_parts_center_hole_diameter_trgm; Type: INDEX; Schema: -; Owner: -
--

CREATE INDEX IF NOT EXISTS idx_parts_center_hole_diameter_trgm ON parts USING gin (center_hole_diameter gin_trgm_ops) WHERE (deleted_at IS NULL);

--
-- Name: idx_parts_color_trgm; Type: INDEX; Schema: -; Owner: -
--

CREATE INDEX IF NOT EXISTS idx_parts_color_trgm ON parts USING gin (color gin_trgm_ops) WHERE (deleted_at IS NULL);

--
-- Name: idx_parts_condition_lower_btrim; Type: INDEX; Schema: -; Owner: -
--

CREATE INDEX IF NOT EXISTS idx_parts_condition_lower_btrim ON parts (lower(btrim(condition))) WHERE (deleted_at IS NULL);

--
-- Name: idx_parts_condition_trgm; Type: INDEX; Schema: -; Owner: -
--

CREATE INDEX IF NOT EXISTS idx_parts_condition_trgm ON parts USING gin (condition gin_trgm_ops) WHERE (deleted_at IS NULL);

--
-- Name: idx_parts_created_at; Type: INDEX; Schema: -; Owner: -
--

CREATE INDEX IF NOT EXISTS idx_parts_created_at ON parts (created_at DESC);

--
-- Name: idx_parts_defect_trgm; Type: INDEX; Schema: -; Owner: -
--

CREATE INDEX IF NOT EXISTS idx_parts_defect_trgm ON parts USING gin (defect gin_trgm_ops) WHERE (deleted_at IS NULL);

--
-- Name: idx_parts_deleted_at; Type: INDEX; Schema: -; Owner: -
--

CREATE INDEX IF NOT EXISTS idx_parts_deleted_at ON parts (deleted_at);

--
-- Name: idx_parts_description_trgm; Type: INDEX; Schema: -; Owner: -
--

CREATE INDEX IF NOT EXISTS idx_parts_description_trgm ON parts USING gin (description gin_trgm_ops) WHERE (deleted_at IS NULL);

--
-- Name: idx_parts_diameter_trgm; Type: INDEX; Schema: -; Owner: -
--

CREATE INDEX IF NOT EXISTS idx_parts_diameter_trgm ON parts USING gin (diameter gin_trgm_ops) WHERE (deleted_at IS NULL);

--
-- Name: idx_parts_drilling_trgm; Type: INDEX; Schema: -; Owner: -
--

CREATE INDEX IF NOT EXISTS idx_parts_drilling_trgm ON parts USING gin (drilling gin_trgm_ops) WHERE (deleted_at IS NULL);

--
-- Name: idx_parts_drive_lower_btrim; Type: INDEX; Schema: -; Owner: -
--

CREATE INDEX IF NOT EXISTS idx_parts_drive_lower_btrim ON parts (lower(btrim(drive))) WHERE (deleted_at IS NULL);

--
-- Name: idx_parts_engine_brand_trgm; Type: INDEX; Schema: -; Owner: -
--

CREATE INDEX IF NOT EXISTS idx_parts_engine_brand_trgm ON parts USING gin (engine_brand gin_trgm_ops) WHERE (deleted_at IS NULL);

--
-- Name: idx_parts_front_rear; Type: INDEX; Schema: -; Owner: -
--

CREATE INDEX IF NOT EXISTS idx_parts_front_rear ON parts (front_rear) WHERE (deleted_at IS NULL);

--
-- Name: idx_parts_front_rear_lower_btrim; Type: INDEX; Schema: -; Owner: -
--

CREATE INDEX IF NOT EXISTS idx_parts_front_rear_lower_btrim ON parts (lower(btrim(front_rear))) WHERE (deleted_at IS NULL);

--
-- Name: idx_parts_front_rear_trgm; Type: INDEX; Schema: -; Owner: -
--

CREATE INDEX IF NOT EXISTS idx_parts_front_rear_trgm ON parts USING gin (front_rear gin_trgm_ops) WHERE (deleted_at IS NULL);

--
-- Name: idx_parts_left_right; Type: INDEX; Schema: -; Owner: -
--

CREATE INDEX IF NOT EXISTS idx_parts_left_right ON parts (left_right) WHERE (deleted_at IS NULL);

--
-- Name: idx_parts_left_right_lower_btrim; Type: INDEX; Schema: -; Owner: -
--

CREATE INDEX IF NOT EXISTS idx_parts_left_right_lower_btrim ON parts (lower(btrim(left_right))) WHERE (deleted_at IS NULL);

--
-- Name: idx_parts_left_right_trgm; Type: INDEX; Schema: -; Owner: -
--

CREATE INDEX IF NOT EXISTS idx_parts_left_right_trgm ON parts USING gin (left_right gin_trgm_ops) WHERE (deleted_at IS NULL);

--
-- Name: idx_parts_location; Type: INDEX; Schema: -; Owner: -
--

CREATE INDEX IF NOT EXISTS idx_parts_location ON parts (location);

--
-- Name: idx_parts_location_trgm; Type: INDEX; Schema: -; Owner: -
--

CREATE INDEX IF NOT EXISTS idx_parts_location_trgm ON parts USING gin (location gin_trgm_ops) WHERE (deleted_at IS NULL);

--
-- Name: idx_parts_manufacturer_code_lower_btrim; Type: INDEX; Schema: -; Owner: -
--

CREATE INDEX IF NOT EXISTS idx_parts_manufacturer_code_lower_btrim ON parts (lower(btrim(manufacturer_code))) WHERE (deleted_at IS NULL);

--
-- Name: idx_parts_manufacturer_code_norm; Type: INDEX; Schema: -; Owner: -
--

CREATE INDEX IF NOT EXISTS idx_parts_manufacturer_code_norm ON parts (regexp_replace(lower(manufacturer_code), '[^a-z0-9а-яё]+'::text, ''::text, 'g'::text)) WHERE (deleted_at IS NULL);

--
-- Name: idx_parts_manufacturer_code_trgm; Type: INDEX; Schema: -; Owner: -
--

CREATE INDEX IF NOT EXISTS idx_parts_manufacturer_code_trgm ON parts USING gin (manufacturer_code gin_trgm_ops) WHERE (deleted_at IS NULL);

--
-- Name: idx_parts_manufacturer_trgm; Type: INDEX; Schema: -; Owner: -
--

CREATE INDEX IF NOT EXISTS idx_parts_manufacturer_trgm ON parts USING gin (manufacturer gin_trgm_ops) WHERE (deleted_at IS NULL);

--
-- Name: idx_parts_model; Type: INDEX; Schema: -; Owner: -
--

CREATE INDEX IF NOT EXISTS idx_parts_model ON parts (model);

--
-- Name: idx_parts_model_trgm; Type: INDEX; Schema: -; Owner: -
--

CREATE INDEX IF NOT EXISTS idx_parts_model_trgm ON parts USING gin (model gin_trgm_ops) WHERE (deleted_at IS NULL);

--
-- Name: idx_parts_name_trgm; Type: INDEX; Schema: -; Owner: -
--

CREATE INDEX IF NOT EXISTS idx_parts_name_trgm ON parts USING gin (name gin_trgm_ops) WHERE (deleted_at IS NULL);

--
-- Name: idx_parts_number; Type: INDEX; Schema: -; Owner: -
--

CREATE INDEX IF NOT EXISTS idx_parts_number ON parts (number);

--
-- Name: idx_parts_number_lower_btrim; Type: INDEX; Schema: -; Owner: -
--

CREATE INDEX IF NOT EXISTS idx_parts_number_lower_btrim ON parts (lower(btrim(number))) WHERE (deleted_at IS NULL);

--
-- Name: idx_parts_number_norm; Type: INDEX; Schema: -; Owner: -
--

CREATE INDEX IF NOT EXISTS idx_parts_number_norm ON parts (regexp_replace(lower(number), '[^a-z0-9а-яё]+'::text, ''::text, 'g'::text)) WHERE (deleted_at IS NULL);

--
-- Name: idx_parts_number_trgm; Type: INDEX; Schema: -; Owner: -
--

CREATE INDEX IF NOT EXISTS idx_parts_number_trgm ON parts USING gin (number gin_trgm_ops) WHERE (deleted_at IS NULL);

--
-- Name: idx_parts_oem_code_lower_btrim; Type: INDEX; Schema: -; Owner: -
--

CREATE INDEX IF NOT EXISTS idx_parts_oem_code_lower_btrim ON parts (lower(btrim(oem_code))) WHERE (deleted_at IS NULL);

--
-- Name: idx_parts_oem_code_norm; Type: INDEX; Schema: -; Owner: -
--

CREATE INDEX IF NOT EXISTS idx_parts_oem_code_norm ON parts (regexp_replace(lower(oem_code), '[^a-z0-9а-яё]+'::text, ''::text, 'g'::text)) WHERE (deleted_at IS NULL);

--
-- Name: idx_parts_oem_code_trgm; Type: INDEX; Schema: -; Owner: -
--

CREATE INDEX IF NOT EXISTS idx_parts_oem_code_trgm ON parts USING gin (oem_code gin_trgm_ops) WHERE (deleted_at IS NULL);

--
-- Name: idx_parts_offset_trgm; Type: INDEX; Schema: -; Owner: -
--

CREATE INDEX IF NOT EXISTS idx_parts_offset_trgm ON parts USING gin ("offset" gin_trgm_ops) WHERE (deleted_at IS NULL);

--
-- Name: idx_parts_photos; Type: INDEX; Schema: -; Owner: -
--

CREATE INDEX IF NOT EXISTS idx_parts_photos ON parts USING gin (photos);

--
-- Name: idx_parts_price; Type: INDEX; Schema: -; Owner: -
--

CREATE INDEX IF NOT EXISTS idx_parts_price ON parts (price);

--
-- Name: idx_parts_profile_trgm; Type: INDEX; Schema: -; Owner: -
--

CREATE INDEX IF NOT EXISTS idx_parts_profile_trgm ON parts USING gin (profile gin_trgm_ops) WHERE (deleted_at IS NULL);

--
-- Name: idx_parts_quantity; Type: INDEX; Schema: -; Owner: -
--

CREATE INDEX IF NOT EXISTS idx_parts_quantity ON parts (quantity);

--
-- Name: idx_parts_salesman; Type: INDEX; Schema: -; Owner: -
--

CREATE INDEX IF NOT EXISTS idx_parts_salesman ON parts (salesman);

--
-- Name: idx_parts_salesman_trgm; Type: INDEX; Schema: -; Owner: -
--

CREATE INDEX IF NOT EXISTS idx_parts_salesman_trgm ON parts USING gin (salesman gin_trgm_ops) WHERE (deleted_at IS NULL);

--
-- Name: idx_parts_season_trgm; Type: INDEX; Schema: -; Owner: -
--

CREATE INDEX IF NOT EXISTS idx_parts_season_trgm ON parts USING gin (season gin_trgm_ops) WHERE (deleted_at IS NULL);

--
-- Name: idx_parts_seller_id; Type: INDEX; Schema: -; Owner: -
--

CREATE INDEX IF NOT EXISTS idx_parts_seller_id ON parts (seller_id) WHERE (deleted_at IS NULL);

--
-- Name: idx_parts_status; Type: INDEX; Schema: -; Owner: -
--

CREATE INDEX IF NOT EXISTS idx_parts_status ON parts (status);

--
-- Name: idx_parts_supplier_code; Type: INDEX; Schema: -; Owner: -
--

CREATE INDEX IF NOT EXISTS idx_parts_supplier_code ON parts (supplier_code);

--
-- Name: idx_parts_supplier_code_btrim; Type: INDEX; Schema: -; Owner: -
--

CREATE INDEX IF NOT EXISTS idx_parts_supplier_code_btrim ON parts (btrim(supplier_code)) WHERE (supplier_code IS NOT NULL) AND (btrim(supplier_code) <> ''::text);

--
-- Name: idx_parts_supplier_code_lower_btrim; Type: INDEX; Schema: -; Owner: -
--

CREATE INDEX IF NOT EXISTS idx_parts_supplier_code_lower_btrim ON parts (lower(btrim(supplier_code))) WHERE (deleted_at IS NULL);

--
-- Name: idx_parts_supplier_code_trgm; Type: INDEX; Schema: -; Owner: -
--

CREATE INDEX IF NOT EXISTS idx_parts_supplier_code_trgm ON parts USING gin (supplier_code gin_trgm_ops) WHERE (deleted_at IS NULL);

--
-- Name: idx_parts_tire_model_trgm; Type: INDEX; Schema: -; Owner: -
--

CREATE INDEX IF NOT EXISTS idx_parts_tire_model_trgm ON parts USING gin (tire_model gin_trgm_ops) WHERE (deleted_at IS NULL);

--
-- Name: idx_parts_tire_quantity_trgm; Type: INDEX; Schema: -; Owner: -
--

CREATE INDEX IF NOT EXISTS idx_parts_tire_quantity_trgm ON parts USING gin (tire_quantity gin_trgm_ops) WHERE (deleted_at IS NULL);

--
-- Name: idx_parts_to_delete_at; Type: INDEX; Schema: -; Owner: -
--

CREATE INDEX IF NOT EXISTS idx_parts_to_delete_at ON parts (to_delete_at) WHERE (to_delete_at IS NULL);

--
-- Name: idx_parts_top_bottom; Type: INDEX; Schema: -; Owner: -
--

CREATE INDEX IF NOT EXISTS idx_parts_top_bottom ON parts (top_bottom) WHERE (deleted_at IS NULL);

--
-- Name: idx_parts_top_bottom_lower_btrim; Type: INDEX; Schema: -; Owner: -
--

CREATE INDEX IF NOT EXISTS idx_parts_top_bottom_lower_btrim ON parts (lower(btrim(top_bottom))) WHERE (deleted_at IS NULL);

--
-- Name: idx_parts_top_bottom_trgm; Type: INDEX; Schema: -; Owner: -
--

CREATE INDEX IF NOT EXISTS idx_parts_top_bottom_trgm ON parts USING gin (top_bottom gin_trgm_ops) WHERE (deleted_at IS NULL);

--
-- Name: idx_parts_transmission_lower_btrim; Type: INDEX; Schema: -; Owner: -
--

CREATE INDEX IF NOT EXISTS idx_parts_transmission_lower_btrim ON parts (lower(btrim(transmission))) WHERE (deleted_at IS NULL);

--
-- Name: idx_parts_transmission_model_trgm; Type: INDEX; Schema: -; Owner: -
--

CREATE INDEX IF NOT EXISTS idx_parts_transmission_model_trgm ON parts USING gin (transmission_model gin_trgm_ops) WHERE (deleted_at IS NULL);

--
-- Name: idx_parts_updated_at_alive; Type: INDEX; Schema: -; Owner: -
--

CREATE INDEX IF NOT EXISTS idx_parts_updated_at_alive ON parts (updated_at DESC) WHERE (deleted_at IS NULL);

--
-- Name: idx_parts_vin_trgm; Type: INDEX; Schema: -; Owner: -
--

CREATE INDEX IF NOT EXISTS idx_parts_vin_trgm ON parts USING gin (vin gin_trgm_ops) WHERE (deleted_at IS NULL);

--
-- Name: idx_parts_wear_percentage_trgm; Type: INDEX; Schema: -; Owner: -
--

CREATE INDEX IF NOT EXISTS idx_parts_wear_percentage_trgm ON parts USING gin (wear_percentage gin_trgm_ops) WHERE (deleted_at IS NULL);

--
-- Name: idx_parts_width_trgm; Type: INDEX; Schema: -; Owner: -
--

CREATE INDEX IF NOT EXISTS idx_parts_width_trgm ON parts USING gin (width gin_trgm_ops) WHERE (deleted_at IS NULL);

--
-- Name: idx_parts_zero_batches; Type: INDEX; Schema: -; Owner: -
--

CREATE INDEX IF NOT EXISTS idx_parts_zero_batches ON parts (created_at DESC, supplier_code, brand, model, car_release_date, vin) WHERE (quantity = 0) AND (to_delete_at IS NULL) AND (deleted_at IS NULL);

--
-- Name: trg_parts_sync_number; Type: TRIGGER; Schema: -; Owner: -
--

CREATE OR REPLACE TRIGGER trg_parts_sync_number
    BEFORE INSERT OR UPDATE ON parts
    FOR EACH ROW
    EXECUTE FUNCTION set_part_number_from_id();
