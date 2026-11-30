-- Создание таблицы items с соблюдением стандартов PostgreSQL, выравнивания и индексов Avtoplaneta
CREATE TABLE IF NOT EXISTS items (
    id          BIGSERIAL PRIMARY KEY,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    deleted_at  TIMESTAMPTZ NULL,
    status      VARCHAR(50) NOT NULL DEFAULT 'active',
    name        VARCHAR(255) NOT NULL,
    description TEXT NOT NULL DEFAULT '',
    metadata    JSONB NOT NULL DEFAULT '{}'::jsonb
) WITH (fillfactor = 85);

-- Индексы (всегда именовать idx_<table>_<column>):
CREATE INDEX IF NOT EXISTS idx_items_status ON items(status);
CREATE INDEX IF NOT EXISTS idx_items_created_at ON items(created_at DESC);

-- Частичный индекс для активных (не удаленных) записей и keyset-пагинации
CREATE INDEX IF NOT EXISTS idx_items_active ON items(id) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_items_active_created_id ON items(created_at DESC, id DESC) WHERE deleted_at IS NULL;
