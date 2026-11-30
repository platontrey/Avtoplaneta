-- Гарантия единственной канонической строки в earnings (id = 1)
-- и таблица идемпотентности начисления/возврата выручки по заказам.
WITH total AS (
    SELECT COALESCE(SUM(total_amount), 0)::double precision AS total_amount,
           COALESCE(MAX(updated_at), NOW()) AS updated_at
    FROM earnings
)
INSERT INTO earnings (id, total_amount, updated_at)
SELECT 1, total_amount, updated_at
FROM total
ON CONFLICT (id) DO UPDATE
SET total_amount = EXCLUDED.total_amount,
    updated_at = EXCLUDED.updated_at;

DELETE FROM earnings WHERE id <> 1;

DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1
        FROM pg_constraint
        WHERE conname = 'earnings_single_row_check'
          AND conrelid = 'earnings'::regclass
    ) THEN
        ALTER TABLE earnings
            ADD CONSTRAINT earnings_single_row_check CHECK (id = 1);
    END IF;
END $$;

ALTER TABLE earnings SET (fillfactor = 85);

CREATE TABLE IF NOT EXISTS processed_order_earnings (
    order_id BIGINT PRIMARY KEY,
    amount DOUBLE PRECISION NOT NULL,
    processed_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    reversed_at TIMESTAMPTZ DEFAULT NULL
) WITH (fillfactor = 85);

CREATE INDEX IF NOT EXISTS idx_processed_order_earnings_active
    ON processed_order_earnings (processed_at)
    WHERE reversed_at IS NULL;
