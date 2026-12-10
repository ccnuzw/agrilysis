-- 把供应商与模型目录的物理表名从 LLM 收敛为「模型供应商」。
--
-- 0004–0006 已发布，保持原文件不动；这里统一改名并同步索引 / 约束 / 序列名。
-- PostgreSQL 会跟随表重命名自动更新外键引用，数据不受影响。
DO $$
BEGIN
    IF to_regclass('public.llm_providers') IS NOT NULL
       AND to_regclass('public.model_providers') IS NULL THEN
        ALTER TABLE llm_providers RENAME TO model_providers;
    END IF;
    IF to_regclass('public.llm_models') IS NOT NULL
       AND to_regclass('public.provider_models') IS NULL THEN
        ALTER TABLE llm_models RENAME TO provider_models;
    END IF;
    IF to_regclass('public.user_llm_preferences') IS NOT NULL
       AND to_regclass('public.user_model_preferences') IS NULL THEN
        ALTER TABLE user_llm_preferences RENAME TO user_model_preferences;
    END IF;
END $$;

DO $$
BEGIN
    IF to_regclass('public.uniq_llm_providers_name') IS NOT NULL THEN
        ALTER INDEX uniq_llm_providers_name RENAME TO uniq_model_providers_name;
    END IF;
    IF to_regclass('public.llm_providers_pkey') IS NOT NULL THEN
        ALTER TABLE model_providers RENAME CONSTRAINT llm_providers_pkey TO model_providers_pkey;
    END IF;
    IF EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'llm_providers_protocol_check') THEN
        ALTER TABLE model_providers
            RENAME CONSTRAINT llm_providers_protocol_check TO model_providers_protocol_check;
    END IF;
    IF to_regclass('public.llm_providers_id_seq') IS NOT NULL THEN
        ALTER SEQUENCE llm_providers_id_seq RENAME TO model_providers_id_seq;
    END IF;

    IF to_regclass('public.uniq_llm_models_provider_model') IS NOT NULL THEN
        ALTER INDEX uniq_llm_models_provider_model RENAME TO uniq_provider_models_provider_model;
    END IF;
    IF to_regclass('public.idx_llm_models_provider_enabled') IS NOT NULL THEN
        ALTER INDEX idx_llm_models_provider_enabled RENAME TO idx_provider_models_provider_enabled;
    END IF;
    IF to_regclass('public.idx_llm_models_type') IS NOT NULL THEN
        ALTER INDEX idx_llm_models_type RENAME TO idx_provider_models_type;
    END IF;
    IF to_regclass('public.idx_llm_models_enabled') IS NOT NULL THEN
        ALTER INDEX idx_llm_models_enabled RENAME TO idx_provider_models_enabled;
    END IF;
    IF to_regclass('public.llm_models_pkey') IS NOT NULL THEN
        ALTER TABLE provider_models RENAME CONSTRAINT llm_models_pkey TO provider_models_pkey;
    END IF;
    IF EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'llm_models_type_check') THEN
        ALTER TABLE provider_models
            RENAME CONSTRAINT llm_models_type_check TO provider_models_type_check;
    END IF;
    IF EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'llm_models_metadata_source_check') THEN
        ALTER TABLE provider_models
            RENAME CONSTRAINT llm_models_metadata_source_check TO provider_models_metadata_source_check;
    END IF;
    IF to_regclass('public.llm_models_id_seq') IS NOT NULL THEN
        ALTER SEQUENCE llm_models_id_seq RENAME TO provider_models_id_seq;
    END IF;

    IF to_regclass('public.idx_user_llm_preferences_provider_model') IS NOT NULL THEN
        ALTER INDEX idx_user_llm_preferences_provider_model
            RENAME TO idx_user_model_preferences_provider_model;
    END IF;
    IF to_regclass('public.user_llm_preferences_pkey') IS NOT NULL THEN
        ALTER TABLE user_model_preferences
            RENAME CONSTRAINT user_llm_preferences_pkey TO user_model_preferences_pkey;
    END IF;
    IF EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'user_llm_preferences_category_check') THEN
        ALTER TABLE user_model_preferences
            RENAME CONSTRAINT user_llm_preferences_category_check TO user_model_preferences_category_check;
    END IF;
END $$;