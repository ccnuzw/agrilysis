-- 首条业务垂直切片：Observation → Indicator → View → Decision + 一页纸回溯。
--
-- 设计见 docs/design/目标架构（历史）与产品宪法第 6 节对象模型；本迁移只建所需 4 张表。
-- 只追加的事实账（observations）不建 updated_at；派生值（indicators）可重算，每次新插一行。
-- 双时间：business_time（发生）+ knowledge_time（知晓），配套复合索引支持 as-of 查询（P0-3）。

CREATE TABLE IF NOT EXISTS agri_observations (
    id             BIGSERIAL     PRIMARY KEY,
    series_key     TEXT          NOT NULL,
    instrument     TEXT          NOT NULL,
    region         TEXT          NOT NULL,
    unit           TEXT          NOT NULL,
    value          NUMERIC(18,4) NOT NULL,
    business_time  TIMESTAMPTZ   NOT NULL,
    knowledge_time TIMESTAMPTZ   NOT NULL DEFAULT NOW(),
    source         TEXT          NOT NULL DEFAULT '',
    data_mode      TEXT          NOT NULL DEFAULT 'imported',
    quality_flag   TEXT          NOT NULL DEFAULT '',
    created_by     BIGINT        NOT NULL DEFAULT 0,
    created_at     TIMESTAMPTZ   NOT NULL DEFAULT NOW(),
    CONSTRAINT chk_agri_obs_data_mode CHECK (data_mode IN ('simulated', 'shadow', 'imported', 'connected')),
    CONSTRAINT uq_agri_obs_series_bt_kt UNIQUE (series_key, business_time, knowledge_time)
);

-- as-of 查询（截至某知晓时点、按发生时间取最新）的复合索引；修正覆盖也走它。
CREATE INDEX IF NOT EXISTS idx_agri_obs_asof ON agri_observations (series_key, business_time, knowledge_time);
CREATE INDEX IF NOT EXISTS idx_agri_obs_series_bt ON agri_observations (series_key, business_time DESC);

CREATE TABLE IF NOT EXISTS agri_indicators (
    id                    BIGSERIAL     PRIMARY KEY,
    code                  TEXT          NOT NULL,
    instrument            TEXT          NOT NULL,
    value                 NUMERIC(18,4) NOT NULL,
    unit                  TEXT          NOT NULL,
    business_time         TIMESTAMPTZ   NOT NULL,
    formula_version       TEXT          NOT NULL DEFAULT 'v1',
    input_observation_ids JSONB         NOT NULL DEFAULT '[]'::jsonb,
    params                JSONB         NOT NULL DEFAULT '{}'::jsonb,
    computed_at           TIMESTAMPTZ   NOT NULL DEFAULT NOW(),
    created_at            TIMESTAMPTZ   NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS idx_agri_ind_code_bt ON agri_indicators (code, business_time DESC);

CREATE TABLE IF NOT EXISTS agri_views (
    id                     BIGSERIAL     PRIMARY KEY,
    instrument             TEXT          NOT NULL,
    dimension              TEXT          NOT NULL,
    direction              TEXT          NOT NULL,
    window_start           TIMESTAMPTZ   NOT NULL,
    window_end             TIMESTAMPTZ   NOT NULL,
    confidence             NUMERIC(5,4)  NOT NULL,
    grounding              JSONB         NOT NULL DEFAULT '[]'::jsonb,
    invalidation_condition TEXT          NOT NULL,
    author_type            TEXT          NOT NULL DEFAULT 'human',
    status                 TEXT          NOT NULL DEFAULT 'active',
    result                 TEXT          NOT NULL DEFAULT '',
    created_by             BIGINT        NOT NULL DEFAULT 0,
    created_at             TIMESTAMPTZ   NOT NULL DEFAULT NOW(),
    CONSTRAINT chk_agri_view_direction CHECK (direction IN ('long', 'short', 'neutral')),
    CONSTRAINT chk_agri_view_author CHECK (author_type IN ('human', 'ai', 'hybrid')),
    CONSTRAINT chk_agri_view_status CHECK (status IN ('draft', 'active', 'expired', 'invalidated')),
    CONSTRAINT chk_agri_view_confidence CHECK (confidence >= 0 AND confidence <= 1)
);
CREATE INDEX IF NOT EXISTS idx_agri_views_instrument ON agri_views (instrument, created_at DESC);

CREATE TABLE IF NOT EXISTS agri_decisions (
    id              BIGSERIAL     PRIMARY KEY,
    decision_type   TEXT          NOT NULL,
    linked_view_ids JSONB         NOT NULL DEFAULT '[]'::jsonb,
    action          TEXT          NOT NULL,
    size            NUMERIC(18,4) NOT NULL DEFAULT 0,
    unit            TEXT          NOT NULL DEFAULT '',
    book_impact     JSONB         NOT NULL DEFAULT '{}'::jsonb,
    status          TEXT          NOT NULL DEFAULT 'proposed',
    outcome         TEXT          NOT NULL DEFAULT '',
    created_by      BIGINT        NOT NULL DEFAULT 0,
    created_at      TIMESTAMPTZ   NOT NULL DEFAULT NOW(),
    CONSTRAINT chk_agri_dec_type CHECK (decision_type IN ('purchase', 'hedge')),
    CONSTRAINT chk_agri_dec_action CHECK (action IN ('buy', 'sell', 'hold', 'hedge')),
    CONSTRAINT chk_agri_dec_status CHECK (status IN ('proposed', 'approved', 'executed', 'canceled'))
);
CREATE INDEX IF NOT EXISTS idx_agri_dec_type ON agri_decisions (decision_type, created_at DESC);
