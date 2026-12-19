-- Tumanlar kesimi va tahlil natijalari.
--
-- ml sxemasiga faqat analytics (Python) yozadi. Rasmiy natijalar (calc) bu yerdan hech qachon
-- o'zgartirilmaydi: prognoz va boshqa hosila qiymatlar alohida saqlanadi va alohida ko'rsatiladi.

CREATE TABLE ref.district (
    code    integer PRIMARY KEY CHECK (code BETWEEN 1700000 AND 1799999),
    region  integer NOT NULL REFERENCES ref.region CHECK (region = code / 1000),
    name_uz text    NOT NULL,
    name_ru text    NOT NULL,
    name_en text    NOT NULL,
    is_city boolean NOT NULL
);

CREATE INDEX district_region_idx ON ref.district (region);

CREATE TABLE ref.district_metric (
    code        text PRIMARY KEY CHECK (code ~ '^[A-Z_]{3,20}$'),
    direction   text            NOT NULL REFERENCES ref.direction,
    sort        smallint        NOT NULL,
    name_uz     text            NOT NULL,
    name_ru     text            NOT NULL,
    name_en     text            NOT NULL,
    unit_uz     text            NOT NULL,
    orientation ref.orientation NOT NULL CHECK (orientation <> 'U'),
    datasets    integer[]       NOT NULL,       -- SIAT to'plamlari: surat va (bo'lsa) maxraj
    gap_unit_uz text,                           -- yetishmovchilik birligi: shifokor, o'rin...
    gap_scale   double precision CHECK (gap_scale > 0),
    CHECK ((gap_unit_uz IS NULL) = (gap_scale IS NULL))
);

-- O'xshash tumanlarni topish uchun ishlatiladigan belgilar.
CREATE TABLE obs.district_context (
    district            integer          NOT NULL REFERENCES ref.district,
    year                smallint         NOT NULL,
    population_thousand double precision NOT NULL CHECK (population_thousand > 0),
    urban_share         double precision NOT NULL CHECK (urban_share BETWEEN 0 AND 100),
    density             double precision,
    PRIMARY KEY (district, year)
);

CREATE TABLE obs.district_observation (
    metric   text             NOT NULL REFERENCES ref.district_metric,
    district integer          NOT NULL REFERENCES ref.district,
    year     smallint         NOT NULL,
    value    double precision NOT NULL CHECK (value = value),
    PRIMARY KEY (metric, district, year)
);

CREATE SCHEMA ml;

