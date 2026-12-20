package httpapi

import (
	"encoding/csv"
	"encoding/json"
	"fmt"
	"math/big"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/Muhammadalixon-Qodirov/index/core/internal/xlsx"
)

const (
	exportLicense  = "CC BY 4.0"
	exportCitation = "INDEX — Hududlarning ijtimoiy tabaqalashuvini monitoring qilish axborot tizimi"
)

type dataset struct {
	title  string
	perRun bool // hisob sikli natijasi (aks holda — xom ma'lumot)
	sql    string
}

// Barcha so'rovlar: $1 — run_id, $2 — yil (NULL — barcha yillar).
var datasets = map[string]dataset{
	"hithi": {"HITHI", true, `
		SELECT h.region AS soato, rg.name_uz AS hudud, h.year AS yil, h.value AS hithi, h.rank AS reyting, h.cluster AS klaster
		FROM calc.hithi h JOIN ref.region rg ON rg.soato = h.region
		WHERE h.run_id = $1 AND ($2::int IS NULL OR h.year = $2) ORDER BY h.year, h.rank`},
	"directions": {"Yo'nalish ballari", true, `
		SELECT d.region AS soato, rg.name_uz AS hudud, d.year AS yil, d.direction AS yonalish, dir.name_uz AS yonalish_nomi, d.score AS ball
		FROM calc.direction_score d JOIN ref.region rg ON rg.soato = d.region JOIN ref.direction dir ON dir.code = d.direction
		WHERE d.run_id = $1 AND ($2::int IS NULL OR d.year = $2) ORDER BY d.year, rg.sort, dir.sort`},
	"iti": {"ITI", true, `
		SELECT year AS yil, value AS iti, level AS daraja, gini, theil AS theil_l, cv AS cv_foiz, williamson,
		       gini_n, theil_n, cv_n, williamson_n
		FROM calc.iti WHERE run_id = $1 AND ($2::int IS NULL OR year = $2) ORDER BY year`},
	"indicator-scores": {"Indikator ballari", true, `
		SELECT s.indicator AS indikator, s.region AS soato, rg.name_uz AS hudud, s.year AS yil, s.value AS qiymat,
		       s.imputed AS toldirilgan, s.score AS ball
		FROM calc.indicator_score s JOIN ref.region rg ON rg.soato = s.region
		WHERE s.run_id = $1 AND ($2::int IS NULL OR s.year = $2) ORDER BY s.indicator, rg.sort, s.year`},
	"strategy": {"Strategik kompas", true, `
		SELECT m.region AS soato, rg.name_uz AS hudud, st.cluster AS klaster, st.trend, m.direction AS yonalish,
		       max(m.share) FILTER (WHERE m.instrument = 'D') AS direktiv,
		       max(m.share) FILTER (WHERE m.instrument = 'B') AS bilvosita,
		       max(m.share) FILTER (WHERE m.instrument = 'N') AS normativ,
		       max(m.share) FILTER (WHERE m.instrument = 'I') AS indikativ
		FROM calc.strategy_mix m JOIN ref.region rg ON rg.soato = m.region
		JOIN calc.region_state st ON st.run_id = m.run_id AND st.region = m.region
		JOIN ref.direction dir ON dir.code = m.direction
		WHERE m.run_id = $1 AND ($2::int IS NULL OR true) -- kompas yilga bog'liq emas
		GROUP BY m.region, rg.name_uz, rg.sort, st.cluster, st.trend, m.direction, dir.sort ORDER BY rg.sort, dir.sort`},
	"observations": {"Xom kuzatuvlar", false, `
		SELECT o.indicator AS indikator, i.name_uz AS indikator_nomi, i.unit_uz AS birlik, o.region AS soato,
		       rg.name_uz AS hudud, o.year AS yil, o.value AS qiymat, o.origin AS manba_turi
		FROM obs.observation o JOIN ref.indicator i ON i.code = o.indicator JOIN ref.region rg ON rg.soato = o.region
		WHERE $1::bigint IS NULL AND ($2::int IS NULL OR o.year = $2) ORDER BY o.indicator, rg.sort, o.year`},
	"headline": {"Asosiy ko'rsatkichlar", false, `
		SELECT h.indicator AS indikator, h.name_uz AS indikator_nomi, h.unit_uz AS birlik, v.region AS soato,
		       coalesce(rg.name_uz, 'O''zbekiston Respublikasi') AS hudud, v.year AS yil, v.value AS qiymat, false AS toldirilgan
		FROM ref.headline h JOIN (
			SELECT indicator, region, year, value FROM obs.observation
			UNION ALL SELECT series, region, year, value FROM obs.headline_value WHERE region = 1700
		) v ON v.indicator = h.indicator LEFT JOIN ref.region rg ON rg.soato = v.region
		WHERE $1::bigint IS NULL AND ($2::int IS NULL OR v.year = $2) AND v.year >= 2010 AND v.value IS NOT NULL
		ORDER BY h.sort, rg.sort NULLS FIRST, v.year`},
}

