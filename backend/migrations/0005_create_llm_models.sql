-- LLM 模型目录。
--
-- 模型是供应商的从属资源：供应商删除时级联删除模型；模型能力使用三态布尔字段，
-- NULL 表示未知，避免把「没识别出来」误当成「不支持」。
ALTER TABLE llm_providers
    ADD COLUMN IF NOT EXISTS last_synced_at TIMESTAMPTZ;

CREATE TABLE IF NOT EXISTS llm_models (
    id                     BIGSERIAL    PRIMARY KEY,
    created_at             TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    updated_at             TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    provider_id            BIGINT       NOT NULL REFERENCES llm_providers (id) ON DELETE CASCADE,
    model_id               TEXT         NOT NULL,
    display_name           TEXT         NOT NULL DEFAULT '',
    model_type             TEXT         NOT NULL DEFAULT 'unknown',
    input_modalities       JSONB        NOT NULL DEFAULT '[]'::jsonb,
    output_modalities      JSONB        NOT NULL DEFAULT '[]'::jsonb,
    supports_vision        BOOLEAN,
    supports_tools         BOOLEAN,
    supports_reasoning     BOOLEAN,
    supports_streaming     BOOLEAN,
    supports_json_mode     BOOLEAN,
    context_window         INTEGER,
    max_output_tokens      INTEGER,
    input_price_per_mtok   NUMERIC(12, 4),
    output_price_per_mtok  NUMERIC(12, 4),
    enabled                BOOLEAN      NOT NULL DEFAULT FALSE,
    metadata_source        TEXT         NOT NULL DEFAULT 'unknown',
    metadata               JSONB        NOT NULL DEFAULT '{}'::jsonb,
    synced_at              TIMESTAMPTZ  NOT NULL DEFAULT NOW()
);

CREATE UNIQUE INDEX IF NOT EXISTS uniq_llm_models_provider_model
    ON llm_models (provider_id, model_id);

CREATE INDEX IF NOT EXISTS idx_llm_models_provider_enabled
    ON llm_models (provider_id, enabled);

CREATE INDEX IF NOT EXISTS idx_llm_models_type
    ON llm_models (model_type);

CREATE INDEX IF NOT EXISTS idx_llm_models_enabled
    ON llm_models (enabled);

DO $$
BEGIN
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'llm_models_type_check') THEN
        ALTER TABLE llm_models
            ADD CONSTRAINT llm_models_type_check
            CHECK (model_type IN (
                'chat', 'embedding', 'rerank', 'image', 'audio',
                'transcription', 'speech', 'video', 'moderation', 'unknown'
            ));
    END IF;
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'llm_models_metadata_source_check') THEN
        ALTER TABLE llm_models
            ADD CONSTRAINT llm_models_metadata_source_check
            CHECK (metadata_source IN ('provider', 'builtin', 'unknown'));
    END IF;
END $$;