-- Bitta tahlil: viloyatlar tahlili aniq hisob sikliga (run) bog'lanadi, tumanlar tahlilida run_id yo'q.
CREATE TABLE ml.job (
    id          bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    run_id      bigint REFERENCES calc.run ON DELETE CASCADE,
    version     text        NOT NULL,           -- tahlil kodi versiyasi
    data_hash   text        NOT NULL CHECK (data_hash ~ '^[0-9a-f]{64}$'),
    params      jsonb       NOT NULL DEFAULT '{}',
    metrics     jsonb       NOT NULL DEFAULT '{}',
    started_at  timestamptz NOT NULL,
    finished_at timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX job_run_idx ON ml.job (run_id, id DESC);

-- target: HITHI, ITI yoki yo'nalish kodi. ITI respublika bo'yicha bitta qator (region IS NULL).
CREATE TABLE ml.forecast (
    job_id  bigint           NOT NULL REFERENCES ml.job ON DELETE CASCADE,
    target  text             NOT NULL,
    region  integer REFERENCES ref.region,
    year    smallint         NOT NULL,
    horizon smallint         NOT NULL CHECK (horizon > 0),
    value   double precision NOT NULL,
    lo80    double precision NOT NULL,
    hi80    double precision NOT NULL,
    lo95    double precision NOT NULL,
    hi95    double precision NOT NULL,
    model   text             NOT NULL,
    UNIQUE NULLS NOT DISTINCT (job_id, target, region, year),
    CHECK ((target = 'ITI') = (region IS NULL)),
    CHECK (lo95 <= lo80 AND lo80 <= value AND value <= hi80 AND hi80 <= hi95)
);

-- Orqaga qarab sinash: har bir model tanlov davrida va tanlovda ishlatilmagan sinov davrida.
CREATE TABLE ml.backtest (
    job_id   bigint           NOT NULL REFERENCES ml.job ON DELETE CASCADE,
    target   text             NOT NULL,         -- HITHI, ITI, DIRECTIONS
    model    text             NOT NULL,
    horizon  smallint         NOT NULL,
    period   text             NOT NULL CHECK (period IN ('selection', 'test')),
    n        integer          NOT NULL,
    mae      double precision NOT NULL,
    rmse     double precision NOT NULL,
    skill    double precision,                  -- 1 − MAE / MAE(naive); > 0 — oddiy usuldan yaxshi
    cover80  double precision,                  -- faqat tanlangan model, sinov davri
    cover95  double precision,
    selected boolean          NOT NULL,
    PRIMARY KEY (job_id, target, model, horizon, period)
);

-- region IS NULL — shu yilda barcha hududlar birdan siljigan (uslub yoki birlik o'zgargan bo'lishi mumkin).
CREATE TABLE ml.anomaly (
    job_id    bigint           NOT NULL REFERENCES ml.job ON DELETE CASCADE,
    indicator text             NOT NULL REFERENCES ref.indicator ON UPDATE CASCADE,
    region    integer REFERENCES ref.region,
    year      smallint         NOT NULL,
    kind      text             NOT NULL CHECK (kind IN ('spike', 'shift', 'break')),
    value     double precision NOT NULL,        -- break uchun — hududlar medianasi
    expected  double precision NOT NULL,
    lo        double precision NOT NULL,
    hi        double precision NOT NULL,
    score     double precision NOT NULL,
    UNIQUE NULLS NOT DISTINCT (job_id, indicator, region, year)
);

CREATE TABLE ml.cluster_profile (
    job_id  bigint  NOT NULL REFERENCES ml.job ON DELETE CASCADE,
    region  integer NOT NULL REFERENCES ref.region,
    cluster text    NOT NULL,
    profile jsonb   NOT NULL,                   -- chegaragacha masofa, kuchli/zaif tomonlar, o'xshash hududlar
    PRIMARY KEY (job_id, region)
);

CREATE TABLE ml.sensitivity (
    job_id   bigint           NOT NULL REFERENCES ml.job ON DELETE CASCADE,
    method   text             NOT NULL,
    spearman double precision NOT NULL,
    kendall  double precision NOT NULL,
    max_shift smallint        NOT NULL,         -- o'rni eng ko'p o'zgargan hudud siljishi
    detail   jsonb            NOT NULL,         -- hududlar: qiymat, o'rin
    PRIMARY KEY (job_id, method)
);

-- direction IS NULL — hududning umumiy holati.
CREATE TABLE ml.risk_zone (
    job_id     bigint           NOT NULL REFERENCES ml.job ON DELETE CASCADE,
    region     integer          NOT NULL REFERENCES ref.region,
    direction  text REFERENCES ref.direction,
    level      text             NOT NULL CHECK (level IN ('high', 'medium', 'watch')),
    score      double precision NOT NULL,
    trend      double precision NOT NULL,       -- ball/yil
    dispersion double precision NOT NULL,
    reasons    jsonb            NOT NULL,       -- low, falling, dispersed
    evidence   jsonb            NOT NULL,       -- xulosaga asos bo'lgan ko'rsatkichlar
    UNIQUE NULLS NOT DISTINCT (job_id, region, direction)
);

CREATE TABLE ml.district_gap (
    job_id    bigint           NOT NULL REFERENCES ml.job ON DELETE CASCADE,
    district  integer          NOT NULL REFERENCES ref.district,
    metric    text             NOT NULL REFERENCES ref.district_metric ON DELETE CASCADE,
    year      smallint         NOT NULL,
    value     double precision NOT NULL,
    benchmark double precision NOT NULL,        -- o'xshash tumanlar medianasi
    ratio     double precision,                 -- qiymat / benchmark
    position  double precision NOT NULL CHECK (position BETWEEN 0 AND 1), -- o'xshashlar ichida ulushi: 0 — eng yomon
    shortage  double precision,                 -- benchmarkka yetish uchun kerakli son
    status    text             NOT NULL CHECK (status IN ('behind', 'typical', 'ahead')),
    PRIMARY KEY (job_id, district, metric)
);

CREATE TABLE ml.district_peer (
    job_id   bigint           NOT NULL REFERENCES ml.job ON DELETE CASCADE,
    district integer          NOT NULL REFERENCES ref.district,
    peer     integer          NOT NULL REFERENCES ref.district CHECK (peer <> district),
    rank     smallint         NOT NULL,
    distance double precision NOT NULL,
    PRIMARY KEY (job_id, district, peer)
);
