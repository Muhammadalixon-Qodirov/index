// Package seed data/ katalogidagi boshlang'ich ma'lumot paketini bazaga yuklaydi.
//
// Yuklash bitta tranzaksiyada bajariladi va qayta ishga tushirilsa natija o'zgarmaydi:
// reyestrlar yangilanadi (upsert), manbadan kelgan kuzatuvlar to'liq almashtiriladi,
// operator qo'lda kiritgan (origin = 'manual') va SIAT dan yangilangan qiymatlar saqlanib qoladi.
package seed

import (
	"context"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Muhammadalixon-Qodirov/index/core/internal/dataset"
)

// Stats — yuklangan yozuvlar soni.
type Stats struct {
	Regions, Directions, Indicators, Sources int
	Observations, Goalposts, CompassCells    int
	Bindings                                 int // SIAT to'plami ma'lum indikatorlar
	Districts, DistrictValues                int
	Absolute                                 int // mutlaq sonli indikatorlar
	Executors, Documents                     int // qaror va topshiriqlar moduli
	Headlines, Changes                       int // asosiy ko'rsatkichlar va metodologiya versiyalari farqi
}

// Load dir katalogidan paketni o'qiydi va bazaga yozadi.
func Load(ctx context.Context, pool *pgxpool.Pool, dir string) (Stats, error) {
	var st Stats
	err := pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		steps := []struct {
			name string
			fn   func(context.Context, pgx.Tx, string, *Stats) error
		}{
			{"hududlar", loadRegions},
			{"yo'nalishlar", loadDirections},
			{"manbalar", loadSources},
			{"indikatorlar", loadIndicators},
			{"mutlaq sonlar", loadAbsolute},
			{"SIAT bog'lanishlari", loadBindings},
			{"metodologiya", loadMethodology},
			{"metodologiya farqlari", loadChanges},
			{"asosiy ko'rsatkichlar", loadHeadline},
			{"tumanlar", loadDistricts},
			{"kuzatuvlar", loadObservations},
			{"chegara qiymatlari", loadGoalposts},
			{"strategik kompas", loadCompass},
			{"ijrochilar reyestri", loadExecutors},
			{"hujjatlar", loadDocuments},
		}
		for _, s := range steps {
			if err := s.fn(ctx, tx, dir, &st); err != nil {
				return fmt.Errorf("%s: %w", s.name, err)
			}
		}
		return nil
	})
	return st, err
}

func loadRegions(ctx context.Context, tx pgx.Tx, dir string, st *Stats) error {
	rows, err := readCSV(filepath.Join(dir, "regions.csv"))
	if err != nil {
		return err
	}
	geoms, err := readGeometries(filepath.Join(dir, "geo", "regions.geojson"))
	if err != nil {
		return err
	}
	for _, r := range rows {
		soato, err := strconv.Atoi(r["soato"])
		if err != nil {
			return fmt.Errorf("soato %q: %w", r["soato"], err)
		}
		geom, ok := geoms[soato]
		if !ok {
			return fmt.Errorf("%d uchun chegara topilmadi", soato)
		}
		_, err = tx.Exec(ctx, `
			INSERT INTO ref.region (soato, iso, slug, name_uz, name_ru, name_en, population_thousand, sort, geometry)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
			ON CONFLICT (soato) DO UPDATE SET
				iso = EXCLUDED.iso, slug = EXCLUDED.slug, name_uz = EXCLUDED.name_uz,
				name_ru = EXCLUDED.name_ru, name_en = EXCLUDED.name_en,
				population_thousand = EXCLUDED.population_thousand, sort = EXCLUDED.sort,
				geometry = EXCLUDED.geometry, updated_at = now()`,
			soato, r["iso"], r["slug"], r["name_uz"], r["name_ru"], r["name_en"],
			nullFloat(r["population_2024_thousand"]), atoi(r["sort"]), geom)
		if err != nil {
			return err
		}
		st.Regions++
	}
	return nil
}

