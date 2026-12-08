-- 用户表：登录、注册与令牌签发的主体。
--
-- 密码只存 bcrypt 哈希，不存明文、不回传；username 全局唯一，注册时靠唯一索引挡住并发重名。
-- id 用 BIGSERIAL（对应 Go 的 uint64），业务量起来后不必换类型。
CREATE TABLE IF NOT EXISTS users (
    id            BIGSERIAL     PRIMARY KEY,
    created_at    TIMESTAMPTZ   NOT NULL DEFAULT NOW(),
    updated_at    TIMESTAMPTZ   NOT NULL DEFAULT NOW(),
    username      TEXT          NOT NULL,
    password_hash TEXT          NOT NULL,
    nickname      TEXT          NOT NULL DEFAULT '',
    status        SMALLINT      NOT NULL DEFAULT 1,
    last_login_at TIMESTAMPTZ
);

-- 唯一索引单独建：注册并发重名靠它兜底，不靠「先查再插」的竞态检查。
CREATE UNIQUE INDEX IF NOT EXISTS uniq_users_username ON users (username);