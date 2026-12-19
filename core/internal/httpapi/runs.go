package httpapi

import (
	"encoding/hex"
	"errors"
	"net/http"
	"strconv"

	"github.com/jackc/pgx/v5"

	"github.com/Muhammadalixon-Qodirov/index/core/internal/auth"
	"github.com/Muhammadalixon-Qodirov/index/core/internal/calc"
	"github.com/Muhammadalixon-Qodirov/index/core/internal/sign"
)

const runJSON = `json_build_object(
	'id', r.id, 'methodology', r.methodology, 'compass', r.compass, 'status', r.status,
	'input_hash', r.input_hash, 'summary', r.summary, 'error', r.error,
	'created_at', r.created_at, 'started_at', r.started_at, 'finished_at', r.finished_at,
	'published_at', r.published_at, 'signature_id', r.signature_id)`

// publicRun — ochiq qismda ko'rinadigan sikllar: hech bo'lmasa bir marta rasmiy e'lon qilingan.
const publicRun = `(published_at IS NOT NULL)`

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
	internal := principal(r.Context()).Can(auth.PermRunsInternal)
	w.Header().Set("Cache-Control", "no-store")
	s.sendJSON(w, r, "", `
		SELECT json_agg(`+runJSON+` ORDER BY r.id DESC)
		FROM (SELECT * FROM calc.run
		      WHERE ($1 = '' OR methodology = $1) AND ($2 = '' OR status::text = $2) AND ($4 OR `+publicRun+`)
		      ORDER BY id DESC LIMIT $3) r`, q.Get("methodology"), status, limit, internal)
}

func runID(w http.ResponseWriter, r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		badRequest(w, r, "Sikl identifikatori musbat butun son bo'lishi kerak", FieldError{"id", "musbat butun son"})
		return 0, false
	}
	return id, true
}

func (s *Server) getRun(w http.ResponseWriter, r *http.Request) {
	id, ok := runID(w, r)
	if !ok {
		return
	}
	internal := principal(r.Context()).Can(auth.PermRunsInternal)
	w.Header().Set("Cache-Control", "no-store")
	s.sendJSON(w, r, "Hisob sikli topilmadi", `
		SELECT jsonb_build_object('stages', (
			SELECT json_agg(json_build_object(
				'stage', st.stage, 'name', st.name, 'status', st.status, 'message', st.message,
				'metrics', st.metrics, 'started_at', st.started_at, 'finished_at', st.finished_at)
				ORDER BY st.stage)
			FROM calc.run_stage st WHERE st.run_id = r.id)) || `+runJSON+`::jsonb
		FROM calc.run r WHERE r.id = $1 AND ($2 OR `+publicRun+`)`, id, internal)
}

// createRun siklni navbatga qo'yadi va fonda bajaradi: 202 + Location qaytadi,
// holat GET /runs/{id} orqali kuzatiladi.
func (s *Server) createRun(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Methodology string `json:"methodology"`
		Compass     string `json:"compass"`
	}
	if r.ContentLength != 0 && !decodeJSON(w, r, &req) {
		return
	}
	p := principal(r.Context())
	id, err := s.runner.Create(r.Context(), calc.Request{
		Methodology: req.Methodology, Compass: req.Compass,
		Actor: &calc.Actor{UserID: p.UserID, FullName: p.FullName, Role: string(p.Role), IP: s.clientIP(r)},
	})
	if err != nil {
		writeProblem(w, r, http.StatusUnprocessableEntity, "invalid-run", err.Error())
		return
	}
	go func() {
		// Boshqa sikl bajarilayotgan bo'lsa, buni navbatdan calc.Runner.Work oladi.
		if err := s.runner.Execute(s.background, id); err != nil && !errors.Is(err, calc.ErrBusy) {
			s.log.Warn("fon sikli", "run", id, "err", err)
		}
	}()
	loc := "/api/v1/runs/" + strconv.FormatInt(id, 10)
	w.Header().Set("Location", loc)
	writeJSON(w, http.StatusAccepted, map[string]any{"id": id, "status": "queued", "href": loc})
}

