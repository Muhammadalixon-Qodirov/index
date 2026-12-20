package httpapi

import (
	"errors"
	"net/http"
	"regexp"
	"strconv"

	"github.com/jackc/pgx/v5"
)

// Reyestr so'rovlari JSON ni to'g'ridan-to'g'ri PostgreSQL da quradi (json_build_object):
// oraliq Go strukturalari kerak emas va katta ro'yxatlar bitta qator bilan qaytadi.

var (
	indicatorCode = regexp.MustCompile(`^[A-Z]{2}-[0-9]{3}$`)
	directionCode = regexp.MustCompile(`^[A-Z]{2}$`)
)

// sendJSON bitta JSON qiymat qaytaruvchi so'rovni bajaradi. Natija NULL yoki qator yo'q
// bo'lsa, missing bo'sh emas bo'lsa — 404, aks holda xato.
func (s *Server) sendJSON(w http.ResponseWriter, r *http.Request, missing string, sql string, args ...any) {
	var body []byte
	err := s.db.QueryRow(r.Context(), sql, args...).Scan(&body)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && body == nil) {
		if missing != "" {
			notFound(w, r, missing)
			return
		}
		body = []byte("[]")
		err = nil
	}
	if err != nil {
		s.log.Error("query", "id", requestID(r.Context()), "err", err)
		internalError(w, r)
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	if w.Header().Get("Cache-Control") == "" {
		w.Header().Set("Cache-Control", "public, max-age=60")
	}
	_, _ = w.Write(body)
}

const regionJSON = `json_build_object(
	'soato', r.soato, 'iso', r.iso, 'slug', r.slug,
	'name', json_build_object('uz', r.name_uz, 'ru', r.name_ru, 'en', r.name_en),
	'population_thousand', r.population_thousand, 'sort', r.sort)`

func (s *Server) listRegions(w http.ResponseWriter, r *http.Request) {
	s.sendJSON(w, r, "", `SELECT json_agg(`+regionJSON+` ORDER BY r.sort) FROM ref.region r`)
}

func (s *Server) getRegion(w http.ResponseWriter, r *http.Request) {
	soato, err := strconv.Atoi(r.PathValue("soato"))
	if err != nil {
		badRequest(w, r, "Hudud kodi son bo'lishi kerak", FieldError{"soato", "SOATO kodi, masalan 1703"})
		return
	}
	s.sendJSON(w, r, "Hudud topilmadi", `SELECT `+regionJSON+` FROM ref.region r WHERE r.soato = $1`, soato)
}

func (s *Server) listDirections(w http.ResponseWriter, r *http.Request) {
	s.sendJSON(w, r, "", `
		SELECT json_agg(json_build_object(
			'code', d.code, 'sort', d.sort, 'color', d.color,
			'name', json_build_object('uz', d.name_uz, 'ru', d.name_ru, 'en', d.name_en),
			'pillar', json_build_object('code', p.code,
				'name', json_build_object('uz', p.name_uz, 'ru', p.name_ru, 'en', p.name_en)),
			'indicators', json_build_object(
				'total', (SELECT count(*) FROM ref.indicator i WHERE i.direction = d.code),
				'active', (SELECT count(*) FROM ref.indicator i WHERE i.direction = d.code AND i.status = 'active'))
		) ORDER BY d.sort)
		FROM ref.direction d JOIN ref.pillar p ON p.code = d.pillar`)
}

const indicatorJSON = `json_build_object(
	'code', i.code, 'direction', i.direction, 'ordinal', i.ordinal,
	'name', json_build_object('uz', i.name_uz, 'ru', coalesce(i.name_ru, i.name_uz), 'en', coalesce(i.name_en, i.name_uz)),
	'unit', i.unit_uz, 'orientation', i.orientation, 'optimum', i.optimum,
	'status', i.status, 'exclusion_reason', i.exclusion_reason,
	'coverage', json_build_object('regions', coalesce(c.regions, 0), 'observations', coalesce(c.n, 0),
		'first_year', c.first_year, 'last_year', c.last_year))`

const coverageJoin = `
	LEFT JOIN LATERAL (
		SELECT count(DISTINCT o.region) AS regions, count(*) AS n, min(o.year) AS first_year, max(o.year) AS last_year
		FROM obs.observation o WHERE o.indicator = i.code
	) c ON true`

func (s *Server) listIndicators(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	dir, status := q.Get("direction"), q.Get("status")
	if dir != "" && !directionCode.MatchString(dir) {
		badRequest(w, r, "Yo'nalish kodi noto'g'ri", FieldError{"direction", "ikki lotin bosh harfi, masalan TI"})
		return
	}
	switch status {
	case "", "active", "excluded", "draft":
	default:
		badRequest(w, r, "Holat noto'g'ri", FieldError{"status", "active | excluded | draft"})
		return
	}
	s.sendJSON(w, r, "", `
		SELECT json_agg(`+indicatorJSON+` ORDER BY d.sort, i.ordinal)
		FROM ref.indicator i JOIN ref.direction d ON d.code = i.direction`+coverageJoin+`
		WHERE ($1 = '' OR i.direction = $1) AND ($2 = '' OR i.status::text = $2)`, dir, status)
}

func (s *Server) getIndicator(w http.ResponseWriter, r *http.Request) {
	code := r.PathValue("code")
	if !indicatorCode.MatchString(code) {
		badRequest(w, r, "Indikator kodi noto'g'ri", FieldError{"code", "masalan TI-001"})
		return
	}
	s.sendJSON(w, r, "Indikator topilmadi", `
		SELECT jsonb_build_object(
			'source', CASE WHEN src.code IS NULL THEN NULL ELSE json_build_object(
				'code', src.code, 'name', src.name_uz, 'url', src.url, 'reference', i.source_ref) END
		) || `+indicatorJSON+`::jsonb
		FROM ref.indicator i LEFT JOIN ref.data_source src ON src.code = i.source_code`+coverageJoin+`
		WHERE i.code = $1`, code)
}

