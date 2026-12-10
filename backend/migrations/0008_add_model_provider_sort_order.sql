-- 供应商展示顺序：数值越小越靠前。
--
-- 新增配置由服务层取「当前最大值 + 1」追加到末尾，DEFAULT 0 只用于兼容直接写库的场景。
ALTER TABLE model_providers
    ADD COLUMN IF NOT EXISTS sort_order INTEGER NOT NULL DEFAULT 0;

-- 升级前列表按 id 升序展示，这里用同样的顺序初始化，避免升级后界面顺序跳动。
UPDATE model_providers AS p
SET sort_order = ordered.rank
FROM (
    SELECT id, ROW_NUMBER() OVER (ORDER BY id) AS rank
    FROM model_providers
) AS ordered
WHERE p.id = ordered.id;