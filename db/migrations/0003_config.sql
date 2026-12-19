-- Metodologik konfiguratsiya: chegara qiymatlari (goalpost) va strategik kompas.

CREATE SCHEMA cfg;

-- Chegara qiymatlari ikki kishi qoidasi bilan tasdiqlanadi: taklif qilgan va tasdiqlagan
-- foydalanuvchi bir xil bo'lishi mumkin emas (seed yozuvlari bundan mustasno, proposed_by NULL).
CREATE TYPE cfg.goalpost_status AS ENUM ('proposed', 'approved', 'rejected', 'superseded');

CREATE TABLE cfg.goalpost (
    id          bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    methodology text                NOT NULL REFERENCES ref.methodology_version,
    indicator   text                NOT NULL REFERENCES ref.indicator ON UPDATE CASCADE,
    p5          double precision    NOT NULL,
    p95         double precision    NOT NULL CHECK (p95 >= p5),
    status      cfg.goalpost_status NOT NULL DEFAULT 'proposed',
    rationale   text,
    proposed_by bigint,
    proposed_at timestamptz         NOT NULL DEFAULT now(),
    decided_by  bigint,
    decided_at  timestamptz,
    CHECK (decided_by IS NULL OR proposed_by IS NULL OR decided_by <> proposed_by)
);

CREATE UNIQUE INDEX goalpost_one_approved_idx
    ON cfg.goalpost (methodology, indicator) WHERE status = 'approved';

CREATE TABLE cfg.compass (
    version     text PRIMARY KEY,
    source      text        NOT NULL,
    ref_year    smallint    NOT NULL,
    trend_rule  text        NOT NULL,
    notes       jsonb       NOT NULL DEFAULT '{}',
    is_current  boolean     NOT NULL DEFAULT false,
    created_at  timestamptz NOT NULL DEFAULT now()
);

CREATE UNIQUE INDEX compass_single_current_idx ON cfg.compass (is_current) WHERE is_current;

CREATE TYPE cfg.instrument AS ENUM ('D', 'B', 'N', 'I');

CREATE TABLE cfg.dbni_base (
    compass    text           NOT NULL REFERENCES cfg.compass ON DELETE CASCADE,
    direction  text           NOT NULL REFERENCES ref.direction,
    instrument cfg.instrument NOT NULL,
    share      numeric(4, 3)  NOT NULL CHECK (share BETWEEN 0 AND 1),
    PRIMARY KEY (compass, direction, instrument)
);

CREATE TABLE cfg.cluster (
    compass   text     NOT NULL REFERENCES cfg.compass ON DELETE CASCADE,
    code      text     NOT NULL CHECK (code ~ '^K[1-9]$'),
    sort      smallint NOT NULL,
    min_hithi double precision,                         -- NULL — eng quyi klaster
    name_uz   text     NOT NULL,
    name_ru   text     NOT NULL,
    name_en   text     NOT NULL,
    PRIMARY KEY (compass, code)
);

CREATE TABLE cfg.cluster_coef (
    compass    text           NOT NULL,
    cluster    text           NOT NULL,
    instrument cfg.instrument NOT NULL,
    kappa      numeric(4, 2)  NOT NULL CHECK (kappa > 0),
    PRIMARY KEY (compass, cluster, instrument),
    FOREIGN KEY (compass, cluster) REFERENCES cfg.cluster ON DELETE CASCADE
);

CREATE TABLE cfg.trend_coef (
    compass    text           NOT NULL REFERENCES cfg.compass ON DELETE CASCADE,
    trend      text           NOT NULL CHECK (trend IN ('T+', 'T-')),
    instrument cfg.instrument NOT NULL,
    tau        numeric(4, 2)  NOT NULL CHECK (tau > 0),
    PRIMARY KEY (compass, trend, instrument)
);

CREATE TABLE cfg.expert_mix (
    compass    text           NOT NULL REFERENCES cfg.compass ON DELETE CASCADE,
    state      text           NOT NULL CHECK (state ~ '^K[1-9]\+T[+-]$'),
    instrument cfg.instrument NOT NULL,
    percent    numeric(5, 2)  NOT NULL CHECK (percent BETWEEN 0 AND 100),
    PRIMARY KEY (compass, state, instrument)
);

CREATE TABLE cfg.setting (
    key        text PRIMARY KEY,
    value      jsonb       NOT NULL,
    updated_by bigint,
    updated_at timestamptz NOT NULL DEFAULT now()
);
