-- Hisob sikli natijalari. Har bir sikl (run) o'zgarmas: qayta hisob yangi run yaratadi.

CREATE SCHEMA calc;

CREATE TYPE calc.run_status AS ENUM ('queued', 'running', 'succeeded', 'failed', 'published', 'withdrawn');

CREATE TABLE calc.run (
    id           bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    methodology  text            NOT NULL REFERENCES ref.methodology_version,
    compass      text            NOT NULL REFERENCES cfg.compass,
    status       calc.run_status NOT NULL DEFAULT 'queued',
    input_hash   text CHECK (input_hash ~ '^[0-9a-f]{64}$'),
    params       jsonb           NOT NULL DEFAULT '{}',
    summary      jsonb           NOT NULL DEFAULT '{}',
    error        text,
    created_by   bigint,
    created_at   timestamptz     NOT NULL DEFAULT now(),
    started_at   timestamptz,
    finished_at  timestamptz,
    published_at timestamptz,
    published_by bigint,
    signature_id bigint
);

-- Bir metodologiya uchun bir vaqtda faqat bitta rasmiy (e'lon qilingan) natija.
CREATE UNIQUE INDEX run_single_published_idx ON calc.run (methodology) WHERE status = 'published';

CREATE TABLE calc.run_stage (
    run_id      bigint      NOT NULL REFERENCES calc.run ON DELETE CASCADE,
    stage       smallint    NOT NULL CHECK (stage BETWEEN 1 AND 10),
    name        text        NOT NULL,
    status      text        NOT NULL CHECK (status IN ('pending', 'running', 'done', 'failed', 'skipped')),
    message     text,
    metrics     jsonb       NOT NULL DEFAULT '{}',
    started_at  timestamptz,
    finished_at timestamptz,
    PRIMARY KEY (run_id, stage)
);

CREATE TABLE calc.indicator_goalpost (
    run_id         bigint           NOT NULL REFERENCES calc.run ON DELETE CASCADE,
    indicator      text             NOT NULL REFERENCES ref.indicator ON UPDATE CASCADE,
    p5             double precision NOT NULL,
    p95            double precision NOT NULL,
    imputed_share  double precision NOT NULL,
    included       boolean          NOT NULL,
    reason         text,
    PRIMARY KEY (run_id, indicator)
);

CREATE TABLE calc.indicator_score (
    run_id    bigint           NOT NULL REFERENCES calc.run ON DELETE CASCADE,
    indicator text             NOT NULL,
    region    integer          NOT NULL REFERENCES ref.region,
    year      smallint         NOT NULL,
    value     double precision,             -- to'ldirilgan qiymat (NULL — ma'lumot yo'q)
    imputed   boolean          NOT NULL,
    score     double precision,
    PRIMARY KEY (run_id, indicator, region, year),
    FOREIGN KEY (run_id, indicator) REFERENCES calc.indicator_goalpost ON DELETE CASCADE
);

CREATE TABLE calc.direction_score (
    run_id    bigint           NOT NULL REFERENCES calc.run ON DELETE CASCADE,
    direction text             NOT NULL REFERENCES ref.direction,
    region    integer          NOT NULL REFERENCES ref.region,
    year      smallint         NOT NULL,
    score     double precision,
    PRIMARY KEY (run_id, direction, region, year)
);

CREATE TABLE calc.hithi (
    run_id  bigint           NOT NULL REFERENCES calc.run ON DELETE CASCADE,
    region  integer          NOT NULL REFERENCES ref.region,
    year    smallint         NOT NULL,
    value   double precision NOT NULL,
    rank    smallint         NOT NULL,
    cluster text,
    PRIMARY KEY (run_id, region, year)
);

CREATE TABLE calc.region_state (
    run_id      bigint           NOT NULL REFERENCES calc.run ON DELETE CASCADE,
    region      integer          NOT NULL REFERENCES ref.region,
    cluster     text             NOT NULL,
    trend       text             NOT NULL CHECK (trend IN ('T+', 'T-')),
    growth_rate double precision NOT NULL,
    PRIMARY KEY (run_id, region)
);

CREATE TABLE calc.iti (
    run_id       bigint           NOT NULL REFERENCES calc.run ON DELETE CASCADE,
    year         smallint         NOT NULL,
    gini         double precision NOT NULL,
    theil        double precision NOT NULL,
    cv           double precision NOT NULL,
    williamson   double precision NOT NULL,
    gini_n       double precision NOT NULL,
    theil_n      double precision NOT NULL,
    cv_n         double precision NOT NULL,
    williamson_n double precision NOT NULL,
    value        double precision NOT NULL,
    level        text             NOT NULL,
    PRIMARY KEY (run_id, year)
);

CREATE TABLE calc.convergence (
    run_id    bigint NOT NULL REFERENCES calc.run ON DELETE CASCADE,
    scope     text   NOT NULL,           -- HITHI yoki yo'nalish kodi
    kind      text   NOT NULL CHECK (kind IN ('sigma', 'beta')),
    result    jsonb  NOT NULL,
    PRIMARY KEY (run_id, scope, kind)
);

CREATE TABLE calc.strategy_mix (
    run_id     bigint         NOT NULL REFERENCES calc.run ON DELETE CASCADE,
    region     integer        NOT NULL REFERENCES ref.region,
    direction  text           NOT NULL REFERENCES ref.direction,
    instrument cfg.instrument NOT NULL,
    share      double precision NOT NULL CHECK (share BETWEEN 0 AND 1),
    PRIMARY KEY (run_id, region, direction, instrument)
);
