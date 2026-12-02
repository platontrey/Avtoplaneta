-- 1. Удаление 3 дублирующих индексов таблицы parts
DROP INDEX IF EXISTS idx_parts_id_orders;
DROP INDEX IF EXISTS idx_parts_photos_gin;
DROP INDEX IF EXISTS idx_parts_quantity_orders;

-- 2. Частичный индекс для мгновенного вывода актуальной витрины (ORDER BY id DESC) и COUNT(*) без Seq Scan
CREATE INDEX IF NOT EXISTS idx_parts_active_id_desc
    ON parts (id DESC)
    WHERE deleted_at IS NULL AND to_delete_at IS NULL AND quantity >= 0;

-- 3. Триграммные GIN-индексы для fallback-поиска ILIKE без Seq Scan (AGENTS.md §3.5.4)
CREATE EXTENSION IF NOT EXISTS pg_trgm;

CREATE INDEX IF NOT EXISTS idx_parts_name_trgm ON parts USING GIN (name gin_trgm_ops) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_parts_description_trgm ON parts USING GIN (description gin_trgm_ops) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_parts_brand_trgm ON parts USING GIN (brand gin_trgm_ops) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_parts_model_trgm ON parts USING GIN (model gin_trgm_ops) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_parts_category_trgm ON parts USING GIN (category gin_trgm_ops) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_parts_number_trgm ON parts USING GIN (number gin_trgm_ops) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_parts_oem_code_trgm ON parts USING GIN (oem_code gin_trgm_ops) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_parts_manufacturer_code_trgm ON parts USING GIN (manufacturer_code gin_trgm_ops) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_parts_vin_trgm ON parts USING GIN (vin gin_trgm_ops) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_parts_body_brand_trgm ON parts USING GIN (body_brand gin_trgm_ops) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_parts_engine_brand_trgm ON parts USING GIN (engine_brand gin_trgm_ops) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_parts_car_release_date_trgm ON parts USING GIN (car_release_date gin_trgm_ops) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_parts_car_release_period_trgm ON parts USING GIN (car_release_period gin_trgm_ops) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_parts_manufacturer_trgm ON parts USING GIN (manufacturer gin_trgm_ops) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_parts_tire_model_trgm ON parts USING GIN (tire_model gin_trgm_ops) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_parts_supplier_code_trgm ON parts USING GIN (supplier_code gin_trgm_ops) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_parts_location_trgm ON parts USING GIN (location gin_trgm_ops) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_parts_address_trgm ON parts USING GIN (address gin_trgm_ops) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_parts_salesman_trgm ON parts USING GIN (salesman gin_trgm_ops) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_parts_front_rear_trgm ON parts USING GIN (front_rear gin_trgm_ops) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_parts_left_right_trgm ON parts USING GIN (left_right gin_trgm_ops) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_parts_top_bottom_trgm ON parts USING GIN (top_bottom gin_trgm_ops) WHERE deleted_at IS NULL;

CREATE INDEX IF NOT EXISTS idx_parts_front_rear ON parts (front_rear) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_parts_left_right ON parts (left_right) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_parts_top_bottom ON parts (top_bottom) WHERE deleted_at IS NULL;
