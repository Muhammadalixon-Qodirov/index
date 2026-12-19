-- Xom kuzatuvlar, yuklash jurnali va validatsiya muammolari.

CREATE SCHEMA obs;

CREATE TYPE obs.ingest_status AS ENUM ('running', 'succeeded', 'failed');

CREATE TABLE obs.ingest (
    id           bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    source_code  text              NOT NULL REFERENCES ref.data_source,
    kind         text              NOT NULL,          -- seed | api | manual | file
    status       obs.ingest_status NOT NULL DEFAULT 'running',
    rows_read    integer           NOT NULL DEFAULT 0,
    rows_written integer           NOT NULL DEFAULT 0,
    message      text,
    created_by   bigint,
    started_at   timestamptz       NOT NULL DEFAULT now(),
    finished_at  timestamptz
);

-- origin: source — manbadan; manual — operator kiritgan (hujjat rekvizitlari bilan).
-- To'ldirilgan (imputatsiya) qiymatlar bu yerda saqlanmaydi: ular har bir hisob siklida
-- calc.indicator_score ga belgi bilan yoziladi.
CREATE TYPE obs.origin AS ENUM ('source', 'manual');

CREATE TABLE obs.observation (
    indicator  text             NOT NULL REFERENCES ref.indicator ON UPDATE CASCADE,
    region     integer          NOT NULL REFERENCES ref.region,
    year       smallint         NOT NULL CHECK (year BETWEEN 1990 AND 2100),
    value      double precision NOT NULL CHECK (value = value),  -- NaN taqiqlanadi
    origin     obs.origin       NOT NULL DEFAULT 'source',
    in_baseline boolean         NOT NULL DEFAULT false,
    ingest_id  bigint REFERENCES obs.ingest,
    doc_ref    text,
    entered_by bigint,
    updated_at timestamptz      NOT NULL DEFAULT now(),
    PRIMARY KEY (indicator, region, year),
    CHECK (origin <> 'manual' OR doc_ref IS NOT NULL)
);

CREATE INDEX observation_region_year_idx ON obs.observation (region, year);

CREATE TYPE obs.severity AS ENUM ('info', 'warning', 'error', 'critical');

CREATE TABLE obs.validation_issue (
    id          bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    rule        text         NOT NULL,
    severity    obs.severity NOT NULL,
    indicator   text REFERENCES ref.indicator ON UPDATE CASCADE,
    region      integer REFERENCES ref.region,
    year        smallint,
    message     text         NOT NULL,
    details     jsonb        NOT NULL DEFAULT '{}',
    detected_at timestamptz  NOT NULL DEFAULT now(),
    resolved_at timestamptz,
    resolved_by bigint,
    resolution  text
);

CREATE INDEX validation_issue_open_idx ON obs.validation_issue (severity) WHERE resolved_at IS NULL;
