DROP INDEX IF EXISTS idx_parts_center_hole_diameter_trgm;
DROP INDEX IF EXISTS idx_parts_offset_trgm;
DROP INDEX IF EXISTS idx_parts_drilling_trgm;
DROP INDEX IF EXISTS idx_parts_tire_quantity_trgm;
DROP INDEX IF EXISTS idx_parts_profile_trgm;
DROP INDEX IF EXISTS idx_parts_width_trgm;
DROP INDEX IF EXISTS idx_parts_diameter_trgm;
DROP INDEX IF EXISTS idx_parts_season_trgm;
DROP INDEX IF EXISTS idx_parts_wear_percentage_trgm;
DROP INDEX IF EXISTS idx_parts_defect_trgm;
DROP INDEX IF EXISTS idx_parts_transmission_model_trgm;
DROP INDEX IF EXISTS idx_parts_color_trgm;
DROP INDEX IF EXISTS idx_parts_condition_trgm;

DROP INDEX IF EXISTS idx_parts_condition_lower_btrim;
DROP INDEX IF EXISTS idx_parts_top_bottom_lower_btrim;
DROP INDEX IF EXISTS idx_parts_left_right_lower_btrim;
DROP INDEX IF EXISTS idx_parts_front_rear_lower_btrim;
DROP INDEX IF EXISTS idx_parts_supplier_code_lower_btrim;
DROP INDEX IF EXISTS idx_parts_drive_lower_btrim;
DROP INDEX IF EXISTS idx_parts_transmission_lower_btrim;

DROP INDEX IF EXISTS idx_parts_manufacturer_code_norm;
DROP INDEX IF EXISTS idx_parts_manufacturer_code_lower_btrim;
DROP INDEX IF EXISTS idx_parts_oem_code_norm;
DROP INDEX IF EXISTS idx_parts_oem_code_lower_btrim;
DROP INDEX IF EXISTS idx_parts_number_norm;
DROP INDEX IF EXISTS idx_parts_number_lower_btrim;
