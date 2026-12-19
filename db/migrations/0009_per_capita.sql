-- Metodologiya 1.2: mutlaq sonlar (o'qituvchilar, muassasalar, bandlar soni...) 10 000 aholiga
-- keltiriladi, aks holda indeks yashash sharoitini emas, hududning kattaligini o'lchaydi.

ALTER TABLE ref.indicator
    ADD COLUMN absolute boolean NOT NULL DEFAULT false;

ALTER TABLE ref.methodology_version
    ADD COLUMN per_capita boolean NOT NULL DEFAULT false;

COMMENT ON COLUMN ref.indicator.absolute IS
    'Qiymat hudud aholisi bilan birga o''sadigan mutlaq son (nisbat yoki koeffitsiyent emas)';
COMMENT ON COLUMN ref.methodology_version.per_capita IS
    'true — mutlaq sonlar hisobdan oldin shu yilgi aholining har 10 000 kishisiga keltiriladi';
