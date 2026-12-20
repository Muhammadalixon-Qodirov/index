package seed

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/jackc/pgx/v5"
)

// loadChanges metodologiya versiyalari indikatorlar ro'yxatini qanday o'zgartirishini yozadi.
func loadChanges(ctx context.Context, tx pgx.Tx, dir string, st *Stats) error {
	rows, err := readCSV(filepath.Join(dir, "methodology_changes.csv"))
	if err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `DELETE FROM ref.methodology_change`); err != nil {
		return err
	}
	for _, r := range rows {
		if _, err := tx.Exec(ctx, `
			INSERT INTO ref.methodology_change (methodology, indicator, change, reason, other) VALUES ($1, $2, $3, $4, $5)`,
			r["methodology"], r["indicator"], r["change"], r["reason"], nullable(r["other"])); err != nil {
			return fmt.Errorf("%s: %w", r["indicator"], err)
		}
		st.Changes++
	}
	return nil
}

// loadHeadline bosh sahifadagi ko'rsatkichlar, ularning manbalari va respublika qiymatlarini yozadi
// (tools/headline.py natijasi). Hududiy qiymatlar umumiy kuzatuvlar bilan birga yuklanadi.
func loadHeadline(ctx context.Context, tx pgx.Tx, dir string, st *Stats) error {
	if _, err := tx.Exec(ctx, `TRUNCATE ref.headline, ref.siat_source, obs.headline_value`); err != nil {
		return err
	}
	rows, err := readCSV(filepath.Join(dir, "headline_sources.csv"))
	if err != nil {
		return err
	}
	known := map[string]bool{}
	for _, r := range rows {
		if _, err := tx.Exec(ctx, `
			INSERT INTO ref.siat_source (dataset, name_uz, unit_uz, url, fetched, sha256) VALUES ($1, $2, $3, $4, $5::text::date, $6)`,
			atoi(r["dataset"]), r["name_uz"], nullable(r["unit_uz"]), r["url"], r["fetched"], r["sha256"]); err != nil {
			return fmt.Errorf("to'plam %s: %w", r["dataset"], err)
		}
		known[r["dataset"]] = true
	}
	if rows, err = readCSV(filepath.Join(dir, "headline_indicators.csv")); err != nil {
		return err
	}
	for _, r := range rows {
		var sets []int
		for _, d := range strings.Fields(r["datasets"]) {
			// Ishsizlar va go'daklar o'limi soni reyestrdagi indikatorlardan olinadi, ularning manbasi bog'lanishda.
			if known[d] {
				sets = append(sets, atoi(d))
			}
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO ref.headline (indicator, sort, name_uz, name_ru, name_en, unit_uz, unit_ru, unit_en, digits, people, counted, datasets)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12)`,
			r["indicator"], atoi(r["sort"]), r["name_uz"], r["name_ru"], r["name_en"], r["unit_uz"], r["unit_ru"], r["unit_en"],
			atoi(r["digits"]), r["people"], nullable(r["counted"]), sets); err != nil {
			return fmt.Errorf("%s: %w", r["indicator"], err)
		}
		st.Headlines++
	}
	// SIAT bog'lanishi yo'q yangi indikatorlarning ruscha va inglizcha nomi.
	if rows, err = readCSV(filepath.Join(dir, "indicator_translations.csv")); err != nil {
		return err
	}
	for _, r := range rows {
		if _, err := tx.Exec(ctx, `UPDATE ref.indicator SET name_ru = $2, name_en = $3 WHERE code = $1`,
			r["indicator"], r["name_ru"], r["name_en"]); err != nil {
			return err
		}
	}
	if rows, err = readCSV(filepath.Join(dir, "headline_values.csv")); err != nil {
		return err
	}
	batch := make([][]any, len(rows))
	for i, r := range rows {
		batch[i] = []any{r["series"], int32(atoi(r["region"])), int16(atoi(r["year"])), nullFloat(r["value"])}
	}
	_, err = tx.CopyFrom(ctx, pgx.Identifier{"obs", "headline_value"}, []string{"series", "region", "year", "value"}, pgx.CopyFromRows(batch))
	return err
}
