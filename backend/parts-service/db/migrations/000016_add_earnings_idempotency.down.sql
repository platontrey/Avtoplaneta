DROP INDEX IF EXISTS idx_processed_order_earnings_active;
DROP TABLE IF EXISTS processed_order_earnings;
ALTER TABLE earnings DROP CONSTRAINT IF EXISTS earnings_single_row_check;
