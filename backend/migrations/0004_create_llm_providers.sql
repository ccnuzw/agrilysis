-- LLM 供应商配置。
--
-- API Key 只存 AES-GCM 密文，不存明文；接口不返回密文。
CREATE TABLE IF NOT EXISTS llm_providers (
    id                BIGSERIAL    PRIMARY KEY,
    created_at        TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    updated_at        TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    name              TEXT         NOT NULL,
    protocol          TEXT         NOT NULL,
    base_url          TEXT         NOT NULL,
    api_key_encrypted TEXT         NOT NULL DEFAULT '',
    default_model     TEXT         NOT NULL DEFAULT '',
    enabled           BOOLEAN      NOT NULL DEFAULT TRUE
);

CREATE UNIQUE INDEX IF NOT EXISTS uniq_llm_providers_name ON llm_providers (name);

DO $$
BEGIN
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'llm_providers_protocol_check') THEN
        ALTER TABLE llm_providers
            ADD CONSTRAINT llm_providers_protocol_check
            CHECK (protocol IN ('openai', 'anthropic'));
    END IF;
END $$;