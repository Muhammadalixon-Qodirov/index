-- Ma'lumot yig'ish: SIAT bog'lanishlari, xom javoblar, karantin va muammolarni takrorlamaslik.

-- Oraliq hisobotga kirgan qiymat keyin manbada qayta ko'rib chiqilsa yoki qo'lda almashtirilsa,
-- hisobotdagi asl qiymat shu ustunda muzlatiladi: 1.0 metodologiyasi har doim bir xil natija beradi.
ALTER TABLE obs.observation
    ADD COLUMN baseline_value double precision,
    ADD CHECK (baseline_value IS NULL OR in_baseline);

ALTER TABLE obs.ingest
    ADD COLUMN indicator text REFERENCES ref.indicator ON UPDATE CASCADE,
    ADD COLUMN dataset   text,
    ADD COLUMN document  jsonb,                          -- qo'lda kiritish asosi: nomi, raqami, sanasi
    ADD COLUMN stats     jsonb NOT NULL DEFAULT '{}';

CREATE INDEX ingest_started_idx ON obs.ingest (started_at DESC);

-- Manbadan kelgan javob (aloqa uchun shaxsiy ma'lumotlarsiz).
CREATE TABLE obs.raw_payload (
    ingest_id bigint PRIMARY KEY REFERENCES obs.ingest ON DELETE CASCADE,
    dataset   text   NOT NULL,
    sha256    text   NOT NULL CHECK (sha256 ~ '^[0-9a-f]{64}$'),
    body      jsonb  NOT NULL
);

-- Indikatorni SIAT to'plamiga bog'lash. Faqat operator tasdiqlagan bog'lanish yuklanadi.
CREATE TABLE ref.siat_binding (
    indicator    text PRIMARY KEY REFERENCES ref.indicator ON UPDATE CASCADE ON DELETE CASCADE,
    dataset      integer     NOT NULL CHECK (dataset > 0),
    status       text        NOT NULL DEFAULT 'proposed' CHECK (status IN ('proposed', 'confirmed')),
    evidence     jsonb,                                  -- oxirgi solishtiruv natijasi
    confirmed_by bigint REFERENCES iam.app_user,
    confirmed_at timestamptz,
    etag         text,                                   -- oxirgi yuklangan versiya
    checked_at   timestamptz,
    loaded_at    timestamptz,
    CHECK ((status = 'confirmed') = (confirmed_at IS NOT NULL))
);

-- fingerprint bir xil topilmani qayta ochmaydi: operator yopgan muammo qiymat o'zgarmaguncha yopiq.
-- pending — karantindagi (bazaga yozilmagan) qiymatlar.
ALTER TABLE obs.validation_issue
    ADD COLUMN fingerprint  text UNIQUE,
    ADD COLUMN last_seen_at timestamptz NOT NULL DEFAULT now(),
    ADD COLUMN ingest_id    bigint REFERENCES obs.ingest,
    ADD COLUMN pending      jsonb,
    ADD COLUMN action       text CHECK (action IN ('accept', 'reject', 'dismiss')),
    ADD CHECK (resolved_at IS NULL OR (resolution IS NOT NULL AND action IS NOT NULL));

CREATE INDEX validation_issue_indicator_idx ON obs.validation_issue (indicator) WHERE resolved_at IS NULL;
