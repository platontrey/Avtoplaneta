-- Выравнивание накопившегося прод-дрифта в messaging-service под каноническую схему db/schema/
CREATE INDEX IF NOT EXISTS idx_messages_conv_created ON messages (conversation_id, id DESC);
CREATE INDEX IF NOT EXISTS idx_messages_content_trgm ON messages USING GIN (content gin_trgm_ops);

CREATE OR REPLACE FUNCTION messages_search_vector_trigger() RETURNS trigger AS $$
BEGIN
  new.search_vector := to_tsvector('russian', COALESCE(new.content, ''));
  RETURN new;
END;
$$ LANGUAGE plpgsql;
