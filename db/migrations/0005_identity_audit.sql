-- Foydalanuvchilar, sessiyalar, API kalitlari va o'zgarmas audit jurnali.

CREATE SCHEMA iam;

CREATE TYPE iam.role AS ENUM (
    'researcher', 'agency', 'regional', 'operator', 'methodologist', 'admin'
);

CREATE TABLE iam.org (
    id      bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    name_uz text    NOT NULL UNIQUE,
    kind    text    NOT NULL CHECK (kind IN ('ministry', 'agency', 'khokimiyat', 'research', 'other')),
    region  integer REFERENCES ref.region
);

CREATE TABLE iam.app_user (
    id              bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    login           text        NOT NULL UNIQUE CHECK (login ~ '^[a-z0-9._-]{3,64}$'),
    full_name       text        NOT NULL,
    email           text,
    role            iam.role    NOT NULL,
    org_id          bigint REFERENCES iam.org,
    region          integer REFERENCES ref.region,
    password_hash   text,                          -- NULL — faqat OneID orqali kiradi
    oneid_subject   text UNIQUE,
    active          boolean     NOT NULL DEFAULT true,
    failed_attempts smallint    NOT NULL DEFAULT 0,
    locked_until    timestamptz,
    password_set_at timestamptz,
    last_login_at   timestamptz,
    created_at      timestamptz NOT NULL DEFAULT now(),
    CHECK (password_hash IS NOT NULL OR oneid_subject IS NOT NULL),
    CHECK (role <> 'regional' OR region IS NOT NULL),
    CHECK (role <> 'agency' OR org_id IS NOT NULL)
);

CREATE TABLE iam.session (
    token_hash  bytea PRIMARY KEY,
    user_id     bigint      NOT NULL REFERENCES iam.app_user ON DELETE CASCADE,
    created_at  timestamptz NOT NULL DEFAULT now(),
    expires_at  timestamptz NOT NULL,
    last_seen   timestamptz NOT NULL DEFAULT now(),
    ip          inet,
    user_agent  text,
    revoked_at  timestamptz
);

CREATE INDEX session_user_idx ON iam.session (user_id);

CREATE TABLE iam.api_key (
    id         bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    user_id    bigint      NOT NULL REFERENCES iam.app_user ON DELETE CASCADE,
    name       text        NOT NULL,
    prefix     text        NOT NULL UNIQUE,
    key_hash   bytea       NOT NULL,
    hourly_limit integer   NOT NULL DEFAULT 1000 CHECK (hourly_limit > 0),
    created_at timestamptz NOT NULL DEFAULT now(),
    last_used  timestamptz,
    revoked_at timestamptz
);

CREATE TABLE iam.login_attempt (
    id        bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    login     text        NOT NULL,
    ip        inet,
    success   boolean     NOT NULL,
    reason    text,
    at        timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX login_attempt_login_idx ON iam.login_attempt (login, at DESC);

CREATE SCHEMA audit;

-- Har bir yozuv oldingisining xeshini saqlaydi (hash zanjiri): o'chirish yoki
-- tahrirlash zanjirni buzadi va tekshiruvda aniqlanadi.
CREATE TABLE audit.event (
    id          bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    at          timestamptz NOT NULL DEFAULT now(),
    actor_id    bigint,
    actor_role  text,
    action      text        NOT NULL,
    object_type text        NOT NULL,
    object_id   text,
    ip          inet,
    details     jsonb       NOT NULL DEFAULT '{}',
    prev_hash   bytea,
    hash        bytea       NOT NULL
);

CREATE INDEX event_object_idx ON audit.event (object_type, object_id);
CREATE INDEX event_actor_idx ON audit.event (actor_id, at DESC);

CREATE TABLE audit.signature (
    id           bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    user_id      bigint      NOT NULL REFERENCES iam.app_user,
    provider     text        NOT NULL CHECK (provider IN ('eimzo', 'eimzo-mock')),
    object_type  text        NOT NULL,
    object_id    text        NOT NULL,
    payload_hash bytea       NOT NULL,
    signature    bytea       NOT NULL,
    certificate  jsonb       NOT NULL DEFAULT '{}',
    signed_at    timestamptz NOT NULL DEFAULT now()
);

CREATE FUNCTION audit.forbid_change() RETURNS trigger
    LANGUAGE plpgsql AS $$
BEGIN
    RAISE EXCEPTION 'audit jurnali o''zgarmas: % taqiqlangan', TG_OP
        USING ERRCODE = 'insufficient_privilege';
END;
$$;

CREATE TRIGGER event_immutable BEFORE UPDATE OR DELETE ON audit.event
    FOR EACH ROW EXECUTE FUNCTION audit.forbid_change();
CREATE TRIGGER event_no_truncate BEFORE TRUNCATE ON audit.event
    FOR EACH STATEMENT EXECUTE FUNCTION audit.forbid_change();
CREATE TRIGGER signature_immutable BEFORE UPDATE OR DELETE ON audit.signature
    FOR EACH ROW EXECUTE FUNCTION audit.forbid_change();

ALTER TABLE calc.run
    ADD CONSTRAINT run_signature_fk FOREIGN KEY (signature_id) REFERENCES audit.signature;
