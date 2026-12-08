-- 用户角色与令牌吊销。
--
-- role：super_admin / admin / user。第一个注册的用户由仓储在事务内提升为 super_admin；
--       迁移时若库里已有用户，把最早的一个补成 super_admin，避免升级后没有管理员。
-- token_version：JWT 里带版本号，改密码、停用、退出所有设备时递增，旧令牌立即失效。
-- password_changed_at：审计用，记录最近一次改密时间。
ALTER TABLE users ADD COLUMN IF NOT EXISTS role TEXT NOT NULL DEFAULT 'user';
ALTER TABLE users ADD COLUMN IF NOT EXISTS token_version BIGINT NOT NULL DEFAULT 1;
ALTER TABLE users ADD COLUMN IF NOT EXISTS password_changed_at TIMESTAMPTZ;

-- 已有用户补一个超级管理员：只补最早的一个，且仅在完全没有超级管理员时执行。
UPDATE users
SET role = 'super_admin'
WHERE id = (SELECT MIN(id) FROM users)
  AND NOT EXISTS (SELECT 1 FROM users WHERE role = 'super_admin');

DO $$
BEGIN
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'users_role_check') THEN
        ALTER TABLE users
            ADD CONSTRAINT users_role_check
            CHECK (role IN ('super_admin', 'admin', 'user'));
    END IF;
END $$;

-- 管理端用户列表按角色、状态筛选；按创建时间倒序分页。
CREATE INDEX IF NOT EXISTS idx_users_role_status_created
    ON users (role, status, created_at DESC);
