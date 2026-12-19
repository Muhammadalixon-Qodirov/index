package httpapi

import (
	"net/http"
	"strconv"
)

const runJSON = `json_build_object(
	'id', r.id, 'methodology', r.methodology, 'compass', r.compass, 'status', r.status,
	'input_hash', r.input_hash, 'summary', r.summary, 'error', r.error,
	'created_at', r.created_at, 'started_at', r.started_at, 'finished_at', r.finished_at,
	'published_at', r.published_at)`

func (s *Server) listRuns(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	status := q.Get("status")
	switch status {
	case "", "queued", "running", "succeeded", "failed", "published", "withdrawn":
	default:
		badRequest(w, r, "Holat noto'g'ri", FieldError{"status", "queued | running | succeeded | failed | published | withdrawn"})
		return
	}
	limit := 20
	if v := q.Get("limit"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 || n > 100 {
			badRequest(w, r, "limit noto'g'ri", FieldError{"limit", "1–100"})
			return
		}
		limit = n
	}
	w.Header().Set("Cache-Control", "no-store")
	s.sendJSON(w, r, "", `
		SELECT json_agg(`+runJSON+` ORDER BY r.id DESC)
		FROM (SELECT * FROM calc.run
		      WHERE ($1 = '' OR methodology = $1) AND ($2 = '' OR status::text = $2)
		      ORDER BY id DESC LIMIT $3) r`, q.Get("methodology"), status, limit)
}

func (s *Server) getRun(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		badRequest(w, r, "Sikl identifikatori son bo'lishi kerak", FieldError{"id", "musbat butun son"})
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	s.sendJSON(w, r, "Hisob sikli topilmadi", `
		SELECT jsonb_build_object('stages', (
			SELECT json_agg(json_build_object(
				'stage', st.stage, 'name', st.name, 'status', st.status, 'message', st.message,
				'metrics', st.metrics, 'started_at', st.started_at, 'finished_at', st.finished_at)
				ORDER BY st.stage)
			FROM calc.run_stage st WHERE st.run_id = r.id)) || `+runJSON+`::jsonb
		FROM calc.run r WHERE r.id = $1`, id)
}
