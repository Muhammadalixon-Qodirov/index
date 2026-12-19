package httpapi

import (
	"errors"
	"net/http"
	"slices"
	"strconv"

	"github.com/Muhammadalixon-Qodirov/index/core/internal/ingest"
	"github.com/Muhammadalixon-Qodirov/index/core/internal/quality"
)

func (s *Server) ingestActor(r *http.Request) *ingest.Actor {
	p := principal(r.Context())
	return &ingest.Actor{UserID: p.UserID, Role: string(p.Role), IP: s.clientIP(r)}
}

// ingestError paket xatolarini HTTP javobiga o'tkazadi.
func (s *Server) ingestError(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, ingest.ErrNotFound), errors.Is(err, ingest.ErrDatasetNotFound):
		notFound(w, r, err.Error())
	case errors.Is(err, ingest.ErrInvalid):
		writeProblem(w, r, http.StatusUnprocessableEntity, "invalid-data", err.Error())
	case errors.Is(err, ingest.ErrConflict), errors.Is(err, ingest.ErrBusy):
		writeProblem(w, r, http.StatusConflict, "conflict", err.Error())
	default:
		s.log.Error("ingest", "id", requestID(r.Context()), "err", err)
		internalError(w, r)
	}
}

func (s *Server) listRules(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Cache-Control", "public, max-age=3600")
	writeJSON(w, http.StatusOK, quality.Rules)
}

// qualitySummary — sifat paneli: ochiq muammolar, hisob bloklanganmi, yo'nalishlar to'liqligi.
func (s *Server) qualitySummary(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	s.sendJSON(w, r, "", `
		WITH m AS (SELECT first_year, last_year FROM ref.methodology_version WHERE is_current),
		size AS (SELECT (SELECT count(*) FROM ref.region) * (last_year - first_year + 1) AS cells FROM m),
		ind AS (
			SELECT i.code, i.direction, count(o.value) AS present, count(*) FILTER (WHERE o.origin = 'manual') AS manual,
			       count(*) FILTER (WHERE o.baseline_value <> o.value) AS revised
			FROM ref.indicator i CROSS JOIN m
			LEFT JOIN obs.observation o ON o.indicator = i.code AND o.year BETWEEN m.first_year AND m.last_year
			WHERE i.status = 'active' GROUP BY i.code)
		SELECT json_build_object(
			'blocked', EXISTS (SELECT 1 FROM obs.validation_issue WHERE severity = 'critical' AND resolved_at IS NULL),
			'open', (SELECT json_object_agg(sv, n) FROM (
				SELECT sv::text, (SELECT count(*) FROM obs.validation_issue v WHERE v.severity = sv AND v.resolved_at IS NULL) AS n
				FROM unnest(enum_range(NULL::obs.severity)) sv) t),
			'by_rule', (SELECT json_agg(json_build_object('rule', rule, 'open', n) ORDER BY rule) FROM (
				SELECT rule, count(*) AS n FROM obs.validation_issue WHERE resolved_at IS NULL GROUP BY rule) t),
			'directions', (SELECT json_agg(json_build_object(
				'code', d.code, 'indicators', t.n, 'completeness', t.complete, 'incomplete_indicators', t.low,
				'manual', t.manual, 'revised', t.revised) ORDER BY d.sort)
				FROM ref.direction d JOIN (
					SELECT direction, count(*) AS n, sum(present)::float8 / (count(*) * max(size.cells)) AS complete,
					       count(*) FILTER (WHERE present < 0.9 * size.cells) AS low,
					       sum(manual) AS manual, sum(revised) AS revised
					FROM ind CROSS JOIN size GROUP BY direction) t ON t.direction = d.code),
			'bindings', (SELECT json_build_object('confirmed', count(*) FILTER (WHERE status = 'confirmed'),
				'proposed', count(*) FILTER (WHERE status = 'proposed')) FROM ref.siat_binding),
			'last_ingest_at', (SELECT max(finished_at) FROM obs.ingest WHERE status = 'succeeded'))`)
}

