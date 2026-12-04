CREATE EXTENSION IF NOT EXISTS pg_trgm;

-- 1. Функциональные B-Tree индексы для нормализованных кодов и case-insensitive + BTRIM поиска
CREATE INDEX IF NOT EXISTS idx_parts_number_lower_btrim ON parts (LOWER(BTRIM(number))) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_parts_number_norm ON parts (regexp_replace(LOWER(number), '[^a-z0-9а-яё]+', '', 'g')) WHERE deleted_at IS NULL;

CREATE INDEX IF NOT EXISTS idx_parts_oem_code_lower_btrim ON parts (LOWER(BTRIM(oem_code))) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_parts_oem_code_norm ON parts (regexp_replace(LOWER(oem_code), '[^a-z0-9а-яё]+', '', 'g')) WHERE deleted_at IS NULL;

CREATE INDEX IF NOT EXISTS idx_parts_manufacturer_code_lower_btrim ON parts (LOWER(BTRIM(manufacturer_code))) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_parts_manufacturer_code_norm ON parts (regexp_replace(LOWER(manufacturer_code), '[^a-z0-9а-яё]+', '', 'g')) WHERE deleted_at IS NULL;

-- 2. Функциональные B-Tree индексы для дискретных и синонимичных полей
CREATE INDEX IF NOT EXISTS idx_parts_transmission_lower_btrim ON parts (LOWER(BTRIM(transmission))) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_parts_drive_lower_btrim ON parts (LOWER(BTRIM(drive))) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_parts_supplier_code_lower_btrim ON parts (LOWER(BTRIM(supplier_code))) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_parts_front_rear_lower_btrim ON parts (LOWER(BTRIM(front_rear))) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_parts_left_right_lower_btrim ON parts (LOWER(BTRIM(left_right))) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_parts_top_bottom_lower_btrim ON parts (LOWER(BTRIM(top_bottom))) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_parts_condition_lower_btrim ON parts (LOWER(BTRIM(condition))) WHERE deleted_at IS NULL;

-- 3. Недостающие триграммные GIN-индексы для fallback-поиска ILIKE без Seq Scan (AGENTS.md §3.5.4)
CREATE INDEX IF NOT EXISTS idx_parts_condition_trgm ON parts USING GIN (condition gin_trgm_ops) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_parts_color_trgm ON parts USING GIN (color gin_trgm_ops) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_parts_transmission_model_trgm ON parts USING GIN (transmission_model gin_trgm_ops) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_parts_defect_trgm ON parts USING GIN (defect gin_trgm_ops) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_parts_wear_percentage_trgm ON parts USING GIN (wear_percentage gin_trgm_ops) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_parts_season_trgm ON parts USING GIN (season gin_trgm_ops) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_parts_diameter_trgm ON parts USING GIN (diameter gin_trgm_ops) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_parts_width_trgm ON parts USING GIN (width gin_trgm_ops) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_parts_profile_trgm ON parts USING GIN (profile gin_trgm_ops) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_parts_tire_quantity_trgm ON parts USING GIN (tire_quantity gin_trgm_ops) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_parts_drilling_trgm ON parts USING GIN (drilling gin_trgm_ops) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_parts_offset_trgm ON parts USING GIN ("offset" gin_trgm_ops) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_parts_center_hole_diameter_trgm ON parts USING GIN (center_hole_diameter gin_trgm_ops) WHERE deleted_at IS NULL;
