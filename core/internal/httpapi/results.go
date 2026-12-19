package httpapi

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/Muhammadalixon-Qodirov/index/core/internal/auth"
)

// runRef — natijalari qaytariladigan hisob sikli.
type runRef struct {
	ID          int64      `json:"id"`
	Methodology string     `json:"methodology"`
	Status      string     `json:"status"`
	Official    bool       `json:"official"` // hozir amalda bo'lgan rasmiy natija
	PublishedAt *time.Time `json:"published_at"`
	InputHash   string     `json:"input_hash"`
	FirstYear   int        `json:"first_year"`
	LastYear    int        `json:"last_year"`
}

// resolveRun ?run= yoki ?methodology= bo'yicha siklni tanlaydi. Standart — joriy metodologiyaning
// rasmiy natijasi; ichki rollar uchun u bo'lmasa — oxirgi muvaffaqiyatli sikl.
func (s *Server) resolveRun(w http.ResponseWriter, r *http.Request) (*runRef, bool) {
	q := r.URL.Query()
	internal := principal(r.Context()).Can(auth.PermRunsInternal)
	var explicit *int64
	if v := q.Get("run"); v != "" {
		id, err := strconv.ParseInt(v, 10, 64)
		if err != nil {
			badRequest(w, r, "run noto'g'ri", FieldError{"run", "sikl identifikatori"})
			return nil, false
		}
		explicit = &id
	}
	ref := &runRef{}
	err := s.db.QueryRow(r.Context(), `
		SELECT r.id, r.methodology, r.status::text, r.status = 'published', r.published_at, r.input_hash,
		       m.first_year, m.last_year
		FROM calc.run r JOIN ref.methodology_version m ON m.version = r.methodology
		WHERE r.status IN ('succeeded', 'published', 'withdrawn') AND r.input_hash IS NOT NULL
		  AND ($3 OR r.published_at IS NOT NULL)
		  AND CASE WHEN $1::bigint IS NOT NULL THEN r.id = $1
		           ELSE r.methodology = coalesce(nullif($2, ''), (SELECT version FROM ref.methodology_version WHERE is_current))
		                AND (r.status = 'published' OR ($3 AND r.status = 'succeeded')) END
		ORDER BY (r.status = 'published') DESC, r.id DESC LIMIT 1`, explicit, q.Get("methodology"), internal).
		Scan(&ref.ID, &ref.Methodology, &ref.Status, &ref.Official, &ref.PublishedAt, &ref.InputHash, &ref.FirstYear, &ref.LastYear)
	if errors.Is(err, pgx.ErrNoRows) {
		if explicit != nil {
			notFound(w, r, "Hisob sikli topilmadi yoki uning natijalari e'lon qilinmagan")
		} else {
			writeProblem(w, r, http.StatusNotFound, "results-not-published", "Bu metodologiya bo'yicha rasmiy natija hali e'lon qilinmagan")
		}
		return nil, false
	}
	if err != nil {
		s.log.Error("resolve run", "err", err)
		internalError(w, r)
		return nil, false
	}
	return ref, true
}

// year ?year= ni tekshiradi; standart — sikldagi oxirgi yil.
func (s *Server) year(w http.ResponseWriter, r *http.Request, ref *runRef) (int, bool) {
	v := r.URL.Query().Get("year")
	if v == "" {
		return ref.LastYear, true
	}
	y, err := strconv.Atoi(v)
	if err != nil || y < ref.FirstYear || y > ref.LastYear {
		badRequest(w, r, "Yil tahlil davridan tashqarida",
			FieldError{"year", strconv.Itoa(ref.FirstYear) + "–" + strconv.Itoa(ref.LastYear)})
		return 0, false
	}
	return y, true
}