func readGeometries(path string) (map[int]json.RawMessage, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var fc struct {
		Features []struct {
			ID       int             `json:"id"`
			Geometry json.RawMessage `json:"geometry"`
		} `json:"features"`
	}
	if err := json.Unmarshal(raw, &fc); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	out := make(map[int]json.RawMessage, len(fc.Features))
	for _, f := range fc.Features {
		out[f.ID] = f.Geometry
	}
	return out, nil
}

func loadDirections(ctx context.Context, tx pgx.Tx, dir string, st *Stats) error {
	pillars, err := readCSV(filepath.Join(dir, "pillars.csv"))
	if err != nil {
		return err
	}
	for _, p := range pillars {
		if _, err := tx.Exec(ctx, `
			INSERT INTO ref.pillar (code, sort, name_uz, name_ru, name_en) VALUES ($1, $2, $3, $4, $5)
			ON CONFLICT (code) DO UPDATE SET sort = EXCLUDED.sort, name_uz = EXCLUDED.name_uz,
				name_ru = EXCLUDED.name_ru, name_en = EXCLUDED.name_en`,
			p["code"], atoi(p["sort"]), p["name_uz"], p["name_ru"], p["name_en"]); err != nil {
			return err
		}
	}
	dirs, err := readCSV(filepath.Join(dir, "directions.csv"))
	if err != nil {
		return err
	}
	for _, d := range dirs {
		if _, err := tx.Exec(ctx, `
			INSERT INTO ref.direction (code, sort, name_uz, name_ru, name_en, pillar, color)
			VALUES ($1, $2, $3, $4, $5, $6, $7)
			ON CONFLICT (code) DO UPDATE SET sort = EXCLUDED.sort, name_uz = EXCLUDED.name_uz,
				name_ru = EXCLUDED.name_ru, name_en = EXCLUDED.name_en, pillar = EXCLUDED.pillar,
				color = EXCLUDED.color, updated_at = now()`,
			d["code"], atoi(d["sort"]), d["name_uz"], d["name_ru"], d["name_en"], d["pillar"], d["color"]); err != nil {
			return err
		}
		st.Directions++
	}
	return nil
}

func loadSources(ctx context.Context, tx pgx.Tx, dir string, st *Stats) error {
	rows, err := readCSV(filepath.Join(dir, "sources.csv"))
	if err != nil {
		return err
	}
	for _, s := range rows {
		if _, err := tx.Exec(ctx, `
			INSERT INTO ref.data_source (code, name_uz, url, provides, access, mode, in_index, note)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
			ON CONFLICT (code) DO UPDATE SET name_uz = EXCLUDED.name_uz, url = EXCLUDED.url,
				provides = EXCLUDED.provides, access = EXCLUDED.access, mode = EXCLUDED.mode,
				in_index = EXCLUDED.in_index, note = EXCLUDED.note`,
			s["code"], s["name_uz"], nullable(s["url"]), s["provides"], s["access"], s["mode"],
			s["in_index"] == "true", nullable(s["note"])); err != nil {
			return err
		}
		st.Sources++
	}
	return nil
}

// MaxImputedShareFull — 1.1 metodologiyasida to'ldirilgan qiymatlar ulushining chegarasi.
// TT talabi: to'ldirilgan qiymatlar ulushi 10% dan oshgan indikator hisobdan chiqariladi.
const MaxImputedShareFull = 0.10

// Tadqiqot panelidagi barcha indikatorlar SIAT varaqlaridan olingan.
const panelSource = "siat"

func loadIndicators(ctx context.Context, tx pgx.Tx, dir string, st *Stats) error {
	rows, err := readCSV(filepath.Join(dir, "indicators.csv"))
	if err != nil {
		return err
	}
	for _, r := range rows {
		if _, err := tx.Exec(ctx, `
			INSERT INTO ref.indicator (code, direction, ordinal, name_uz, unit_uz, orientation, optimum,
				status, exclusion_reason, source_code, source_ref)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)
			ON CONFLICT (code) DO UPDATE SET direction = EXCLUDED.direction, ordinal = EXCLUDED.ordinal,
				name_uz = EXCLUDED.name_uz, unit_uz = EXCLUDED.unit_uz, orientation = EXCLUDED.orientation,
				optimum = EXCLUDED.optimum, status = EXCLUDED.status,
				exclusion_reason = EXCLUDED.exclusion_reason, source_code = EXCLUDED.source_code,
				source_ref = EXCLUDED.source_ref, updated_at = now()`,
			r["code"], r["direction"], atoi(r["ordinal"]), r["name_uz"], nullable(r["unit_uz"]),
			r["orientation"], nullFloat(r["optimum"]), r["status"], nullable(r["exclusion_reason"]),
			panelSource, nullable(r["source_sheet"])); err != nil {
			return fmt.Errorf("%s: %w", r["code"], err)
		}
		st.Indicators++
	}
	return nil
}

