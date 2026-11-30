-- name: CreatePart :one
INSERT INTO parts (
    name, quantity, description, category, price, salesman, location, address, status,
    brand, model, photos, seller_id, to_delete_at, vin,
    body_brand, engine_brand, car_release_date, car_release_period, front_rear, left_right, top_bottom,
    number, manufacturer, manufacturer_code, oem_code, color, condition,
    supplier_code, defect, transmission, transmission_model, drive, wear_percentage,
    season, diameter, width, profile, tire_quantity, drilling, "offset",
    center_hole_diameter, tire_model, created_at, updated_at
) VALUES (
    sqlc.arg(name), sqlc.arg(quantity), sqlc.arg(description), sqlc.arg(category), sqlc.arg(price), sqlc.arg(salesman), sqlc.arg(location), sqlc.arg(address), sqlc.arg(status),
    sqlc.arg(brand), sqlc.arg(model), sqlc.arg(photos), sqlc.arg(seller_id), sqlc.arg(to_delete_at), sqlc.arg(vin),
    sqlc.arg(body_brand), sqlc.arg(engine_brand), sqlc.arg(car_release_date), sqlc.arg(car_release_period), sqlc.arg(front_rear), sqlc.arg(left_right), sqlc.arg(top_bottom),
    sqlc.arg(number), sqlc.arg(manufacturer), sqlc.arg(manufacturer_code), sqlc.arg(oem_code), sqlc.arg(color), sqlc.arg(condition),
    sqlc.arg(supplier_code), sqlc.arg(defect), sqlc.arg(transmission), sqlc.arg(transmission_model), sqlc.arg(drive), sqlc.arg(wear_percentage),
    sqlc.arg(season), sqlc.arg(diameter), sqlc.arg(width), sqlc.arg(profile), sqlc.arg(tire_quantity), sqlc.arg(drilling), sqlc.arg(tire_offset),
    sqlc.arg(center_hole_diameter), sqlc.arg(tire_model), NOW(), NOW()
) RETURNING id, created_at, updated_at;

-- name: CreatePartBatch :batchone
INSERT INTO parts (
    name, quantity, description, category, price, salesman, location, address, status,
    brand, model, photos, seller_id, to_delete_at, vin,
    body_brand, engine_brand, car_release_date, car_release_period, front_rear, left_right, top_bottom,
    number, manufacturer, manufacturer_code, oem_code, color, condition,
    supplier_code, defect, transmission, transmission_model, drive, wear_percentage,
    season, diameter, width, profile, tire_quantity, drilling, "offset",
    center_hole_diameter, tire_model, created_at, updated_at
) VALUES (
    sqlc.arg(name), sqlc.arg(quantity), sqlc.arg(description), sqlc.arg(category), sqlc.arg(price), sqlc.arg(salesman), sqlc.arg(location), sqlc.arg(address), sqlc.arg(status),
    sqlc.arg(brand), sqlc.arg(model), sqlc.arg(photos), sqlc.arg(seller_id), sqlc.arg(to_delete_at), sqlc.arg(vin),
    sqlc.arg(body_brand), sqlc.arg(engine_brand), sqlc.arg(car_release_date), sqlc.arg(car_release_period), sqlc.arg(front_rear), sqlc.arg(left_right), sqlc.arg(top_bottom),
    sqlc.arg(number), sqlc.arg(manufacturer), sqlc.arg(manufacturer_code), sqlc.arg(oem_code), sqlc.arg(color), sqlc.arg(condition),
    sqlc.arg(supplier_code), sqlc.arg(defect), sqlc.arg(transmission), sqlc.arg(transmission_model), sqlc.arg(drive), sqlc.arg(wear_percentage),
    sqlc.arg(season), sqlc.arg(diameter), sqlc.arg(width), sqlc.arg(profile), sqlc.arg(tire_quantity), sqlc.arg(drilling), sqlc.arg(tire_offset),
    sqlc.arg(center_hole_diameter), sqlc.arg(tire_model), NOW(), NOW()
) RETURNING id;

-- name: GetPartByID :one
SELECT * FROM parts WHERE id = sqlc.arg(id) AND deleted_at IS NULL;

-- name: DeletePart :execrows
DELETE FROM parts WHERE id = sqlc.arg(id) AND deleted_at IS NULL;

-- name: SoftDeletePart :execrows
UPDATE parts SET deleted_at = NOW(), updated_at = NOW() WHERE id = sqlc.arg(id) AND deleted_at IS NULL;

-- name: MarkForDeletion :execrows
UPDATE parts SET to_delete_at = sqlc.arg(to_delete_at), updated_at = NOW() WHERE id = sqlc.arg(id) AND deleted_at IS NULL;

-- name: DeleteExpiredParts :many
DELETE FROM parts
WHERE to_delete_at IS NOT NULL
  AND to_delete_at <= sqlc.arg(before)
RETURNING id, photos;

-- name: GetAllParts :many
SELECT * FROM parts WHERE deleted_at IS NULL ORDER BY id;

-- name: GetVisiblePartsForReindex :many
SELECT * FROM parts
WHERE deleted_at IS NULL
  AND to_delete_at IS NULL
  AND quantity >= 0
ORDER BY id;

-- name: GetPartsForXML :many
SELECT * FROM parts WHERE to_delete_at IS NULL AND quantity >= 0 AND deleted_at IS NULL ORDER BY id;

-- name: GetLastCreatedPart :one
SELECT * FROM parts WHERE deleted_at IS NULL ORDER BY id DESC LIMIT 1;

-- name: UpdatePartPhotos :execrows
UPDATE parts SET photos = sqlc.arg(photos), updated_at = NOW() WHERE id = sqlc.arg(id) AND deleted_at IS NULL;

-- name: RenameSellerInParts :many
UPDATE parts
SET salesman = sqlc.arg(salesman), updated_at = NOW()
WHERE seller_id = sqlc.arg(seller_id) AND deleted_at IS NULL AND salesman IS DISTINCT FROM sqlc.arg(salesman)
RETURNING id;