// sendResult natijani {"run": ..., "data": ...} ko'rinishida qaytaradi.
func (s *Server) sendResult(w http.ResponseWriter, r *http.Request, ref *runRef, sql string, args ...any) {
	var body []byte
	if err := s.db.QueryRow(r.Context(), sql, args...).Scan(&body); err != nil && !errors.Is(err, pgx.ErrNoRows) {
		s.log.Error("result query", "id", requestID(r.Context()), "err", err)
		internalError(w, r)
		return
	}
	if body == nil {
		body = []byte("null")
	}
	head, _ := json.Marshal(ref)
	if ref.Official {
		w.Header().Set("Cache-Control", "public, max-age=300")
	} else {
		w.Header().Set("Cache-Control", "private, no-store")
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("ETag", `"`+ref.InputHash[:16]+"-"+strconv.FormatInt(ref.ID, 10)+`"`)
	_, _ = w.Write([]byte(`{"run":`))
	_, _ = w.Write(head)
	_, _ = w.Write([]byte(`,"data":`))
	_, _ = w.Write(body)
	_, _ = w.Write([]byte("}"))
}

func (s *Server) resultsOverview(w http.ResponseWriter, r *http.Request) {
	ref, ok := s.resolveRun(w, r)
	if !ok {
		return
	}
	year, ok := s.year(w, r, ref)
	if !ok {
		return
	}
	s.sendResult(w, r, ref, `
		SELECT json_build_object(
			'year', $2::int,
			'iti', (SELECT json_build_object('value', i.value, 'level', i.level,
					'previous', (SELECT p.value FROM calc.iti p WHERE p.run_id = $1 AND p.year = $2 - 1),
					'components', json_build_object('gini', i.gini, 'theil', i.theil, 'cv', i.cv, 'williamson', i.williamson))
				FROM calc.iti i WHERE i.run_id = $1 AND i.year = $2),
			'hithi', json_build_object(
				'mean', (SELECT avg(value) FROM calc.hithi WHERE run_id = $1 AND year = $2),
				'min', (SELECT min(value) FROM calc.hithi WHERE run_id = $1 AND year = $2),
				'max', (SELECT max(value) FROM calc.hithi WHERE run_id = $1 AND year = $2)),
			'regions', (SELECT json_agg(json_build_object(
					'soato', h.region, 'value', h.value, 'rank', h.rank, 'cluster', h.cluster,
					'previous', p.value, 'change', h.value - p.value, 'previous_rank', p.rank,
					'trend', st.trend) ORDER BY h.rank)
				FROM calc.hithi h
				LEFT JOIN calc.hithi p ON p.run_id = h.run_id AND p.region = h.region AND p.year = h.year - 1
				LEFT JOIN calc.region_state st ON st.run_id = h.run_id AND st.region = h.region
				WHERE h.run_id = $1 AND h.year = $2),
			'clusters', (SELECT json_agg(json_build_object(
					'code', c.code, 'min_hithi', c.min_hithi,
					'name', json_build_object('uz', c.name_uz, 'ru', c.name_ru, 'en', c.name_en),
					'regions', (SELECT count(*) FROM calc.hithi h WHERE h.run_id = $1 AND h.year = $2 AND h.cluster = c.code))
					ORDER BY c.sort)
				FROM cfg.cluster c WHERE c.compass = (SELECT compass FROM calc.run WHERE id = $1)))`,
		ref.ID, year)
}

func (s *Server) resultsHITHI(w http.ResponseWriter, r *http.Request) {
	ref, ok := s.resolveRun(w, r)
	if !ok {
		return
	}
	s.sendResult(w, r, ref, `
		SELECT json_agg(json_build_object('soato', x.region, 'series', x.series) ORDER BY rg.sort)
		FROM (SELECT region, json_agg(json_build_object('year', year, 'value', value, 'rank', rank, 'cluster', cluster)
				ORDER BY year) AS series
		      FROM calc.hithi WHERE run_id = $1 GROUP BY region) x
		JOIN ref.region rg ON rg.soato = x.region`, ref.ID)
}

func (s *Server) resultsDirections(w http.ResponseWriter, r *http.Request) {
	ref, ok := s.resolveRun(w, r)
	if !ok {
		return
	}
	year, ok := s.year(w, r, ref)
	if !ok {
		return
	}
	s.sendResult(w, r, ref, `
		SELECT json_build_object('year', $2::int, 'regions', json_agg(json_build_object(
			'soato', h.region, 'hithi', h.value, 'rank', h.rank, 'cluster', h.cluster,
			'scores', (SELECT json_object_agg(d.direction, d.score ORDER BY dir.sort)
				FROM calc.direction_score d JOIN ref.direction dir ON dir.code = d.direction
				WHERE d.run_id = h.run_id AND d.region = h.region AND d.year = h.year)) ORDER BY h.rank))
		FROM calc.hithi h WHERE h.run_id = $1 AND h.year = $2`, ref.ID, year)
}

func (s *Server) resultsRegion(w http.ResponseWriter, r *http.Request) {
	soato, err := strconv.Atoi(r.PathValue("soato"))
	if err != nil {
		badRequest(w, r, "Hudud kodi son bo'lishi kerak", FieldError{"soato", "SOATO kodi"})
		return
	}
	ref, ok := s.resolveRun(w, r)
	if !ok {
		return
	}
	var exists bool
	if err := s.db.QueryRow(r.Context(), `SELECT EXISTS (SELECT 1 FROM ref.region WHERE soato = $1)`, soato).Scan(&exists); err != nil {
		internalError(w, r)
		return
	}
	if !exists {
		notFound(w, r, "Hudud topilmadi")
		return
	}
	s.sendResult(w, r, ref, `
		SELECT json_build_object(
			'soato', $2::int,
			'state', (SELECT json_build_object('cluster', cluster, 'trend', trend, 'computed_trend', computed_trend,
					'growth_rate', growth_rate, 'override_reason', override_reason)
				FROM calc.region_state WHERE run_id = $1 AND region = $2),
			'hithi', (SELECT json_agg(json_build_object('year', year, 'value', value, 'rank', rank, 'cluster', cluster) ORDER BY year)
				FROM calc.hithi WHERE run_id = $1 AND region = $2),
			'directions', (SELECT json_object_agg(x.direction, x.series ORDER BY x.sort) FROM (
				SELECT d.direction, dir.sort, json_agg(json_build_object('year', d.year, 'score', d.score,
					'national_mean', (SELECT avg(n.score) FROM calc.direction_score n
						WHERE n.run_id = d.run_id AND n.direction = d.direction AND n.year = d.year)) ORDER BY d.year) AS series
				FROM calc.direction_score d JOIN ref.direction dir ON dir.code = d.direction
				WHERE d.run_id = $1 AND d.region = $2 GROUP BY d.direction, dir.sort) x),
			'strategy', (SELECT json_object_agg(m.direction, m.mix) FROM (
				SELECT direction, json_object_agg(instrument, share) AS mix
				FROM calc.strategy_mix WHERE run_id = $1 AND region = $2 GROUP BY direction) m))`,
		ref.ID, soato)
}

func (s *Server) resultsITI(w http.ResponseWriter, r *http.Request) {
	ref, ok := s.resolveRun(w, r)
	if !ok {
		return
	}
	s.sendResult(w, r, ref, `
		SELECT json_agg(json_build_object('year', year, 'value', value, 'level', level,
			'gini', gini, 'theil', theil, 'cv', cv, 'williamson', williamson,
			'normalized', json_build_object('gini', gini_n, 'theil', theil_n, 'cv', cv_n, 'williamson', williamson_n))
			ORDER BY year)
		FROM calc.iti WHERE run_id = $1`, ref.ID)
}

func (s *Server) resultsConvergence(w http.ResponseWriter, r *http.Request) {
	ref, ok := s.resolveRun(w, r)
	if !ok {
		return
	}
	s.sendResult(w, r, ref, `
		SELECT json_agg(json_build_object('scope', c.scope,
			'sigma', (SELECT result FROM calc.convergence x WHERE x.run_id = c.run_id AND x.scope = c.scope AND x.kind = 'sigma'),
			'beta', (SELECT result FROM calc.convergence x WHERE x.run_id = c.run_id AND x.scope = c.scope AND x.kind = 'beta'))
			ORDER BY c.scope <> 'HITHI', d.sort)
		FROM (SELECT DISTINCT run_id, scope FROM calc.convergence WHERE run_id = $1) c
		LEFT JOIN ref.direction d ON d.code = c.scope`, ref.ID)
}

func (s *Server) resultsStrategy(w http.ResponseWriter, r *http.Request) {
	var fields []FieldError
	region := intParam(r.URL.Query().Get("region"), "region", &fields)
	if len(fields) > 0 {
		badRequest(w, r, "So'rov parametrlari noto'g'ri", fields...)
		return
	}
	ref, ok := s.resolveRun(w, r)
	if !ok {
		return
	}
	s.sendResult(w, r, ref, `
		SELECT json_agg(json_build_object('soato', st.region, 'cluster', st.cluster, 'trend', st.trend,
			'state', st.cluster || '+' || st.trend,
			'mix', (SELECT json_object_agg(m.direction, m.mix) FROM (
				SELECT direction, json_object_agg(instrument, share) AS mix FROM calc.strategy_mix
				WHERE run_id = st.run_id AND region = st.region GROUP BY direction) m),
			'expert_mix', (SELECT json_object_agg(e.instrument, e.percent / 100) FROM cfg.expert_mix e
				WHERE e.compass = (SELECT compass FROM calc.run WHERE id = $1) AND e.state = st.cluster || '+' || st.trend))
			ORDER BY rg.sort)
		FROM calc.region_state st JOIN ref.region rg ON rg.soato = st.region
		WHERE st.run_id = $1 AND ($2::int IS NULL OR st.region = $2)`, ref.ID, region)
}

func (s *Server) resultsIndicator(w http.ResponseWriter, r *http.Request) {
	code := r.PathValue("code")
	if !indicatorCode.MatchString(code) {
		badRequest(w, r, "Indikator kodi noto'g'ri", FieldError{"code", "masalan TI-001"})
		return
	}
	ref, ok := s.resolveRun(w, r)
	if !ok {
		return
	}
	var exists bool
	if err := s.db.QueryRow(r.Context(), `SELECT EXISTS (SELECT 1 FROM calc.indicator_goalpost WHERE run_id = $1 AND indicator = $2)`,
		ref.ID, code).Scan(&exists); err != nil {
		internalError(w, r)
		return
	}
	if !exists {
		notFound(w, r, "Indikator bu siklda hisobga kirmagan")
		return
	}
	// imputed = true qiymatlar interfeysda alohida (to'ldirilgan) ko'rinishda chiqariladi.
	s.sendResult(w, r, ref, `
		SELECT json_build_object(
			'code', g.indicator,
			-- true: qiymatlar 10 000 aholiga keltirilgan (metodologiya 1.2).
			'per_capita', (SELECT m.per_capita AND i.absolute FROM calc.run r JOIN ref.methodology_version m ON m.version = r.methodology
				JOIN ref.indicator i ON i.code = g.indicator WHERE r.id = g.run_id),
			'included', g.included, 'reason', g.reason,
			'goalpost', json_build_object('p5', g.p5, 'p95', g.p95), 'imputed_share', g.imputed_share,
			'regions', (SELECT json_agg(json_build_object('soato', x.region, 'series', x.series) ORDER BY rg.sort) FROM (
				SELECT region, json_agg(json_build_object('year', year, 'value', value, 'imputed', imputed, 'score', score)
					ORDER BY year) AS series
				FROM calc.indicator_score WHERE run_id = g.run_id AND indicator = g.indicator GROUP BY region) x
				JOIN ref.region rg ON rg.soato = x.region))
		FROM calc.indicator_goalpost g WHERE g.run_id = $1 AND g.indicator = $2`, ref.ID, code)
}

// geoHITHI xarita uchun GeoJSON: chegaralar va tanlangan yil natijalari bitta javobda.
func (s *Server) geoHITHI(w http.ResponseWriter, r *http.Request) {
	ref, ok := s.resolveRun(w, r)
	if !ok {
		return
	}
	year, ok := s.year(w, r, ref)
	if !ok {
		return
	}
	var body []byte
	err := s.db.QueryRow(r.Context(), `
		SELECT json_build_object('type', 'FeatureCollection',
			'attribution', 'geoBoundaries (UZB-ADM1), OpenStreetMap contributors, ODbL 1.0',
			'run', $3::jsonb, 'year', $2::int,
			'features', json_agg(json_build_object('type', 'Feature', 'id', rg.soato,
				'properties', json_build_object('soato', rg.soato, 'name_uz', rg.name_uz, 'name_ru', rg.name_ru,
					'name_en', rg.name_en, 'hithi', h.value, 'rank', h.rank, 'cluster', h.cluster,
					'change', h.value - p.value),
				'geometry', rg.geometry) ORDER BY rg.sort))
		FROM ref.region rg
		LEFT JOIN calc.hithi h ON h.run_id = $1 AND h.region = rg.soato AND h.year = $2
		LEFT JOIN calc.hithi p ON p.run_id = $1 AND p.region = rg.soato AND p.year = $2 - 1
		WHERE rg.geometry IS NOT NULL`, ref.ID, year, mustJSON(ref)).Scan(&body)
	if err != nil {
		s.log.Error("geo hithi", "err", err)
		internalError(w, r)
		return
	}
	w.Header().Set("Content-Type", "application/geo+json")
	if ref.Official {
		w.Header().Set("Cache-Control", "public, max-age=300")
	} else {
		w.Header().Set("Cache-Control", "private, no-store")
	}
	_, _ = w.Write(body)
}

func mustJSON(v any) []byte {
	b, _ := json.Marshal(v)
	return b
}
