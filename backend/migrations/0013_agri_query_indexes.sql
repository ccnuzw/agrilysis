-- 农产品切片的查询索引收敛。
--
-- 1) idx_agri_obs_series_bt 与 as-of 复合索引 (series_key, business_time, knowledge_time) 前缀重叠，
--    保留后者即可，删掉冗余索引减少写入成本。
-- 2) LatestObservationAsOf 按 series_key + knowledge_time <= asOf 过滤、按 business_time 倒序取一条，
--    补 (series_key, knowledge_time, business_time DESC) 支撑。
-- 3) 观点列表按 created_by + instrument + created_at 过滤排序，补对应复合索引。

DROP INDEX IF EXISTS idx_agri_obs_series_bt;

CREATE INDEX IF NOT EXISTS idx_agri_obs_series_kt
    ON agri_observations (series_key, knowledge_time, business_time DESC);

CREATE INDEX IF NOT EXISTS idx_agri_views_creator
    ON agri_views (created_by, instrument, created_at DESC);