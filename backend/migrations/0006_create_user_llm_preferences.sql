-- 用户按分类保存的模型偏好。
--
-- 不建到 llm_models 的外键：模型被供应商下架或删除后，偏好行保留，
-- 读取时发现不可用并提示用户重新选择，而不是静默换成别的模型。
CREATE TABLE IF NOT EXISTS user_llm_preferences (
    user_id     BIGINT       NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    category    TEXT         NOT NULL,
    provider_id BIGINT       NOT NULL,
    model_id    TEXT         NOT NULL,
    updated_at  TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    PRIMARY KEY (user_id, category)
);

CREATE INDEX IF NOT EXISTS idx_user_llm_preferences_provider_model
    ON user_llm_preferences (provider_id, model_id);

DO $$
BEGIN
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'user_llm_preferences_category_check') THEN
        ALTER TABLE user_llm_preferences
            ADD CONSTRAINT user_llm_preferences_category_check
            CHECK (category IN ('text', 'image', 'audio', 'video'));
    END IF;
END $$;