func (s *Server) export(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("dataset")
	ds, ok := datasets[name]
	if !ok {
		notFound(w, r, "Noma'lum to'plam. Mavjudlari: hithi, directions, iti, indicator-scores, strategy, observations, headline")
		return
	}
	format := r.URL.Query().Get("format")
	if format == "" {
		format = "csv"
	}
	if format != "csv" && format != "json" && format != "xlsx" {
		badRequest(w, r, "Format noto'g'ri", FieldError{"format", "csv | json | xlsx"})
		return
	}
	var fields []FieldError
	year := intParam(r.URL.Query().Get("year"), "year", &fields)
	if len(fields) > 0 {
		badRequest(w, r, "So'rov parametrlari noto'g'ri", fields...)
		return
	}

	var ref *runRef
	var runArg *int64
	if ds.perRun {
		if ref, ok = s.resolveRun(w, r); !ok {
			return
		}
		runArg = &ref.ID
	}
	rows, err := s.db.Query(r.Context(), ds.sql, runArg, year)
	if err != nil {
		s.log.Error("export", "dataset", name, "err", err)
		internalError(w, r)
		return
	}
	defer rows.Close()
	var cols []string
	for _, f := range rows.FieldDescriptions() {
		cols = append(cols, f.Name)
	}
	var data [][]any
	for rows.Next() {
		vals, err := rows.Values()
		if err != nil {
			internalError(w, r)
			return
		}
		for i, v := range vals {
			vals[i] = plain(v)
		}
		data = append(data, vals)
	}
	if rows.Err() != nil {
		internalError(w, r)
		return
	}

	file := "index-" + name
	if ref != nil {
		file += "-run" + strconv.FormatInt(ref.ID, 10)
	}
	if year != nil {
		file += "-" + strconv.Itoa(*year)
	}
	h := w.Header()
	h.Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s.%s"`, file, format))
	h.Set("X-License", exportLicense)
	if ref != nil {
		h.Set("X-Run-ID", strconv.FormatInt(ref.ID, 10))
		h.Set("X-Input-Hash", ref.InputHash)
		h.Set("Cache-Control", map[bool]string{true: "public, max-age=300", false: "private, no-store"}[ref.Official])
	}

	switch format {
	case "csv":
		h.Set("Content-Type", "text/csv; charset=utf-8")
		_, _ = w.Write([]byte("\xEF\xBB\xBF")) // Excel UTF-8 ni to'g'ri ochishi uchun BOM
		cw := csv.NewWriter(w)
		_ = cw.Write(cols)
		rec := make([]string, len(cols))
		for _, row := range data {
			for i, v := range row {
				rec[i] = csvCell(v)
			}
			_ = cw.Write(rec)
		}
		cw.Flush()
	case "json":
		h.Set("Content-Type", "application/json; charset=utf-8")
		objs := make([]map[string]any, len(data))
		for i, row := range data {
			o := make(map[string]any, len(cols))
			for j, c := range cols {
				o[c] = row[j]
			}
			objs[i] = o
		}
		enc := json.NewEncoder(w)
		enc.SetEscapeHTML(false)
		_ = enc.Encode(map[string]any{
			"dataset": name, "title": ds.title, "run": ref, "license": exportLicense, "citation": exportCitation,
			"generated_at": time.Now().UTC().Format(time.RFC3339), "columns": cols, "rows": objs,
		})
	case "xlsx":
		h.Set("Content-Type", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
		meta := [][]any{{"To'plam", ds.title}, {"Litsenziya", exportLicense}, {"Iqtibos", exportCitation},
			{"Yaratilgan", time.Now().UTC().Format(time.RFC3339)}}
		if ref != nil {
			meta = append(meta, []any{"Hisob sikli", ref.ID}, []any{"Metodologiya", ref.Methodology},
				[]any{"Rasmiy", ref.Official}, []any{"Kirish xeshi", ref.InputHash})
		}
		if err := xlsx.Write(w, xlsx.Sheet{Name: ds.title, Columns: cols, Rows: data},
			xlsx.Sheet{Name: "Ma'lumot", Columns: []string{"Maydon", "Qiymat"}, Rows: meta}); err != nil {
			s.log.Error("xlsx", "err", err)
		}
	}
}

// plain bazadan kelgan qiymatni JSON/CSV/XLSX uchun oddiy turga keltiradi.
func plain(v any) any {
	switch x := v.(type) {
	case int16:
		return int64(x)
	case int32:
		return int64(x)
	case float32:
		return float64(x)
	case pgtype.Numeric:
		f, err := x.Float64Value()
		if err != nil || !f.Valid {
			return nil
		}
		return f.Float64
	case *big.Int:
		return x.String()
	case time.Time:
		return x.UTC().Format(time.RFC3339)
	case fmt.Stringer:
		return x.String()
	}
	return v
}

// csvCell qiymatni yozadi; formula sifatida talqin qilinishi mumkin bo'lgan matnlar
// (=, +, -, @ bilan boshlanadigan) apostrof bilan himoyalanadi (CSV injection).
func csvCell(v any) string {
	switch x := v.(type) {
	case nil:
		return ""
	case float64:
		return strconv.FormatFloat(x, 'g', -1, 64)
	case int64:
		return strconv.FormatInt(x, 10)
	case bool:
		return strconv.FormatBool(x)
	case string:
		if x != "" && strings.ContainsRune("=+-@\t\r", rune(x[0])) {
			return "'" + x
		}
		return x
	}
	return fmt.Sprint(v)
}