func (s *Server) indicatorObservations(w http.ResponseWriter, r *http.Request) {
	code := r.PathValue("code")
	if !indicatorCode.MatchString(code) {
		badRequest(w, r, "Indikator kodi noto'g'ri", FieldError{"code", "masalan TI-001"})
		return
	}
	q := r.URL.Query()
	var fields []FieldError
	region := intParam(q.Get("region"), "region", &fields)
	from := intParam(q.Get("from"), "from", &fields)
	to := intParam(q.Get("to"), "to", &fields)
	scope := q.Get("scope")
	if scope != "" && scope != "baseline" && scope != "full" {
		fields = append(fields, FieldError{"scope", "baseline | full"})
	}
	if len(fields) > 0 {
		badRequest(w, r, "So'rov parametrlari noto'g'ri", fields...)
		return
	}
	var exists bool
	if err := s.db.QueryRow(r.Context(), `SELECT EXISTS (SELECT 1 FROM ref.indicator WHERE code = $1)`, code).Scan(&exists); err != nil {
		internalError(w, r)
		return
	}
	if !exists {
		notFound(w, r, "Indikator topilmadi")
		return
	}
	s.sendJSON(w, r, "", `
		SELECT json_agg(json_build_object(
			'region', o.region, 'year', o.year,
			'value', CASE WHEN $5 = 'baseline' THEN coalesce(o.baseline_value, o.value) ELSE o.value END,
			'origin', o.origin, 'in_baseline', o.in_baseline,
			'revised', coalesce(o.baseline_value <> o.value, false)) ORDER BY o.region, o.year)
		FROM obs.observation o
		WHERE o.indicator = $1
		  AND ($2::int IS NULL OR o.region = $2)
		  AND ($3::int IS NULL OR o.year >= $3)
		  AND ($4::int IS NULL OR o.year <= $4)
		  AND ($5 <> 'baseline' OR o.in_baseline)`, code, region, from, to, scope)
}

func (s *Server) listMethodology(w http.ResponseWriter, r *http.Request) {
	s.sendJSON(w, r, "", `
		SELECT json_agg(json_build_object(
			'version', m.version, 'title', m.title, 'description', m.description,
			'panel_scope', m.panel_scope, 'first_year', m.first_year, 'last_year', m.last_year,
			'epsilon', m.epsilon, 'per_capita', m.per_capita, 'is_current', m.is_current, 'published_at', m.published_at,
			'changes', (SELECT coalesce(json_agg(json_build_object('indicator', c.indicator, 'change', c.change,
				'reason', c.reason, 'other', c.other, 'name', json_build_object('uz', i.name_uz, 'ru', i.name_ru, 'en', i.name_en))
				ORDER BY c.change, c.reason, c.indicator), '[]')
				FROM ref.methodology_change c JOIN ref.indicator i ON i.code = c.indicator WHERE c.methodology = m.version)
		) ORDER BY m.version)
		FROM ref.methodology_version m`)
}

func (s *Server) listSources(w http.ResponseWriter, r *http.Request) {
	s.sendJSON(w, r, "", `
		SELECT json_agg(json_build_object(
			'code', d.code, 'name', d.name_uz, 'url', d.url, 'provides', d.provides,
			'access', d.access, 'mode', d.mode, 'in_index', d.in_index, 'note', d.note,
			'indicators', (SELECT count(*) FROM ref.indicator i WHERE i.source_code = d.code)
		) ORDER BY d.in_index DESC, d.code)
		FROM ref.data_source d`)
}

func (s *Server) regionsGeoJSON(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/geo+json")
	var body []byte
	err := s.db.QueryRow(r.Context(), `
		SELECT json_build_object(
			'type', 'FeatureCollection',
			'attribution', 'geoBoundaries (UZB-ADM1), OpenStreetMap contributors, ODbL 1.0',
			'features', coalesce(json_agg(json_build_object(
				'type', 'Feature', 'id', r.soato,
				'properties', json_build_object('soato', r.soato, 'iso', r.iso, 'slug', r.slug,
					'name_uz', r.name_uz, 'name_ru', r.name_ru, 'name_en', r.name_en),
				'geometry', r.geometry) ORDER BY r.sort), '[]'))
		FROM ref.region r WHERE r.geometry IS NOT NULL`).Scan(&body)
	if err != nil {
		s.log.Error("geo", "err", err)
		internalError(w, r)
		return
	}
	w.Header().Set("Cache-Control", "public, max-age=3600")
	_, _ = w.Write(body)
}

func (s *Server) meta(w http.ResponseWriter, r *http.Request) {
	s.sendJSON(w, r, "", `
		SELECT json_build_object(
			'service', 'INDEX', 'version', $1::text,
			'methodology', (SELECT version FROM ref.methodology_version WHERE is_current),
			'regions', (SELECT count(*) FROM ref.region),
			'directions', (SELECT count(*) FROM ref.direction),
			'indicators', json_build_object(
				'total', (SELECT count(*) FROM ref.indicator),
				'active', (SELECT count(*) FROM ref.indicator WHERE status = 'active')),
			'observations', (SELECT count(*) FROM obs.observation),
			'years', (SELECT json_build_object('min', min(year), 'max', max(year)) FROM obs.observation))`,
		s.version)
}

func intParam(v, name string, errs *[]FieldError) *int {
	if v == "" {
		return nil
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		*errs = append(*errs, FieldError{name, "butun son kutilgan"})
		return nil
	}
	return &n
}
