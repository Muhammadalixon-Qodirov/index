-- Bosh sahifadagi 10 asosiy ko'rsatkich va metodologiya versiyalari orasidagi farq.

-- Versiya faol indikatorlar ro'yxatiga nimani qo'shadi yoki undan nimani chiqaradi.
CREATE TABLE ref.methodology_change (
    methodology text NOT NULL REFERENCES ref.methodology_version,
    indicator   text NOT NULL REFERENCES ref.indicator,
    change      text NOT NULL CHECK (change IN ('added', 'removed')),
    reason      text NOT NULL CHECK (reason IN ('new', 'duplicate', 'replaced')),
    other       text REFERENCES ref.indicator,
    PRIMARY KEY (methodology, indicator),
    CHECK ((reason = 'new') = (change = 'added')),
    CHECK (change = 'added' OR other IS NOT NULL)
);

COMMENT ON COLUMN ref.methodology_change.other IS 'Hisobda qolgan yoki o''rniga kelgan indikator';

CREATE TABLE ref.siat_source (
    dataset int PRIMARY KEY,
    name_uz text NOT NULL,
    unit_uz text,
    url     text NOT NULL,
    fetched date NOT NULL,
    sha256  text NOT NULL CHECK (sha256 ~ '^[0-9a-f]{64}$')
);

CREATE TABLE ref.headline (
    indicator text PRIMARY KEY REFERENCES ref.indicator,
    sort      smallint NOT NULL UNIQUE,
    name_uz   text     NOT NULL,
    name_ru   text     NOT NULL,
    name_en   text     NOT NULL,
    unit_uz   text     NOT NULL,
    unit_ru   text     NOT NULL,
    unit_en   text     NOT NULL,
    digits    smallint NOT NULL,
    people    text     NOT NULL CHECK (people IN ('worse', 'share', 'rest', 'children', 'count')),
    counted   text REFERENCES ref.indicator,
    datasets  int[]    NOT NULL,
    CHECK ((people = 'count') = (counted IS NOT NULL))
);

COMMENT ON COLUMN ref.headline.people IS
    'Ta''sirlangan aholini hisoblash usuli, core/internal/headline paketiga qarang';

-- Hudud reyestriga kirmaydigan qatorlar: respublika qiymati (region = 1700) va yordamchi sonlar.
CREATE TABLE obs.headline_value (
    series text     NOT NULL,
    region int      NOT NULL,
    year   smallint NOT NULL,
    value  double precision NOT NULL,
    PRIMARY KEY (series, region, year)
);
