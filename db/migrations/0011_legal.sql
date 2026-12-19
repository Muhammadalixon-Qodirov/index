-- Qaror va topshiriqlar moduli: lex.uz hujjatlari, ulardan ajratilgan topshiriqlar,
-- mas'ullarga xabarnoma va «tanishdim» nazorati. Hujjatlar indeks hisobiga kirmaydi.

CREATE SCHEMA legal;

-- Ijrochilar reyestri. h-<soato> — hudud hokimligi, h-all — «viloyatlar hokimliklari» umumiy iborasi.
CREATE TABLE legal.executor (
    code    text PRIMARY KEY,
    kind    text    NOT NULL,
    sort    integer NOT NULL,
    name_uz text    NOT NULL,
    name_ru text    NOT NULL,
    name_en text    NOT NULL,
    aliases text[]  NOT NULL DEFAULT '{}',
    region  integer REFERENCES ref.region
);

CREATE TABLE legal.direction_keyword (
    direction text PRIMARY KEY REFERENCES ref.direction,
    words     text[] NOT NULL
);

ALTER TABLE iam.org ADD COLUMN executor text REFERENCES legal.executor;

-- no_text    — lex.uz da hozircha faqat PDF, matn keyin olinadi
-- new        — topshiriqlar ajratilgan, operator tekshiruvini kutmoqda
-- sent       — tekshirilgan va mas'ullarga yuborilgan
-- irrelevant — INDEX yo'nalishlariga aloqasi yo'q
CREATE TYPE legal.document_status AS ENUM ('no_text', 'new', 'sent', 'irrelevant');

CREATE TABLE legal.document (
    id           bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    lex_id       bigint                NOT NULL UNIQUE,
    kind         text                  NOT NULL CHECK (kind IN ('law', 'decree', 'resolution', 'government')),
    number       text                  NOT NULL,
    title        text                  NOT NULL,
    adopted      date                  NOT NULL,
    effective    date,
    status       legal.document_status NOT NULL,
    content_hash text,
    revision     integer               NOT NULL DEFAULT 1, -- manbada matn o'zgargan sari oshadi
    checked_at   timestamptz           NOT NULL DEFAULT now(),
    decided_at   timestamptz,
    decided_by   bigint REFERENCES iam.app_user,
    note         text,
    created_at   timestamptz           NOT NULL DEFAULT now(),
    CHECK (status = 'no_text' OR status = 'irrelevant' OR content_hash IS NOT NULL)
);

CREATE INDEX document_status_idx ON legal.document (status, adopted DESC);

