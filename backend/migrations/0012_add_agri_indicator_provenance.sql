-- 指标补 provenance：来源态与计算发起者。
--
-- 区域价差必须落 data_mode，才能保证仿真/影子/导入/接续四态不混账；
-- created_by 记录计算发起者，与观点/决策的归属规则一致。
-- 用 ALTER ... IF NOT EXISTS + DO 块保证对「已跑过 0011 的库」和全新库都幂等。

ALTER TABLE agri_indicators ADD COLUMN IF NOT EXISTS data_mode TEXT NOT NULL DEFAULT 'imported';
ALTER TABLE agri_indicators ADD COLUMN IF NOT EXISTS created_by BIGINT NOT NULL DEFAULT 0;

DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1
        FROM pg_constraint
        WHERE conname = 'chk_agri_ind_data_mode'
          AND conrelid = 'agri_indicators'::regclass
    ) THEN
        ALTER TABLE agri_indicators
            ADD CONSTRAINT chk_agri_ind_data_mode
            CHECK (data_mode IN ('simulated', 'shadow', 'imported', 'connected'));
    END IF;
END $$;