-- 通用操作审计表。
--
-- 设计见 docs/design/操作审计/操作审计.md。
-- 本迁移只建新表并把 user_audit_logs 回填；旧表保留一个版本只读，不删除。
-- 审计只追加：不建 updated_at，不建删除标记，不设外键。
CREATE TABLE IF NOT EXISTS audit_logs (
    id          BIGSERIAL   PRIMARY KEY,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    actor_id    BIGINT      NOT NULL DEFAULT 0,
    actor_name  TEXT        NOT NULL DEFAULT '',
    actor_role  TEXT        NOT NULL DEFAULT '',
    module      TEXT        NOT NULL,
    action      TEXT        NOT NULL,
    severity    TEXT        NOT NULL DEFAULT 'info',
    target_type TEXT        NOT NULL DEFAULT '',
    target_id   BIGINT      NOT NULL DEFAULT 0,
    target_name TEXT        NOT NULL DEFAULT '',
    result      TEXT        NOT NULL DEFAULT 'success',
    error_code  INT         NOT NULL DEFAULT 0,
    error_msg   TEXT        NOT NULL DEFAULT '',
    ip          TEXT        NOT NULL DEFAULT '',
    user_agent  TEXT        NOT NULL DEFAULT '',
    request_id  TEXT        NOT NULL DEFAULT '',
    detail      JSONB       NOT NULL DEFAULT '{}'::jsonb,
    before      JSONB,
    after       JSONB,
    CONSTRAINT chk_audit_logs_result CHECK (result IN ('success', 'failure')),
    CONSTRAINT chk_audit_logs_severity CHECK (severity IN ('info', 'warning', 'critical'))
);

CREATE INDEX IF NOT EXISTS idx_audit_logs_created ON audit_logs (created_at DESC, id DESC);
CREATE INDEX IF NOT EXISTS idx_audit_logs_actor   ON audit_logs (actor_id, created_at DESC);
CREATE INDEX IF NOT EXISTS idx_audit_logs_target  ON audit_logs (target_type, target_id, created_at DESC);
CREATE INDEX IF NOT EXISTS idx_audit_logs_action  ON audit_logs (module, action, created_at DESC);
CREATE INDEX IF NOT EXISTS idx_audit_logs_result  ON audit_logs (result, created_at DESC);
CREATE UNIQUE INDEX IF NOT EXISTS uniq_audit_logs_request_action
    ON audit_logs (request_id, action) WHERE request_id <> '';

-- 回填用户管理审计。旧记录没有 request_id / UA / before-after，保持为空。
-- module 与 target_type 按动作前缀区分：settings.* 归系统设置，其余归用户管理。
INSERT INTO audit_logs (
    id, created_at, actor_id, actor_name, actor_role, module, action, severity,
    target_type, target_id, target_name, result, error_code, error_msg,
    ip, user_agent, request_id, detail, before, after
)
SELECT
    id,
    created_at,
    actor_id,
    actor_name,
    '',
    CASE WHEN action LIKE 'settings.%' THEN 'settings' ELSE 'user' END,
    action,
    CASE
        WHEN action IN ('user.role_change', 'settings.registration_change') THEN 'critical'
        WHEN action IN ('user.create', 'user.reject', 'user.status_change',
                        'user.password_reset', 'user.force_logout', 'user.password_change') THEN 'warning'
        ELSE 'info'
    END,
    CASE WHEN action LIKE 'settings.%' THEN 'setting' ELSE 'user' END,
    target_user_id,
    target_username,
    'success',
    0,
    '',
    ip,
    '',
    '',
    detail,
    NULL,
    NULL
FROM user_audit_logs
ON CONFLICT (id) DO NOTHING;

-- 回填显式写入旧 ID 后，把序列推到当前最大值；空表时下一次从 1 开始。
SELECT setval(
    pg_get_serial_sequence('audit_logs', 'id'),
    COALESCE((SELECT MAX(id) FROM audit_logs), 1),
    EXISTS (SELECT 1 FROM audit_logs)
);
