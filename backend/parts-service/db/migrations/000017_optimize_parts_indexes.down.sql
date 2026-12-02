DROP INDEX IF EXISTS idx_parts_top_bottom;
DROP INDEX IF EXISTS idx_parts_left_right;
DROP INDEX IF EXISTS idx_parts_front_rear;

DROP INDEX IF EXISTS idx_parts_top_bottom_trgm;
DROP INDEX IF EXISTS idx_parts_left_right_trgm;
DROP INDEX IF EXISTS idx_parts_front_rear_trgm;
DROP INDEX IF EXISTS idx_parts_salesman_trgm;
DROP INDEX IF EXISTS idx_parts_address_trgm;
DROP INDEX IF EXISTS idx_parts_location_trgm;
DROP INDEX IF EXISTS idx_parts_supplier_code_trgm;
DROP INDEX IF EXISTS idx_parts_tire_model_trgm;
DROP INDEX IF EXISTS idx_parts_manufacturer_trgm;
DROP INDEX IF EXISTS idx_parts_car_release_period_trgm;
DROP INDEX IF EXISTS idx_parts_car_release_date_trgm;
DROP INDEX IF EXISTS idx_parts_engine_brand_trgm;
DROP INDEX IF EXISTS idx_parts_body_brand_trgm;
DROP INDEX IF EXISTS idx_parts_vin_trgm;
DROP INDEX IF EXISTS idx_parts_manufacturer_code_trgm;
DROP INDEX IF EXISTS idx_parts_oem_code_trgm;
DROP INDEX IF EXISTS idx_parts_number_trgm;
DROP INDEX IF EXISTS idx_parts_category_trgm;
DROP INDEX IF EXISTS idx_parts_model_trgm;
DROP INDEX IF EXISTS idx_parts_brand_trgm;
DROP INDEX IF EXISTS idx_parts_description_trgm;
DROP INDEX IF EXISTS idx_parts_name_trgm;

DROP INDEX IF EXISTS idx_parts_active_id_desc;

CREATE INDEX IF NOT EXISTS idx_parts_photos_gin ON parts USING GIN (photos);
