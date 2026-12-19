package seed

import (
	"context"

	"github.com/jackc/pgx/v5"

	"github.com/Muhammadalixon-Qodirov/index/core/internal/legal"
)

// loadExecutors ijrochilar reyestrini va yo'nalishlarning kalit so'zlarini yozadi. Hokimliklar
// hududlar ro'yxatidan hosil qilinadi.
func loadExecutors(ctx context.Context, tx pgx.Tx, dir string, st *Stats) error {
	list, err := legal.ReadExecutors(dir)
	if err != nil {
		return err
	}
	for i, e := range list {
		if e.Aliases == nil {
			e.Aliases = []string{}
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO legal.executor (code, kind, sort, name_uz, name_ru, name_en, aliases) VALUES ($1, $2, $3, $4, $5, $6, $7)
			ON CONFLICT (code) DO UPDATE SET kind = EXCLUDED.kind, sort = EXCLUDED.sort, name_uz = EXCLUDED.name_uz,
				name_ru = EXCLUDED.name_ru, name_en = EXCLUDED.name_en, aliases = EXCLUDED.aliases`,
			e.Code, e.Kind, i, e.NameUz, e.NameRu, e.NameEn, e.Aliases); err != nil {
			return err
		}
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO legal.executor (code, kind, sort, name_uz, name_ru, name_en, region)
		SELECT 'h-' || soato, 'khokimiyat', 1000 + sort,
			CASE soato WHEN 1735 THEN 'Qoraqalpog''iston Respublikasi Vazirlar Kengashi' ELSE name_uz || ' hokimligi' END,
			CASE soato WHEN 1735 THEN 'Совет Министров Республики Каракалпакстан' ELSE 'Хокимият: ' || name_ru END,
			CASE soato WHEN 1735 THEN 'Council of Ministers of Karakalpakstan' ELSE 'Khokimiyat: ' || name_en END, soato
		FROM ref.region
		UNION ALL SELECT $1, 'khokimiyat', 1000, 'Viloyatlar hokimliklari', 'Хокимияты областей', 'Regional khokimiyats', NULL
		ON CONFLICT (code) DO UPDATE SET sort = EXCLUDED.sort, name_uz = EXCLUDED.name_uz, name_ru = EXCLUDED.name_ru,
			name_en = EXCLUDED.name_en`, legal.AllKhokimiyats); err != nil {
		return err
	}
	words, err := legal.ReadKeywords(dir)
	if err != nil {
		return err
	}
	for _, w := range words {
		if _, err := tx.Exec(ctx, `INSERT INTO legal.direction_keyword (direction, words) VALUES ($1, $2)
			ON CONFLICT (direction) DO UPDATE SET words = EXCLUDED.words`, w.Code, w.Keywords); err != nil {
			return err
		}
	}
	return tx.QueryRow(ctx, `SELECT count(*) FROM legal.executor`).Scan(&st.Executors)
}

// loadDocuments paketdagi hujjatlarni tekshiruv navbatiga qo'shadi. Bazada bor hujjatga tegilmaydi:
// u keyinroq lex.uz dan yangilangan yoki operator tuzatgan bo'lishi mumkin.
func loadDocuments(ctx context.Context, tx pgx.Tx, dir string, st *Stats) error {
	docs, err := legal.ReadDocuments(dir)
	if err != nil {
		return err
	}
	x, err := legal.LoadExtractor(ctx, tx)
	if err != nil {
		return err
	}
	for _, d := range docs {
		var exists bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM legal.document WHERE lex_id = $1)`, d.LexID).Scan(&exists); err != nil {
			return err
		}
		if !exists {
			if _, _, err := legal.Save(ctx, tx, x, d); err != nil {
				return err
			}
		}
	}
	return tx.QueryRow(ctx, `SELECT count(*) FROM legal.document`).Scan(&st.Documents)
}
