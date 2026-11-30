-- Добавление версии токенов пользователя для мгновенного отзыва JWT и сессий (logout / смена пароля / смена роли)
ALTER TABLE users ADD COLUMN IF NOT EXISTS token_version BIGINT NOT NULL DEFAULT 1;
