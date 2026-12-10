-- 用户注册策略、审核、首登改密与审计。
--
-- email：注册与管理员建号必填，非空时唯一；本期不做邮件验证。
-- must_change_password：管理员建号/重置密码后置 true，中间件只放行改密相关接口。
-- user_audit_logs：管理动作与业务变更同事务写入，不存密码/令牌/临时密码。
-- system_settings：运行时设置；注册策略默认关闭，避免升级后继续开放自助注册。
ALTER TABLE users ADD COLUMN IF NOT EXISTS email TEXT NOT NULL DEFAULT '';
ALTER TABLE users ADD COLUMN IF NOT EXISTS must_change_password BOOLEAN NOT NULL DEFAULT FALSE;

CREATE UNIQUE INDEX IF NOT EXISTS uniq_users_email ON users (email) WHERE email <> '';

CREATE TABLE IF NOT EXISTS user_audit_logs (
    id              BIGSERIAL   PRIMARY KEY,
    actor_id        BIGINT      NOT NULL DEFAULT 0,
    actor_name      TEXT        NOT NULL DEFAULT '',
    target_user_id  BIGINT      NOT NULL DEFAULT 0,
    target_username TEXT        NOT NULL DEFAULT '',
    action          TEXT        NOT NULL,
    detail          JSONB       NOT NULL DEFAULT '{}'::jsonb,
    ip              TEXT        NOT NULL DEFAULT '',
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_user_audit_logs_target
    ON user_audit_logs (target_user_id, created_at DESC);
CREATE INDEX IF NOT EXISTS idx_user_audit_logs_created
    ON user_audit_logs (created_at DESC);
CREATE INDEX IF NOT EXISTS idx_user_audit_logs_actor
    ON user_audit_logs (actor_id);

CREATE TABLE IF NOT EXISTS system_settings (
    key        TEXT        PRIMARY KEY,
    value      JSONB       NOT NULL DEFAULT '{}'::jsonb,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_by BIGINT      NOT NULL DEFAULT 0
);

INSERT INTO system_settings (key, value)
VALUES ('auth.registration', '{"mode":"closed"}')
ON CONFLICT (key) DO NOTHING;