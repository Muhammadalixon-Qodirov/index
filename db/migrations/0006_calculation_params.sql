-- Hisob sikli parametrlari: to'ldirish chegarasi, trend qoidasi va ekspert tuzatishlari.

ALTER TABLE ref.methodology_version
    ADD COLUMN max_imputed_share double precision NOT NULL DEFAULT 0.10
        CHECK (max_imputed_share > 0 AND max_imputed_share <= 1),
    ADD COLUMN use_approved_goalposts boolean NOT NULL DEFAULT true;

COMMENT ON COLUMN ref.methodology_version.max_imputed_share IS
    'To''ldirilgan qiymatlar ulushi shundan oshsa indikator hisobdan chiqariladi (TT: 10%)';
COMMENT ON COLUMN ref.methodology_version.use_approved_goalposts IS
    'true — cfg.goalpost dagi tasdiqlangan P5/P95; mavjud bo''lmasa paneldan hisoblanadi';

ALTER TABLE cfg.compass
    ADD COLUMN trend_threshold double precision NOT NULL DEFAULT 0;

-- Qoida bo'yicha aniqlangan trendni metodolog asoslab o'zgartirishi mumkin.
-- Tuzatish va uning sababi har bir hisob natijasida alohida ko'rsatiladi.
CREATE TABLE cfg.trend_override (
    compass text    NOT NULL REFERENCES cfg.compass ON DELETE CASCADE,
    region  integer NOT NULL REFERENCES ref.region,
    trend   text    NOT NULL CHECK (trend IN ('T+', 'T-')),
    reason  text    NOT NULL CHECK (length(reason) >= 10),
    PRIMARY KEY (compass, region)
);

ALTER TABLE calc.region_state
    ADD COLUMN computed_trend  text NOT NULL CHECK (computed_trend IN ('T+', 'T-')),
    ADD COLUMN override_reason text,
    ALTER COLUMN growth_rate DROP NOT NULL;   -- bazaviy yilda qiymat bo'lmasa aniqlanmaydi

-- Chiqarilgan indikatorda chegara hisoblanmaydi.
ALTER TABLE calc.indicator_goalpost
    ALTER COLUMN p5 DROP NOT NULL,
    ALTER COLUMN p95 DROP NOT NULL;

ALTER TABLE calc.convergence
    ADD COLUMN sigma_trend double precision;

-- Bir vaqtda faqat bitta sikl bajarilishi mumkin.
CREATE UNIQUE INDEX run_single_running_idx ON calc.run ((true)) WHERE status = 'running';