// confirmSignature — mock E-IMZO rejimida imzo foydalanuvchi parolini qayta kiritish bilan
// tasdiqlanadi (haqiqiy E-IMZO da bu qadamni kalit PIN-kodi bajaradi).
func (s *Server) confirmSignature(w http.ResponseWriter, r *http.Request, password string) bool {
	p := principal(r.Context())
	if p.Via != "session" {
		writeProblem(w, r, http.StatusForbidden, "forbidden", "Imzo faqat interaktiv sessiyada qo'yiladi")
		return false
	}
	if !s.auth.CheckPassword(r.Context(), p.UserID, password) {
		writeProblem(w, r, http.StatusUnprocessableEntity, "signature-rejected", "Imzoni tasdiqlash paroli noto'g'ri",
			FieldError{"password", "noto'g'ri"})
		return false
	}
	return true
}

func (s *Server) actor(r *http.Request) calc.Actor {
	p := principal(r.Context())
	return calc.Actor{UserID: p.UserID, FullName: p.FullName, Role: string(p.Role), IP: s.clientIP(r)}
}

func (s *Server) publishRun(w http.ResponseWriter, r *http.Request) {
	id, ok := runID(w, r)
	if !ok {
		return
	}
	var req struct {
		Password string `json:"password"`
	}
	if !decodeJSON(w, r, &req) || !s.confirmSignature(w, r, req.Password) {
		return
	}
	s.runTransition(w, r, id, calc.Publish(r.Context(), s.db, s.signer, id, s.actor(r)))
}

func (s *Server) withdrawRun(w http.ResponseWriter, r *http.Request) {
	id, ok := runID(w, r)
	if !ok {
		return
	}
	var req struct {
		Password string `json:"password"`
		Reason   string `json:"reason"`
	}
	if !decodeJSON(w, r, &req) || !s.confirmSignature(w, r, req.Password) {
		return
	}
	s.runTransition(w, r, id, calc.Withdraw(r.Context(), s.db, s.signer, id, req.Reason, s.actor(r)))
}

func (s *Server) runTransition(w http.ResponseWriter, r *http.Request, id int64, err error) {
	switch {
	case errors.Is(err, calc.ErrNotFound):
		notFound(w, r, err.Error())
	case errors.Is(err, calc.ErrWrongStatus):
		writeProblem(w, r, http.StatusConflict, "wrong-status", err.Error())
	case err != nil:
		writeProblem(w, r, http.StatusUnprocessableEntity, "invalid-request", err.Error())
	default:
		s.getRun(w, r)
	}
}

// runSignature e'lon qilingan natijaning imzosini ko'rsatadi va uni qayta tekshiradi —
// har kim rasmiy natijaning haqiqiyligini tekshira oladi.
func (s *Server) runSignature(w http.ResponseWriter, r *http.Request) {
	id, ok := runID(w, r)
	if !ok {
		return
	}
	var sigID *int64
	var methodology, compass string
	var hash *string
	err := s.db.QueryRow(r.Context(), `SELECT signature_id, methodology, compass, input_hash FROM calc.run WHERE id = $1`, id).
		Scan(&sigID, &methodology, &compass, &hash)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && sigID == nil) {
		notFound(w, r, "Sikl imzolanmagan")
		return
	}
	if err != nil {
		internalError(w, r)
		return
	}
	sg, err := sign.Load(r.Context(), s.db, s.signer, *sigID)
	if err != nil {
		internalError(w, r)
		return
	}
	expected := calc.RunPayloadHash(id, methodology, compass, *hash)
	sg.Valid = sg.Valid && sg.PayloadHash == hexString(expected)
	writeJSON(w, http.StatusOK, sg)
}

func hexString(b []byte) string { return hex.EncodeToString(b) }
