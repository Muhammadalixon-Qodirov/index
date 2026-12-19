-- Reyestrlar: hududlar, yo'nalishlar, indikatorlar, manbalar, metodologiya versiyalari.

CREATE SCHEMA ref;

CREATE TABLE ref.region (
    soato               integer PRIMARY KEY,
    iso                 text        NOT NULL UNIQUE CHECK (iso ~ '^UZ-[A-Z]{2}$'),
    slug                text        NOT NULL UNIQUE CHECK (slug ~ '^[a-z0-9-]+$'),
    name_uz             text        NOT NULL,
    name_ru             text        NOT NULL,
    name_en             text        NOT NULL,
    population_thousand numeric(10, 1),
    sort                smallint    NOT NULL,
    geometry            jsonb,
    updated_at          timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE ref.pillar (
    code    text PRIMARY KEY,
    sort    smallint NOT NULL,
    name_uz text     NOT NULL,
    name_ru text     NOT NULL,
    name_en text     NOT NULL
);

CREATE TABLE ref.direction (
    code       text PRIMARY KEY CHECK (code ~ '^[A-Z]{2}$'),
    sort       smallint    NOT NULL,
    name_uz    text        NOT NULL,
    name_ru    text        NOT NULL,
    name_en    text        NOT NULL,
    pillar     text        NOT NULL REFERENCES ref.pillar,
    color      text        NOT NULL CHECK (color ~ '^#[0-9a-f]{6}$'),
    updated_at timestamptz NOT NULL DEFAULT now()
);

CREATE TYPE ref.source_access AS ENUM ('open', 'agreement', 'permission');
CREATE TYPE ref.source_mode AS ENUM ('api', 'scrape', 'manual', 'mock');

CREATE TABLE ref.data_source (
    code     text PRIMARY KEY,
    name_uz  text              NOT NULL,
    url      text,
    provides text              NOT NULL,
    access   ref.source_access NOT NULL,
    mode     ref.source_mode   NOT NULL,
    in_index boolean           NOT NULL,
    note     text
);

CREATE TYPE ref.orientation AS ENUM ('P', 'N', 'U');
CREATE TYPE ref.indicator_status AS ENUM ('draft', 'active', 'excluded');

CREATE TABLE ref.indicator (
    code             text PRIMARY KEY CHECK (code ~ '^[A-Z]{2}-[0-9]{3}$'),
    direction        text                 NOT NULL REFERENCES ref.direction,
    ordinal          smallint             NOT NULL,
    name_uz          text                 NOT NULL,
    name_ru          text,
    name_en          text,
    unit_uz          text,
    orientation      ref.orientation      NOT NULL,
    optimum          double precision,
    status           ref.indicator_status NOT NULL DEFAULT 'draft',
    exclusion_reason text,
    source_code      text REFERENCES ref.data_source,
    source_ref       text,
    created_at       timestamptz          NOT NULL DEFAULT now(),
    updated_at       timestamptz          NOT NULL DEFAULT now(),
    UNIQUE (direction, ordinal),
    CHECK (orientation <> 'U' OR optimum IS NOT NULL),
    CHECK (status <> 'excluded' OR exclusion_reason IS NOT NULL)
);

CREATE INDEX indicator_direction_idx ON ref.indicator (direction);

-- Metodologiya versiyasi hisob qaysi kuzatuvlar to'plami ustida yurishini belgilaydi:
-- 'baseline' — faqat oraliq hisobotga kirgan qiymatlar, 'full' — to'liq panel.
CREATE TYPE ref.panel_scope AS ENUM ('baseline', 'full');

CREATE TABLE ref.methodology_version (
    version      text PRIMARY KEY CHECK (version ~ '^[0-9]+\.[0-9]+$'),
    title        text            NOT NULL,
    description  text            NOT NULL,
    panel_scope  ref.panel_scope NOT NULL,
    first_year   smallint        NOT NULL,
    last_year    smallint        NOT NULL CHECK (last_year >= first_year),
    epsilon      double precision NOT NULL DEFAULT 0.1 CHECK (epsilon > 0),
    is_current   boolean         NOT NULL DEFAULT false,
    published_at timestamptz
);

CREATE UNIQUE INDEX methodology_single_current_idx ON ref.methodology_version (is_current) WHERE is_current;
