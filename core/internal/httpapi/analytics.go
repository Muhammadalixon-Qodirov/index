package httpapi

import (
	"encoding/json"
	"errors"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

// diagnosticNote har bir tavsiya bilan birga qaytariladi (TT talabi).
const diagnosticNote = "Diagnostik natija, siyosiy qarorni almashtirmaydi."

const forecastNote = "Prognoz — rasmiy statistika emas va indeks hisobiga kirmaydi."

var districtMetric = regexp.MustCompile(`^[A-Z_]{3,20}$`)

// analysisRef — natijalari qaytarilayotgan tahlil.
type analysisRef struct {
	ID         int64           `json:"id"`
	Version    string          `json:"version"`
	FinishedAt time.Time       `json:"finished_at"`
	Params     json.RawMessage `json:"params"`
	Metrics    json.RawMessage `json:"metrics"`
}

// analysis siklning (runID nil — tumanlarning) oxirgi tahlilini topadi.
func (s *Server) analysis(w http.ResponseWriter, r *http.Request, runID *int64) (*analysisRef, bool) {
	a := &analysisRef{}
	err := s.db.QueryRow(r.Context(), `
		SELECT id, version, finished_at, params, metrics FROM ml.job
		WHERE run_id IS NOT DISTINCT FROM $1 ORDER BY id DESC LIMIT 1`, runID).
		Scan(&a.ID, &a.Version, &a.FinishedAt, &a.Params, &a.Metrics)
	if errors.Is(err, pgx.ErrNoRows) {
		writeProblem(w, r, http.StatusNotFound, "analysis-not-ready", "Bu natija uchun tahlil hali bajarilmagan")
		return nil, false
	}
	if err != nil {
		s.log.Error("analysis", "id", requestID(r.Context()), "err", err)
		internalError(w, r)
		return nil, false
	}
	return a, true
}

// sendAnalysis: {"run", "analysis", "note", "data"}. Yopiq bo'lim javoblari keshlanmaydi.
func (s *Server) sendAnalysis(w http.ResponseWriter, r *http.Request, run *runRef, a *analysisRef, public bool,
	note, sql string, args ...any) {
	var body json.RawMessage
	if err := s.db.QueryRow(r.Context(), sql, args...).Scan(&body); err != nil {
		s.log.Error("analysis query", "id", requestID(r.Context()), "err", err)
		internalError(w, r)
		return
	}
	if public && (run == nil || run.Official) {
		w.Header().Set("Cache-Control", "public, max-age=300")
	} else {
		w.Header().Set("Cache-Control", "private, no-store")
	}
	out := map[string]any{"analysis": a, "data": body}
	if run != nil {
		out["run"] = run
	}
	if note != "" {
		out["note"] = note
	}
	writeJSON(w, http.StatusOK, out)
}

// runAnalysis — sikl va uning tahlili.
func (s *Server) runAnalysis(w http.ResponseWriter, r *http.Request) (*runRef, *analysisRef, bool) {
	run, ok := s.resolveRun(w, r)
	if !ok {
		return nil, nil, false
	}
	a, ok := s.analysis(w, r, &run.ID)
	return run, a, ok
}

func (s *Server) sensitivity(w http.ResponseWriter, r *http.Request) {
	run, a, ok := s.runAnalysis(w, r)
	if !ok {
		return
	}
	s.sendAnalysis(w, r, run, a, true, "", `
		SELECT coalesce(json_agg(json_build_object('method', method, 'spearman', spearman, 'kendall', kendall,
			'max_shift', max_shift, 'detail', detail) ORDER BY spearman DESC, method), '[]')
		FROM ml.sensitivity WHERE job_id = $1`, a.ID)
}

func (s *Server) clusterProfiles(w http.ResponseWriter, r *http.Request) {
	run, a, ok := s.runAnalysis(w, r)
	if !ok {
		return
	}
	s.sendAnalysis(w, r, run, a, true,
		"K1–K4 toifalari nisbiy: hududning boshqa hududlarga nisbatan o'rnini bildiradi, mutlaq bahoni emas.", `
		SELECT coalesce(json_agg(json_build_object('soato', p.region, 'cluster', p.cluster, 'profile', p.profile)
			ORDER BY g.sort), '[]')
		FROM ml.cluster_profile p JOIN ref.region g ON g.soato = p.region WHERE p.job_id = $1`, a.ID)
}

func (s *Server) forecast(w http.ResponseWriter, r *http.Request) {
	var fields []FieldError
	region := intParam(r.URL.Query().Get("region"), "region", &fields)
	target := r.URL.Query().Get("target")
	if target != "" && target != "HITHI" && target != "ITI" && !directionCode.MatchString(target) {
		fields = append(fields, FieldError{"target", "HITHI | ITI | yo'nalish kodi"})
	}
	if len(fields) > 0 {
		badRequest(w, r, "So'rov parametrlari noto'g'ri", fields...)
		return
	}
	run, a, ok := s.runAnalysis(w, r)
	if !ok {
		return
	}
	s.sendAnalysis(w, r, run, a, false, forecastNote, `
		SELECT json_build_object(
			'series', coalesce((SELECT json_agg(json_build_object('target', f.target, 'soato', f.region,
					'model', f.model, 'points', f.points) ORDER BY f.target, f.region) FROM (
				SELECT target, region, model, json_agg(json_build_object('year', year, 'value', value,
					'lo80', lo80, 'hi80', hi80, 'lo95', lo95, 'hi95', hi95) ORDER BY year) AS points
				FROM ml.forecast WHERE job_id = $1 AND ($2 = '' OR target = $2) AND ($3::int IS NULL OR region = $3)
				GROUP BY target, region, model) f), '[]'),
			'quality', coalesce((SELECT json_agg(json_build_object('target', target, 'model', model,
					'horizon', horizon, 'period', period, 'n', n, 'mae', mae, 'rmse', rmse, 'skill', skill,
					'cover80', cover80, 'cover95', cover95, 'selected', selected)
					ORDER BY target, selected DESC, model, period, horizon)
				FROM ml.backtest WHERE job_id = $1 AND ($2 = '' OR target = CASE WHEN $2 IN ('HITHI', 'ITI') THEN $2
					ELSE 'DIRECTIONS' END)), '[]'))`, a.ID, target, region)
}

func (s *Server) riskZones(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	var fields []FieldError
	region := intParam(q.Get("region"), "region", &fields)
	if lv := q.Get("level"); lv != "" && !slices.Contains([]string{"high", "medium", "watch"}, lv) {
		fields = append(fields, FieldError{"level", "high | medium | watch"})
	}
	if len(fields) > 0 {
		badRequest(w, r, "So'rov parametrlari noto'g'ri", fields...)
		return
	}
	run, a, ok := s.runAnalysis(w, r)
	if !ok {
		return
	}
	s.sendAnalysis(w, r, run, a, false, diagnosticNote, `
		SELECT coalesce(json_agg(json_build_object('soato', z.region, 'direction', z.direction, 'level', z.level,
			'score', z.score, 'trend', z.trend, 'dispersion', z.dispersion, 'reasons', z.reasons, 'evidence', z.evidence,
			-- Strategik kompas shu yo'nalishda qaysi vositani ustun qo'yadi.
			'leading_instrument', (SELECT m.instrument FROM calc.strategy_mix m
				WHERE m.run_id = $2 AND m.region = z.region AND m.direction = z.direction
				ORDER BY m.share DESC, m.instrument LIMIT 1))
			ORDER BY z.direction IS NOT NULL, array_position(ARRAY['high', 'medium', 'watch'], z.level), z.score), '[]')
		FROM ml.risk_zone z
		WHERE z.job_id = $1 AND ($3::int IS NULL OR z.region = $3) AND ($4 = '' OR z.level = $4)`,
		a.ID, run.ID, region, q.Get("level"))
}

// compass — strategik kompas koeffitsiyentlari. Ulush = baza · κ(toifa) · τ(tendensiya) / Z: interfeys
// shu qiymatlardan hisobning har bir oraliq qadamini ko'rsatadi.
func (s *Server) compass(w http.ResponseWriter, r *http.Request) {
	run, ok := s.resolveRun(w, r)
	if !ok {
		return
	}
	w.Header().Set("Cache-Control", "private, no-store")
	s.sendJSON(w, r, "Kompas topilmadi", `
		SELECT json_build_object('version', c.version, 'source', c.source, 'run', $1::bigint,
			'base', (SELECT json_object_agg(k, v) FROM (SELECT direction AS k, json_object_agg(instrument, share) AS v
				FROM cfg.dbni_base WHERE compass = c.version GROUP BY direction) t),
			'kappa', (SELECT json_object_agg(k, v) FROM (SELECT cluster AS k, json_object_agg(instrument, kappa) AS v
				FROM cfg.cluster_coef WHERE compass = c.version GROUP BY cluster) t),
			'tau', (SELECT json_object_agg(k, v) FROM (SELECT trend AS k, json_object_agg(instrument, tau) AS v
				FROM cfg.trend_coef WHERE compass = c.version GROUP BY trend) t),
			'cluster_mins', (SELECT json_object_agg(code, min_hithi) FROM cfg.cluster
				WHERE compass = c.version AND min_hithi IS NOT NULL))
		FROM cfg.compass c WHERE c.version = (SELECT compass FROM calc.run WHERE id = $1)`, run.ID)
}

func (s *Server) anomalies(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	var fields []FieldError
	if c := q.Get("indicator"); c != "" && !indicatorCode.MatchString(c) {
		fields = append(fields, FieldError{"indicator", "masalan TI-001"})
	}
	if k := q.Get("kind"); k != "" && !slices.Contains([]string{"spike", "shift", "break"}, k) {
		fields = append(fields, FieldError{"kind", "spike | shift | break"})
	}
	limit, offset := pageParams(q.Get("limit"), q.Get("offset"), &fields)
	if len(fields) > 0 {
		badRequest(w, r, "So'rov parametrlari noto'g'ri", fields...)
		return
	}
	run, a, ok := s.runAnalysis(w, r)
	if !ok {
		return
	}
	s.sendAnalysis(w, r, run, a, false, "Qiymat avtomatik o'zgartirilmaydi: uni operator manba bilan solishtiradi.", `
		WITH f AS (SELECT * FROM ml.anomaly WHERE job_id = $1 AND ($2 = '' OR indicator = $2) AND ($3 = '' OR kind = $3))
		SELECT json_build_object('total', (SELECT count(*) FROM f), 'items', coalesce((
			SELECT json_agg(json_build_object('indicator', x.indicator, 'indicator_name', i.name_uz, 'soato', x.region,
				'year', x.year, 'kind', x.kind, 'value', x.value, 'expected', x.expected, 'lo', x.lo, 'hi', x.hi,
				'score', x.score) ORDER BY x.year DESC, x.score DESC)
			FROM (SELECT * FROM f ORDER BY year DESC, score DESC, indicator, region LIMIT $4 OFFSET $5) x
			JOIN ref.indicator i ON i.code = x.indicator), '[]'))`,
		a.ID, q.Get("indicator"), q.Get("kind"), limit, offset)
}

// --- tumanlar ---

func (s *Server) listDistricts(w http.ResponseWriter, r *http.Request) {
	var fields []FieldError
	region := intParam(r.URL.Query().Get("region"), "region", &fields)
	if len(fields) > 0 {
		badRequest(w, r, "So'rov parametrlari noto'g'ri", fields...)
		return
	}
	s.sendJSON(w, r, "", `
		SELECT coalesce(json_agg(json_build_object('code', d.code, 'region', d.region, 'is_city', d.is_city,
			'name', json_build_object('uz', d.name_uz, 'ru', d.name_ru, 'en', d.name_en),
			'population_thousand', c.population_thousand, 'urban_share', c.urban_share, 'density', c.density, 'year', c.year)
			ORDER BY d.code), '[]')
		FROM ref.district d LEFT JOIN LATERAL (
			SELECT * FROM obs.district_context c WHERE c.district = d.code ORDER BY year DESC LIMIT 1) c ON true
		WHERE $1::int IS NULL OR d.region = $1`, region)
}

func (s *Server) listDistrictMetrics(w http.ResponseWriter, r *http.Request) {
	s.sendJSON(w, r, "", `
		SELECT coalesce(json_agg(json_build_object('code', m.code, 'direction', m.direction,
			'name', json_build_object('uz', m.name_uz, 'ru', m.name_ru, 'en', m.name_en), 'unit', m.unit_uz,
			'orientation', m.orientation, 'siat_datasets', m.datasets, 'shortage_unit', m.gap_unit_uz,
			'first_year', (SELECT min(year) FROM obs.district_observation o WHERE o.metric = m.code),
			'last_year', (SELECT max(year) FROM obs.district_observation o WHERE o.metric = m.code))
			ORDER BY m.sort), '[]')
		FROM ref.district_metric m`)
}

// districtValues bitta ko'rsatkichning barcha tumanlardagi qiymati; standart — oxirgi yil.
func (s *Server) districtValues(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	var fields []FieldError
	region := intParam(q.Get("region"), "region", &fields)
	year := intParam(q.Get("year"), "year", &fields)
	if !districtMetric.MatchString(q.Get("metric")) {
		fields = append(fields, FieldError{"metric", "masalan DOCTORS"})
	}
	if len(fields) > 0 {
		badRequest(w, r, "So'rov parametrlari noto'g'ri", fields...)
		return
	}
	s.sendJSON(w, r, "Bunday ko'rsatkich yoki yil yo'q", `
		WITH y AS (SELECT coalesce($3::int, max(year)) AS year FROM obs.district_observation WHERE metric = $1)
		SELECT CASE WHEN count(*) > 0 THEN json_build_object('metric', $1::text, 'year', (SELECT year FROM y),
			'values', json_agg(json_build_object('code', d.code, 'region', d.region, 'is_city', d.is_city,
				'name', json_build_object('uz', d.name_uz, 'ru', d.name_ru, 'en', d.name_en), 'value', o.value)
				ORDER BY o.value DESC, d.code)) END
		FROM obs.district_observation o JOIN ref.district d ON d.code = o.district
		WHERE o.metric = $1 AND o.year = (SELECT year FROM y) AND ($2::int IS NULL OR d.region = $2)`,
		q.Get("metric"), region, year)
}

// districtSeries — bitta tumanning barcha ko'rsatkichlari; d — ref.district satri.
const districtSeries = `
	json_build_object('code', d.code, 'region', d.region, 'is_city', d.is_city,
		'name', json_build_object('uz', d.name_uz, 'ru', d.name_ru, 'en', d.name_en),
		'population_thousand', (SELECT population_thousand FROM obs.district_context c
			WHERE c.district = d.code ORDER BY year DESC LIMIT 1),
		'metrics', (SELECT json_object_agg(x.metric, x.series) FROM (
			SELECT metric, json_agg(json_build_object('year', year, 'value', value) ORDER BY year) AS series
			FROM obs.district_observation o WHERE o.district = d.code GROUP BY metric) x))`

func (s *Server) getDistrict(w http.ResponseWriter, r *http.Request) {
	code, ok := districtCode(w, r)
	if !ok {
		return
	}
	s.sendJSON(w, r, "Tuman topilmadi", `SELECT `+districtSeries+` FROM ref.district d WHERE d.code = $1`, code)
}

// compareDistricts ?codes=a,b,… bo'yicha 2–6 tumanni yonma-yon qaytaradi.
func (s *Server) compareDistricts(w http.ResponseWriter, r *http.Request) {
	var codes []int32
	for _, p := range strings.Split(r.URL.Query().Get("codes"), ",") {
		n, err := strconv.ParseInt(strings.TrimSpace(p), 10, 32)
		if err != nil {
			codes = nil
			break
		}
		if !slices.Contains(codes, int32(n)) {
			codes = append(codes, int32(n))
		}
	}
	if len(codes) < 2 || len(codes) > 6 {
		badRequest(w, r, "2 tadan 6 tagacha tuman kodi kerak", FieldError{"codes", "masalan 1710401,1703202"})
		return
	}
	s.sendJSON(w, r, "Tuman topilmadi", `
		SELECT CASE WHEN count(*) = cardinality($1::int[]) THEN
			json_agg(`+districtSeries+` ORDER BY array_position($1::int[], d.code)) END
		FROM ref.district d WHERE d.code = ANY ($1)`, codes)
}

// districtGaps bitta ko'rsatkich bo'yicha tumanlarni eng katta yetishmovchilikdan boshlab qaytaradi.
func (s *Server) districtGaps(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	var fields []FieldError
	region := intParam(q.Get("region"), "region", &fields)
	metric := q.Get("metric")
	if !districtMetric.MatchString(metric) {
		fields = append(fields, FieldError{"metric", "masalan DOCTORS"})
	}
	status := q.Get("status")
	if status != "" && !slices.Contains([]string{"behind", "typical", "ahead"}, status) {
		fields = append(fields, FieldError{"status", "behind | typical | ahead"})
	}
	if len(fields) > 0 {
		badRequest(w, r, "So'rov parametrlari noto'g'ri", fields...)
		return
	}
	a, ok := s.analysis(w, r, nil)
	if !ok {
		return
	}
	s.sendAnalysis(w, r, nil, a, false, districtNote, `
		SELECT coalesce(json_agg(json_build_object('code', d.code, 'region', d.region, 'name', d.name_uz,
			'is_city', d.is_city, 'year', g.year, 'value', g.value, 'benchmark', g.benchmark, 'ratio', g.ratio,
			'position', g.position, 'shortage', g.shortage, 'status', g.status, 'reliable', `+reliablePeers+`)
			ORDER BY g.shortage DESC NULLS LAST, g.position, d.code), '[]')
		FROM ml.district_gap g JOIN ref.district d ON d.code = g.district
		WHERE g.job_id = $1 AND g.metric = $2 AND ($3::int IS NULL OR d.region = $3) AND ($4 = '' OR g.status = $4)`,
		a.ID, metric, region, status)
}

const districtNote = diagnosticNote + " Me'yor — o'xshash 10 ta tumanning medianasi. Yirik shahar muassasalari " +
	"qo'shni tumanlarga ham xizmat ko'rsatadi, shuning uchun raqam ehtiyojning yuqori chegarasi sifatida o'qiladi."

// reliablePeers — o'xshash tumanlar haqiqatan yaqinmi (standart og'ish birligidagi o'rtacha masofa).
const reliablePeers = `(SELECT avg(p.distance) < 1.5 FROM ml.district_peer p WHERE p.job_id = g.job_id AND p.district = g.district)`

func (s *Server) districtProfile(w http.ResponseWriter, r *http.Request) {
	code, ok := districtCode(w, r)
	if !ok {
		return
	}
	a, ok := s.analysis(w, r, nil)
	if !ok {
		return
	}
	var exists bool
	if err := s.db.QueryRow(r.Context(), `SELECT EXISTS (SELECT 1 FROM ref.district WHERE code = $1)`, code).Scan(&exists); err != nil {
		internalError(w, r)
		return
	}
	if !exists {
		notFound(w, r, "Tuman topilmadi")
		return
	}
	s.sendAnalysis(w, r, nil, a, false, districtNote, `
		SELECT json_build_object(
			'code', $2::int,
			'peers', coalesce((SELECT json_agg(json_build_object('code', d.code, 'name', d.name_uz, 'region', d.region,
					'distance', p.distance) ORDER BY p.rank)
				FROM ml.district_peer p JOIN ref.district d ON d.code = p.peer WHERE p.job_id = $1 AND p.district = $2), '[]'),
			'metrics', coalesce((SELECT json_agg(json_build_object('metric', g.metric, 'name', m.name_uz, 'unit', m.unit_uz,
					'orientation', m.orientation, 'year', g.year, 'value', g.value, 'benchmark', g.benchmark,
					'ratio', g.ratio, 'position', g.position, 'shortage', g.shortage, 'shortage_unit', m.gap_unit_uz,
					'status', g.status, 'reliable', `+reliablePeers+`) ORDER BY m.sort)
				FROM ml.district_gap g JOIN ref.district_metric m ON m.code = g.metric
				WHERE g.job_id = $1 AND g.district = $2), '[]'))`, a.ID, code)
}

func districtCode(w http.ResponseWriter, r *http.Request) (int, bool) {
	code, err := strconv.ParseInt(r.PathValue("code"), 10, 32)
	if err != nil {
		badRequest(w, r, "Tuman kodi son bo'lishi kerak", FieldError{"code", "7 xonali kod"})
		return 0, false
	}
	return int(code), true
}
