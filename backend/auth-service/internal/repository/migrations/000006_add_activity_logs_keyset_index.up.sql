CREATE INDEX IF NOT EXISTS idx_user_activity_logs_created_at_id_desc
    ON user_activity_logs(created_at DESC, id DESC);