// loadAbsolute mutlaq sonli indikatorlarni belgilaydi (1.2 da ular aholi jon boshiga keltiriladi).
func loadAbsolute(ctx context.Context, tx pgx.Tx, dir string, st *Stats) error {
	rows, err := readCSV(filepath.Join(dir, "absolute_indicators.csv"))
	if err != nil {
		return err
	}
	codes := make([]string, len(rows))
	for i, r := range rows {
		codes[i] = r["indicator"]
	}
	if _, err := tx.Exec(ctx, `UPDATE ref.indicator SET absolute = code = ANY ($1)`, codes); err != nil {
		return err
	}
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM ref.indicator WHERE absolute`).Scan(&st.Absolute); err != nil {
		return err
	}
	if st.Absolute != len(codes) {
		return fmt.Errorf("absolute_indicators.csv: %d koddan %d tasi topildi", len(codes), st.Absolute)
	}
	return nil
}

// loadBindings indikatorlarning SIAT dagi rasmiy to'plamini va ruscha, inglizcha nomini yozadi
// (tools/siat_bindings.py natijasi). Bog'lanish faqat taklif: tasdiqni operator beradi, shuning
// uchun mavjud yozuvga tegilmaydi.
func loadBindings(ctx context.Context, tx pgx.Tx, dir string, st *Stats) error {
	rows, err := readCSV(filepath.Join(dir, "siat_bindings.csv"))
	if err != nil {
		return err
	}
	for _, r := range rows {
		tag, err := tx.Exec(ctx, `UPDATE ref.indicator SET name_ru = $2, name_en = $3 WHERE code = $1`,
			r["indicator"], nullable(r["name_ru"]), nullable(r["name_en"]))
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return fmt.Errorf("siat_bindings.csv: noma'lum indikator %q", r["indicator"])
		}
		if _, err := tx.Exec(ctx, `INSERT INTO ref.siat_binding (indicator, dataset) VALUES ($1, $2)
			ON CONFLICT (indicator) DO NOTHING`, r["indicator"], atoi(r["dataset"])); err != nil {
			return fmt.Errorf("%s: %w", r["indicator"], err)
		}
		st.Bindings++
	}
	return nil
}

func loadMethodology(ctx context.Context, tx pgx.Tx, _ string, _ *Stats) error {
	versions := []struct {
		version, title, desc, scope string
		maxImputed                  float64
		approvedGoalposts           bool
		perCapita                   bool
		firstYear, lastYear         int
	}{
		{"1.0", "Oraliq hisobot metodologiyasi",
			"Oraliq hisobot (AL-9124104362) hisobini aynan takrorlaydi: faqat hisobotga kirgan kuzatuvlar, " +
				"hisobotda tasdiqlangan P5/P95 chegaralari, to'ldirilgan qiymatlar cheklanmaydi.",
			"baseline", 1.0, true, false, 2010, 2024},
		{"1.1", "To'liq panel",
			"1.0 formulalari hududlari SOATO bo'yicha normallashtirilgan to'liq panel ustida; " +
				"P5/P95 paneldan qayta hisoblanadi.",
			"full", MaxImputedShareFull, false, false, 2010, 2024},
		{"1.2", "Aholi jon boshiga",
			"1.1 dan farqi: mutlaq sonlar (o'qituvchilar, muassasalar, bandlar soni va h.k.) shu yilgi " +
				"aholining har 10 000 kishisiga keltiriladi, shuning uchun katta hudud faqat kattaligi uchun yuqori ball olmaydi.",
			"full", MaxImputedShareFull, false, true, 2010, 2024},
		{"1.3", "2025-yilgacha davom ettirilgan panel",
			"1.1 formulalari SIAT dagi eng yangi qiymatlar ustida, 2010–2025-yillar. Manba hali kiritmagan " +
				"2025-yil qiymatlari oldingi yil bilan to'ldiriladi va belgilab qo'yiladi.",
			"full", MaxImputedShareFull, false, false, 2010, 2025},
		{"1.4", "Takrorlarsiz panel",
			"1.3 dan farqi: bir xil qatorli indikatorlar bir marta hisoblanadi, ishsizlar soni o'rnida ishsizlik " +
				"darajasi turadi, internet va mobil aloqa qo'shiladi. Aloqa ma'lumoti 2015-yildan bor, davr shu yildan boshlanadi.",
			"full", MaxImputedShareFull, false, false, 2015, 2025},
	}
	for _, v := range versions {
		if _, err := tx.Exec(ctx, `
			INSERT INTO ref.methodology_version (version, title, description, panel_scope, first_year, last_year,
				max_imputed_share, use_approved_goalposts, per_capita)
			VALUES ($1, $2, $3, $4, $9, $8, $5, $6, $7)
			ON CONFLICT (version) DO UPDATE SET title = EXCLUDED.title, description = EXCLUDED.description,
				panel_scope = EXCLUDED.panel_scope, max_imputed_share = EXCLUDED.max_imputed_share,
				use_approved_goalposts = EXCLUDED.use_approved_goalposts, per_capita = EXCLUDED.per_capita`,
			v.version, v.title, v.desc, v.scope, v.maxImputed, v.approvedGoalposts, v.perCapita, v.lastYear, v.firstYear); err != nil {
			return err
		}
	}
	// "Joriy" belgisi faqat hali hech biri tanlanmagan bo'lsa qo'yiladi — admin tanlovi saqlanadi.
	_, err := tx.Exec(ctx, `
		UPDATE ref.methodology_version SET is_current = true
		WHERE version = '1.0' AND NOT EXISTS (SELECT 1 FROM ref.methodology_version WHERE is_current)`)
	return err
}

func loadObservations(ctx context.Context, tx pgx.Tx, dir string, st *Stats) error {
	f, err := os.Open(filepath.Join(dir, "observations.csv"))
	if err != nil {
		return err
	}
	defer f.Close()
	r := csv.NewReader(f)
	header, err := r.Read()
	if err != nil {
		return err
	}
	if strings.Join(header, ",") != "indicator,region,year,value,in_report" {
		return fmt.Errorf("kutilmagan sarlavha: %v", header)
	}

	var ingestID int64
	if err := tx.QueryRow(ctx, `
		INSERT INTO obs.ingest (source_code, kind, message) VALUES ($1, 'seed', 'data/observations.csv')
		RETURNING id`, panelSource).Scan(&ingestID); err != nil {
		return err
	}
	// SIAT dan keyin yuklangan (kind = 'api') qiymatlar paketdagidan yangiroq — ular saqlanadi.
	if _, err := tx.Exec(ctx, `
		DELETE FROM obs.observation o WHERE o.origin = 'source' AND NOT EXISTS (
			SELECT 1 FROM obs.ingest g WHERE g.id = o.ingest_id AND g.kind <> 'seed')`); err != nil {
		return err
	}
	// Qo'lda kiritilgan yoki SIAT dan yangilangan kataklar paket qiymati bilan almashtirilmaydi.
	kept := map[[3]string]bool{}
	mrows, err := tx.Query(ctx, `SELECT indicator, region::text, year::text FROM obs.observation`)
	if err != nil {
		return err
	}
	for mrows.Next() {
		var k [3]string
		if err := mrows.Scan(&k[0], &k[1], &k[2]); err != nil {
			return err
		}
		kept[k] = true
	}
	if err := mrows.Err(); err != nil {
		return err
	}

	updates, err := readCSV(filepath.Join(dir, "siat_updates.csv"))
	if err != nil {
		return err
	}
	fresh := map[[3]string]float64{}
	for i, u := range updates {
		v, err := strconv.ParseFloat(u["value"], 64)
		if err != nil {
			return fmt.Errorf("siat_updates.csv, qator %d: %w", i+2, err)
		}
		fresh[[3]string{u["indicator"], u["region"], u["year"]}] = v
	}

	var batch [][]any
	read := len(updates)
	for {
		rec, err := r.Read()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return err
		}
		read++
		key := [3]string{rec[0], rec[1], rec[2]}
		if kept[key] {
			continue
		}
		val, err := strconv.ParseFloat(rec[3], 64)
		if err != nil {
			return fmt.Errorf("qator %d: qiymat %q: %w", read+1, rec[3], err)
		}
		// Yangilangan katakda hisobotdagi qiymat alohida saqlanadi: 1.0 natijasi o'zgarmaydi.
		var reported *float64
		if v, ok := fresh[key]; ok {
			if old := val; rec[4] == "1" {
				reported = &old
			}
			val = v
			delete(fresh, key)
		}
		batch = append(batch, []any{rec[0], int32(atoi(rec[1])), int16(atoi(rec[2])), val, rec[4] == "1", reported, ingestID})
	}
	for key, v := range fresh {
		if !kept[key] {
			batch = append(batch, []any{key[0], int32(atoi(key[1])), int16(atoi(key[2])), v, false, nil, ingestID})
		}
	}
	n, err := tx.CopyFrom(ctx, pgx.Identifier{"obs", "observation"},
		[]string{"indicator", "region", "year", "value", "in_baseline", "baseline_value", "ingest_id"},
		pgx.CopyFromRows(batch))
	if err != nil {
		return err
	}
	st.Observations = int(n)
	_, err = tx.Exec(ctx, `
		UPDATE obs.ingest SET status = 'succeeded', rows_read = $2, rows_written = $3, finished_at = now()
		WHERE id = $1`, ingestID, read, n)
	return err
}

type reference struct {
	Goalposts map[string]struct {
		P5  float64 `json:"p5"`
		P95 float64 `json:"p95"`
	} `json:"goalposts"`
}

// loadGoalposts hisobotdagi P5/P95 qiymatlarini 1.0 metodologiyasining tasdiqlangan
// chegaralari sifatida yozadi (proposed_by NULL — tizim tomonidan import qilingan).
// Metodologlar keyin tasdiqlagan qiymat qayta yuklashda saqlanadi.
func loadGoalposts(ctx context.Context, tx pgx.Tx, dir string, st *Stats) error {
	var ref reference
	if err := readJSON(filepath.Join(dir, "reference", "report_v1.json"), &ref); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `
		DELETE FROM cfg.goalpost WHERE methodology = '1.0' AND proposed_by IS NULL`); err != nil {
		return err
	}
	for code, g := range ref.Goalposts {
		if _, err := tx.Exec(ctx, `
			INSERT INTO cfg.goalpost (methodology, indicator, p5, p95, status, rationale, decided_at)
			SELECT '1.0', $1, $2, $3, CASE WHEN EXISTS (SELECT 1 FROM cfg.goalpost
				WHERE methodology = '1.0' AND indicator = $1 AND status = 'approved')
				THEN 'superseded' ELSE 'approved' END::cfg.goalpost_status, 'Oraliq hisobot, 2.2-paragraf', now()`,
			code, g.P5, g.P95); err != nil {
			return fmt.Errorf("%s: %w", code, err)
		}
		st.Goalposts++
	}
	return nil
}

func loadCompass(ctx context.Context, tx pgx.Tx, dir string, st *Stats) error {
	c, err := dataset.ReadCompassFile(filepath.Join(dir, "strategy", "compass_v1.json"))
	if err != nil {
		return err
	}
	if len(c.Instruments) != 4 {
		return fmt.Errorf("4 ta vosita kutilgan, %d berildi", len(c.Instruments))
	}
	notes, _ := json.Marshal(map[string]any{"kappa": c.KappaNotes})
	// Versiya to'liq qayta yoziladi: bog'liq jadvallar ON DELETE CASCADE bilan tozalanadi.
	// Hisob sikllari ushbu versiyaga bog'langan bo'lsa, o'chirish o'rniga yangilash kerak.
	var used bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM calc.run WHERE compass = $1)`, c.Version).Scan(&used); err != nil {
		return err
	}
	if used {
		return nil // ishlatilgan konfiguratsiya o'zgarmas
	}
	if _, err := tx.Exec(ctx, `DELETE FROM cfg.compass WHERE version = $1`, c.Version); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO cfg.compass (version, source, ref_year, trend_rule, trend_threshold, notes, is_current)
		VALUES ($1, $2, $3, $4, $5, $6, NOT EXISTS (SELECT 1 FROM cfg.compass WHERE is_current))`,
		c.Version, c.Source, c.RefYear, c.TrendRule, c.TrendThreshold, notes); err != nil {
		return err
	}
	for region, o := range c.TrendOverrides {
		if _, err := tx.Exec(ctx, `INSERT INTO cfg.trend_override VALUES ($1, $2, $3, $4)`,
			c.Version, atoi(region), o.Trend, o.Reason); err != nil {
			return fmt.Errorf("trend tuzatishi %s: %w", region, err)
		}
	}
	for d, shares := range c.BaseMatrix {
		if err := check4(d, shares); err != nil {
			return err
		}
		for i, ins := range c.Instruments {
			if _, err := tx.Exec(ctx, `INSERT INTO cfg.dbni_base VALUES ($1, $2, $3, $4)`, c.Version, d, ins, shares[i]); err != nil {
				return fmt.Errorf("bazaviy matritsa %s: %w", d, err)
			}
			st.CompassCells++
		}
	}
	for i, cl := range c.Clusters {
		if _, err := tx.Exec(ctx, `
			INSERT INTO cfg.cluster (compass, code, sort, min_hithi, name_uz, name_ru, name_en)
			VALUES ($1, $2, $3, $4, $5, $6, $7)`,
			c.Version, cl.Code, i+1, cl.MinHITHI, cl.Name.UZ, cl.Name.RU, cl.Name.EN); err != nil {
			return err
		}
		k, ok := c.Kappa[cl.Code]
		if !ok {
			return fmt.Errorf("%s uchun κ yo'q", cl.Code)
		}
		if err := check4(cl.Code, k); err != nil {
			return err
		}
		for j, ins := range c.Instruments {
			if _, err := tx.Exec(ctx, `INSERT INTO cfg.cluster_coef VALUES ($1, $2, $3, $4)`, c.Version, cl.Code, ins, k[j]); err != nil {
				return err
			}
		}
	}
	for trend, t := range c.Tau {
		if err := check4(trend, t); err != nil {
			return err
		}
		for j, ins := range c.Instruments {
			if _, err := tx.Exec(ctx, `INSERT INTO cfg.trend_coef VALUES ($1, $2, $3, $4)`, c.Version, trend, ins, t[j]); err != nil {
				return err
			}
		}
	}
	for state, mix := range c.Expert {
		if err := check4(state, mix); err != nil {
			return err
		}
		for j, ins := range c.Instruments {
			if _, err := tx.Exec(ctx, `INSERT INTO cfg.expert_mix VALUES ($1, $2, $3, $4)`, c.Version, state, ins, mix[j]); err != nil {
				return err
			}
		}
	}
	return nil
}

func check4(key string, v []float64) error {
	if len(v) != 4 {
		return fmt.Errorf("%s: 4 ta qiymat kutilgan, %d berildi", key, len(v))
	}
	return nil
}

// loadDistricts tumanlar panelini yozadi (tools/district_panel.py natijasi). U indeks hisobiga
// kirmaydi: faqat tumanlarni solishtirish va yetishmovchilikni baholash uchun.
func loadDistricts(ctx context.Context, tx pgx.Tx, dir string, st *Stats) error {
	rows, err := readCSV(filepath.Join(dir, "districts.csv"))
	if err != nil {
		return err
	}
	for _, d := range rows {
		if _, err := tx.Exec(ctx, `
			INSERT INTO ref.district (code, region, name_uz, name_ru, name_en, is_city) VALUES ($1, $2, $3, $4, $5, $6)
			ON CONFLICT (code) DO UPDATE SET name_uz = EXCLUDED.name_uz, name_ru = EXCLUDED.name_ru,
				name_en = EXCLUDED.name_en, is_city = EXCLUDED.is_city`,
			atoi(d["code"]), atoi(d["region"]), d["name_uz"], d["name_ru"], d["name_en"], d["is_city"] == "true"); err != nil {
			return fmt.Errorf("%s: %w", d["code"], err)
		}
		st.Districts++
	}
	metrics, err := readCSV(filepath.Join(dir, "district_metrics.csv"))
	if err != nil {
		return err
	}
	codes := make([]string, len(metrics))
	for i, m := range metrics {
		codes[i] = m["code"]
		sets := []int{atoi(m["numerator"])}
		if m["denominator"] != "" {
			sets = append(sets, atoi(m["denominator"]))
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO ref.district_metric (code, direction, sort, name_uz, name_ru, name_en, unit_uz, orientation,
				datasets, gap_unit_uz, gap_scale)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)
			ON CONFLICT (code) DO UPDATE SET direction = EXCLUDED.direction, sort = EXCLUDED.sort,
				name_uz = EXCLUDED.name_uz, name_ru = EXCLUDED.name_ru, name_en = EXCLUDED.name_en,
				unit_uz = EXCLUDED.unit_uz, orientation = EXCLUDED.orientation, datasets = EXCLUDED.datasets,
				gap_unit_uz = EXCLUDED.gap_unit_uz, gap_scale = EXCLUDED.gap_scale`,
			m["code"], m["direction"], i+1, m["name_uz"], m["name_ru"], m["name_en"], m["unit_uz"], m["orientation"],
			sets, nullable(m["gap_unit_uz"]), nullFloat(m["gap_scale"])); err != nil {
			return fmt.Errorf("%s: %w", m["code"], err)
		}
	}

	if _, err := tx.Exec(ctx, `TRUNCATE obs.district_context, obs.district_observation`); err != nil {
		return err
	}
	// Paketdan olib tashlangan ko'rsatkichlar.
	if _, err := tx.Exec(ctx, `DELETE FROM ref.district_metric WHERE code <> ALL ($1)`, codes); err != nil {
		return err
	}
	if rows, err = readCSV(filepath.Join(dir, "district_context.csv")); err != nil {
		return err
	}
	batch := make([][]any, len(rows))
	for i, r := range rows {
		batch[i] = []any{int32(atoi(r["district"])), int16(atoi(r["year"])), nullFloat(r["population_thousand"]),
			nullFloat(r["urban_share"]), nullFloat(r["density"])}
	}
	if _, err := tx.CopyFrom(ctx, pgx.Identifier{"obs", "district_context"},
		[]string{"district", "year", "population_thousand", "urban_share", "density"}, pgx.CopyFromRows(batch)); err != nil {
		return err
	}
	if rows, err = readCSV(filepath.Join(dir, "district_observations.csv")); err != nil {
		return err
	}
	batch = make([][]any, len(rows))
	for i, r := range rows {
		batch[i] = []any{r["metric"], int32(atoi(r["district"])), int16(atoi(r["year"])), nullFloat(r["value"])}
	}
	n, err := tx.CopyFrom(ctx, pgx.Identifier{"obs", "district_observation"},
		[]string{"metric", "district", "year", "value"}, pgx.CopyFromRows(batch))
	st.DistrictValues = int(n)
	return err
}

func readCSV(path string) ([]map[string]string, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	recs, err := csv.NewReader(f).ReadAll()
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	if len(recs) == 0 {
		return nil, fmt.Errorf("%s: bo'sh fayl", path)
	}
	out := make([]map[string]string, 0, len(recs)-1)
	for _, rec := range recs[1:] {
		m := make(map[string]string, len(rec))
		for i, h := range recs[0] {
			m[h] = rec[i]
		}
		out = append(out, m)
	}
	return out, nil
}

func readJSON(path string, v any) error {
	raw, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	if err := json.Unmarshal(raw, v); err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	return nil
}

func nullable(s string) any {
	if strings.TrimSpace(s) == "" {
		return nil
	}
	return s
}

func nullFloat(s string) any {
	f, err := strconv.ParseFloat(strings.TrimSpace(s), 64)
	if err != nil {
		return nil
	}
	return f
}

func atoi(s string) int {
	n, _ := strconv.Atoi(s)
	return n
}