CREATE TABLE legal.paragraph (
    document bigint   NOT NULL REFERENCES legal.document ON DELETE CASCADE,
    idx      smallint NOT NULL,
    lex_id   bigint   NOT NULL,          -- hujjatdagi aniq joyga havola (#-id)
    heading  boolean  NOT NULL,
    body     text     NOT NULL,
    PRIMARY KEY (document, idx)
);

CREATE TABLE legal.task (
    id            bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    document      bigint   NOT NULL REFERENCES legal.document ON DELETE CASCADE,
    paragraph     smallint NOT NULL,
    clause        text     NOT NULL,
    context       text     NOT NULL DEFAULT '',
    body          text     NOT NULL,
    details       text[]   NOT NULL DEFAULT '{}',
    deadline      date,
    deadline_text text,
    deadline_kind text CHECK (deadline_kind IN ('date', 'period', 'year', 'recurring')),
    funding       text,
    direction     text REFERENCES ref.direction,
    all_regions   boolean  NOT NULL DEFAULT false,
    active        boolean  NOT NULL DEFAULT true,  -- false — operator topshiriq emas deb belgilagan
    edited_by     bigint REFERENCES iam.app_user,
    edited_at     timestamptz,
    FOREIGN KEY (document, paragraph) REFERENCES legal.paragraph ON DELETE CASCADE
);

CREATE INDEX task_document_idx ON legal.task (document);
CREATE INDEX task_deadline_idx ON legal.task (deadline) WHERE active;

CREATE TABLE legal.task_executor (
    task     bigint   NOT NULL REFERENCES legal.task ON DELETE CASCADE,
    sort     smallint NOT NULL,
    executor text REFERENCES legal.executor,      -- NULL — reyestrda yo'q tashkilot
    name     text     NOT NULL,
    lead     boolean  NOT NULL,
    PRIMARY KEY (task, sort)
);

CREATE INDEX task_executor_idx ON legal.task_executor (executor);

CREATE TABLE legal.task_region (
    task   bigint  NOT NULL REFERENCES legal.task ON DELETE CASCADE,
    region integer NOT NULL REFERENCES ref.region,
    PRIMARY KEY (task, region)
);

CREATE INDEX task_region_idx ON legal.task_region (region);

-- Tanishish belgisi aynan o'qilgan tahrirga qo'yiladi: hujjat o'zgarsa, qayta tanishish kerak.
CREATE TABLE legal.receipt (
    document     bigint      NOT NULL REFERENCES legal.document ON DELETE CASCADE,
    user_id      bigint      NOT NULL REFERENCES iam.app_user ON DELETE CASCADE,
    revision     integer     NOT NULL,
    opened_at    timestamptz NOT NULL DEFAULT now(),
    acked_at     timestamptz,
    signature_id bigint REFERENCES audit.signature,
    PRIMARY KEY (document, user_id, revision)
);

CREATE TABLE legal.notice (
    id         bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    user_id    bigint      NOT NULL REFERENCES iam.app_user ON DELETE CASCADE,
    document   bigint      NOT NULL REFERENCES legal.document ON DELETE CASCADE,
    task       bigint REFERENCES legal.task ON DELETE CASCADE,
    kind       text        NOT NULL CHECK (kind IN ('new', 'changed', 'unread', 'due')),
    revision   integer     NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    read_at    timestamptz,
    mailed_at  timestamptz,
    UNIQUE NULLS NOT DISTINCT (user_id, document, task, kind, revision)
);

CREATE INDEX notice_unread_idx ON legal.notice (user_id) WHERE read_at IS NULL;

-- Foydalanuvchiga tegishli topshiriqlar:
--   hududiy nazoratchi — hududiga taalluqli barcha topshiriqlar;
--   idoraviy foydalanuvchi — tashkiloti ijrochi yoki hamijrochi bo'lganlar.
-- own — foydalanuvchining o'z idorasi (hududiy nazoratchi uchun — hudud hokimligi) ijrochi ekani.
CREATE VIEW legal.user_task AS
WITH member AS (
    SELECT u.id, u.role, u.region AS region, o.executor,
           CASE WHEN u.role = 'regional' THEN 'h-' || u.region ELSE o.executor END AS self
    FROM iam.app_user u LEFT JOIN iam.org o ON o.id = u.org_id
    WHERE u.active AND u.role IN ('regional', 'agency')
), hit AS (
    SELECT m.id AS user_id, m.role, t.id AS task, t.document,
           EXISTS (SELECT 1 FROM legal.task_region r WHERE r.task = t.id
                   AND r.region = coalesce(CASE WHEN m.role = 'regional' THEN m.region END, e.region)) AS in_region,
           t.all_regions,
           EXISTS (SELECT 1 FROM legal.task_executor x WHERE x.task = t.id AND x.executor = m.self) AS named,
           EXISTS (SELECT 1 FROM legal.task_executor x WHERE x.task = t.id AND x.executor = 'h-all') AS every,
           e.region IS NOT NULL AS khokimiyat
    FROM member m
    CROSS JOIN legal.task t
    JOIN legal.document d ON d.id = t.document AND d.status = 'sent'
    LEFT JOIN legal.executor e ON e.code = m.self
    WHERE t.active
)
SELECT user_id, task, document,
       named OR (khokimiyat AND every AND (all_regions OR in_region)) AS own
FROM hit
WHERE named OR (khokimiyat AND every AND (all_regions OR in_region))
   OR (role = 'regional' AND (all_regions OR in_region));