func (s *Server) listIssues(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	var fields []FieldError
	status := q.Get("status")
	if status == "" {
		status = "open"
	}
	if status != "open" && status != "resolved" && status != "all" {
		fields = append(fields, FieldError{"status", "open | resolved | all"})
	}
	if sv := q.Get("severity"); sv != "" && !slices.Contains([]string{"info", "warning", "error", "critical"}, sv) {
		fields = append(fields, FieldError{"severity", "info | warning | error | critical"})
	}
	if c := q.Get("indicator"); c != "" && !indicatorCode.MatchString(c) {
		fields = append(fields, FieldError{"indicator", "masalan TI-001"})
	}
	limit, offset := pageParams(q.Get("limit"), q.Get("offset"), &fields)
	if len(fields) > 0 {
		badRequest(w, r, "So'rov parametrlari noto'g'ri", fields...)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	s.sendJSON(w, r, "", `
		WITH f AS (
			SELECT * FROM obs.validation_issue
			WHERE ($1 = 'all' OR (resolved_at IS NULL) = ($1 = 'open'))
			  AND ($2 = '' OR severity::text = $2) AND ($3 = '' OR rule = $3) AND ($4 = '' OR indicator = $4))
		SELECT json_build_object('total', (SELECT count(*) FROM f), 'items', coalesce((
			SELECT json_agg(json_build_object(
				'id', v.id, 'rule', v.rule, 'severity', v.severity, 'indicator', v.indicator, 'indicator_name', i.name_uz,
				'region', v.region, 'year', v.year, 'message', v.message, 'details', v.details,
				'quarantined', v.pending -> 'cells', 'detected_at', v.detected_at, 'last_seen_at', v.last_seen_at,
				'resolved_at', v.resolved_at, 'resolved_by', u.full_name, 'resolution', v.resolution, 'action', v.action)
				ORDER BY v.severity DESC, v.id DESC)
			FROM (SELECT * FROM f ORDER BY severity DESC, id DESC LIMIT $5 OFFSET $6) v
			LEFT JOIN ref.indicator i ON i.code = v.indicator
			LEFT JOIN iam.app_user u ON u.id = v.resolved_by), '[]'::json))`,
		status, q.Get("severity"), q.Get("rule"), q.Get("indicator"), limit, offset)
}

func pageParams(l, o string, fields *[]FieldError) (limit, offset int) {
	limit = 50
	if p := intParam(l, "limit", fields); p != nil {
		if limit = *p; limit < 1 || limit > 500 {
			*fields = append(*fields, FieldError{"limit", "1–500"})
		}
	}
	if p := intParam(o, "offset", fields); p != nil {
		if offset = *p; offset < 0 {
			*fields = append(*fields, FieldError{"offset", "0 yoki musbat"})
		}
	}
	return limit, offset
}

func (s *Server) resolveIssue(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		badRequest(w, r, "Muammo identifikatori noto'g'ri", FieldError{"id", "butun son"})
		return
	}
	var req struct {
		Action  string `json:"action"`
		Comment string `json:"comment"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	if err := s.ingest.Resolve(r.Context(), id, req.Action, req.Comment, s.ingestActor(r)); err != nil {
		s.ingestError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) scanQuality(w http.ResponseWriter, r *http.Request) {
	res, err := s.ingest.Scan(r.Context(), s.ingestActor(r))
	if err != nil {
		s.ingestError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) listIngests(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	var fields []FieldError
	limit, offset := pageParams(q.Get("limit"), q.Get("offset"), &fields)
	if c := q.Get("indicator"); c != "" && !indicatorCode.MatchString(c) {
		fields = append(fields, FieldError{"indicator", "masalan TI-001"})
	}
	if len(fields) > 0 {
		badRequest(w, r, "So'rov parametrlari noto'g'ri", fields...)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	s.sendJSON(w, r, "", `
		SELECT json_agg(json_build_object(
			'id', g.id, 'source', g.source_code, 'kind', g.kind, 'status', g.status, 'indicator', g.indicator,
			'dataset', g.dataset, 'document', g.document, 'stats', g.stats, 'rows_read', g.rows_read,
			'rows_written', g.rows_written, 'message', g.message, 'user', u.full_name, 'started_at', g.started_at,
			'duration_ms', round(extract(epoch FROM g.finished_at - g.started_at) * 1000)) ORDER BY g.id DESC)
		FROM (SELECT * FROM obs.ingest WHERE $1 = '' OR indicator = $1 ORDER BY id DESC LIMIT $2 OFFSET $3) g
		LEFT JOIN iam.app_user u ON u.id = g.created_by`, q.Get("indicator"), limit, offset)
}

// manualForm — qo'lda kiritish jadvali: 14 hudud, joriy va oldingi yil qiymatlari bilan.
func (s *Server) manualForm(w http.ResponseWriter, r *http.Request) {
	code := r.PathValue("indicator")
	year, err := strconv.Atoi(r.PathValue("year"))
	if !indicatorCode.MatchString(code) || err != nil || year < 1990 || year > nowFunc().Year() {
		badRequest(w, r, "Indikator kodi yoki yil noto'g'ri")
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	s.sendJSON(w, r, "Indikator topilmadi", `
		SELECT json_build_object('indicator', i.code, 'name', i.name_uz, 'unit', i.unit_uz, 'year', $2::int,
			'rows', (SELECT json_agg(json_build_object('region', rg.soato, 'name', rg.name_uz,
				'value', o.value, 'origin', o.origin, 'doc_ref', o.doc_ref, 'previous', p.value) ORDER BY rg.sort)
				FROM ref.region rg
				LEFT JOIN obs.observation o ON o.indicator = i.code AND o.region = rg.soato AND o.year = $2
				LEFT JOIN obs.observation p ON p.indicator = i.code AND p.region = rg.soato AND p.year = $2 - 1))
		FROM ref.indicator i WHERE i.code = $1`, code, year)
}

func (s *Server) manualEntry(w http.ResponseWriter, r *http.Request) {
	var req ingest.Entry
	if !decodeJSON(w, r, &req) {
		return
	}
	res, err := s.ingest.Manual(r.Context(), req, s.ingestActor(r))
	if err != nil {
		s.ingestError(w, r, err)
		return
	}
	status := http.StatusOK
	if res.Saved {
		status = http.StatusCreated
	} else if !req.DryRun {
		status = http.StatusUnprocessableEntity // qiymatlar rad etildi, sabablari findings da
	}
	writeJSON(w, status, res)
}

func (s *Server) listBindings(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	s.sendJSON(w, r, "", `
		SELECT json_agg(json_build_object(
			'indicator', i.code, 'name', i.name_uz, 'unit', i.unit_uz, 'dataset', b.dataset, 'status', b.status,
			'evidence', b.evidence, 'confirmed_by', u.full_name, 'confirmed_at', b.confirmed_at,
			'checked_at', b.checked_at, 'loaded_at', b.loaded_at) ORDER BY d.sort, i.ordinal)
		FROM ref.indicator i JOIN ref.direction d ON d.code = i.direction
		LEFT JOIN ref.siat_binding b ON b.indicator = i.code
		LEFT JOIN iam.app_user u ON u.id = b.confirmed_by`)
}

// checkBinding — PUT: to'plamni taklif qilish yoki (dataset berilmasa) qayta solishtirish.
func (s *Server) checkBinding(w http.ResponseWriter, r *http.Request) {
	code := r.PathValue("indicator")
	if !indicatorCode.MatchString(code) {
		badRequest(w, r, "Indikator kodi noto'g'ri", FieldError{"indicator", "masalan TI-001"})
		return
	}
	var req struct {
		Dataset int `json:"dataset"`
	}
	if r.ContentLength != 0 && !decodeJSON(w, r, &req) {
		return
	}
	if req.Dataset < 0 || req.Dataset > 1_000_000 {
		badRequest(w, r, "To'plam raqami noto'g'ri", FieldError{"dataset", "musbat butun son"})
		return
	}
	ev, err := s.ingest.Propose(r.Context(), code, req.Dataset, s.ingestActor(r))
	if err != nil {
		known := errors.Is(err, ingest.ErrNotFound) || errors.Is(err, ingest.ErrDatasetNotFound)
		if !known && errors.Is(err, ingest.ErrUpstream) {
			s.log.Warn("SIAT", "indicator", code, "err", err)
			writeProblem(w, r, http.StatusBadGateway, "source-unavailable", err.Error())
			return
		}
		s.ingestError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, ev)
}

func (s *Server) confirmBinding(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Dataset int `json:"dataset"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	if err := s.ingest.Confirm(r.Context(), r.PathValue("indicator"), req.Dataset, s.ingestActor(r)); err != nil {
		s.ingestError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) syncState(w http.ResponseWriter, _ *http.Request) {
	running, last := s.ingest.State()
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, map[string]any{"running": running, "last": last})
}

// startSync yuklashni fonda boshlaydi; holati GET /ingest/siat orqali kuzatiladi.
func (s *Server) startSync(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Indicators []string `json:"indicators"`
		Force      bool     `json:"force"`
	}
	if r.ContentLength != 0 && !decodeJSON(w, r, &req) {
		return
	}
	for _, c := range req.Indicators {
		if !indicatorCode.MatchString(c) {
			badRequest(w, r, "Indikator kodi noto'g'ri", FieldError{"indicators", "masalan TI-001"})
			return
		}
	}
	if running, _ := s.ingest.State(); running {
		s.ingestError(w, r, ingest.ErrBusy)
		return
	}
	actor := s.ingestActor(r)
	go func() {
		if _, err := s.ingest.Sync(s.background, ingest.SyncOptions{Indicators: req.Indicators, Force: req.Force}, actor); err != nil {
			s.log.Warn("SIAT sinxronlash", "err", err)
		}
	}()
	w.Header().Set("Location", "/api/v1/ingest/siat")
	writeJSON(w, http.StatusAccepted, map[string]string{"status": "started", "href": "/api/v1/ingest/siat"})
}
