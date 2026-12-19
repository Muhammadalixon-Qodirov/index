package httpapi

import (
	"errors"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/Muhammadalixon-Qodirov/index/core/internal/audit"
)

const minRationale = 10

var (
	errDecided     = errors.New("bu taklif bo'yicha qaror allaqachon qabul qilingan")
	errOwnProposal = errors.New("o'z taklifingiz bo'yicha qaror qabul qila olmaysiz: uni boshqa metodolog ko'rib chiqadi")
)

func (s *Server) listGoalposts(w http.ResponseWriter, r *http.Request) {
	status := r.URL.Query().Get("status")
	if status != "" && !slices.Contains([]string{"proposed", "approved", "rejected", "superseded"}, status) {
		badRequest(w, r, "So'rov parametrlari noto'g'ri", FieldError{"status", "proposed | approved | rejected | superseded"})
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	s.sendJSON(w, r, "", `
		SELECT json_agg(json_build_object('id', g.id, 'methodology', g.methodology, 'indicator', g.indicator,
			'name', json_build_object('uz', i.name_uz, 'ru', i.name_ru, 'en', i.name_en),
			'p5', g.p5, 'p95', g.p95, 'status', g.status, 'rationale', g.rationale,
			'current', (SELECT json_build_object('p5', a.p5, 'p95', a.p95) FROM cfg.goalpost a
				WHERE a.methodology = g.methodology AND a.indicator = g.indicator AND a.status = 'approved'),
			'proposed_by', g.proposed_by, 'proposer', p.full_name, 'proposed_at', g.proposed_at,
			'decider', d.full_name, 'decided_at', g.decided_at, 'decision_note', g.decision_note)
			ORDER BY g.methodology, i.direction, i.ordinal, g.id DESC)
		FROM cfg.goalpost g JOIN ref.indicator i ON i.code = g.indicator
		LEFT JOIN iam.app_user p ON p.id = g.proposed_by
		LEFT JOIN iam.app_user d ON d.id = g.decided_by
		WHERE $1 = '' OR g.status::text = $1`, status)
}

// proposeGoalpost yangi P5/P95 taklifini yozadi. Amaldagi qiymat tasdiqlashgacha o'zgarmaydi.
func (s *Server) proposeGoalpost(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Methodology string   `json:"methodology"`
		Indicator   string   `json:"indicator"`
		P5          *float64 `json:"p5"`
		P95         *float64 `json:"p95"`
		Rationale   string   `json:"rationale"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	req.Rationale = strings.TrimSpace(req.Rationale)
	var fields []FieldError
	if !indicatorCode.MatchString(req.Indicator) {
		fields = append(fields, FieldError{"indicator", "masalan TI-001"})
	}
	if req.P5 == nil || req.P95 == nil || *req.P95 <= *req.P5 {
		fields = append(fields, FieldError{"p95", "P95 qiymati P5 dan katta bo'lishi kerak"})
	}
	if len([]rune(req.Rationale)) < minRationale {
		fields = append(fields, FieldError{"rationale", "asos kamida 10 belgi bo'lishi kerak"})
	}
	if len(fields) > 0 {
		writeProblem(w, r, http.StatusUnprocessableEntity, "invalid-goalpost", "Taklif to'liq emas", fields...)
		return
	}
	me := principal(r.Context())
	var id int64
	err := pgx.BeginFunc(r.Context(), s.db, func(tx pgx.Tx) error {
		// Faqat tasdiqlangan chegaralardan foydalanadigan metodologiya: boshqalarida P5/P95 paneldan hisoblanadi.
		if err := tx.QueryRow(r.Context(), `
			INSERT INTO cfg.goalpost (methodology, indicator, p5, p95, rationale, proposed_by)
			SELECT m.version, i.code, $3, $4, $5, $6 FROM ref.methodology_version m, ref.indicator i
			WHERE m.version = $1 AND m.use_approved_goalposts AND i.code = $2 AND i.status = 'active'
			RETURNING id`, req.Methodology, req.Indicator, *req.P5, *req.P95, req.Rationale, me.UserID).Scan(&id); err != nil {
			return err
		}
		return audit.Record(r.Context(), tx, audit.Event{ActorID: &me.UserID, ActorRole: string(me.Role),
			Action: "goalpost.propose", ObjectType: "goalpost", ObjectID: strconv.FormatInt(id, 10), IP: s.clientIP(r),
			Details: map[string]any{"methodology": req.Methodology, "indicator": req.Indicator, "p5": *req.P5, "p95": *req.P95}})
	})
	var pgErr *pgconn.PgError
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		writeProblem(w, r, http.StatusUnprocessableEntity, "invalid-goalpost",
			"Bu metodologiyada chegaralar tasdiqlanmaydi (paneldan hisoblanadi) yoki indikator hisobda emas")
	case errors.As(err, &pgErr) && pgErr.Code == "23505":
		writeProblem(w, r, http.StatusConflict, "conflict", "Bu indikator bo'yicha ko'rib chiqilmagan taklif bor")
	case err != nil:
		s.log.Error("goalpost propose", "id", requestID(r.Context()), "err", err)
		internalError(w, r)
	default:
		writeJSON(w, http.StatusCreated, map[string]any{"id": id, "status": "proposed"})
	}
}

func (s *Server) approveGoalpost(w http.ResponseWriter, r *http.Request) {
	s.decideGoalpost(w, r, "approved")
}
func (s *Server) rejectGoalpost(w http.ResponseWriter, r *http.Request) {
	s.decideGoalpost(w, r, "rejected")
}

// decideGoalpost taklifni tasdiqlaydi yoki rad etadi. Taklif muallifi qaror qila olmaydi: bu shu
// yerda ham, cfg.goalpost jadvalidagi CHECK bilan ham bloklangan.
func (s *Server) decideGoalpost(w http.ResponseWriter, r *http.Request, decision string) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		badRequest(w, r, "Taklif identifikatori noto'g'ri", FieldError{"id", "butun son"})
		return
	}
	var req struct {
		Note string `json:"note"`
	}
	if r.ContentLength != 0 && !decodeJSON(w, r, &req) {
		return
	}
	req.Note = strings.TrimSpace(req.Note)
	if decision == "rejected" && req.Note == "" {
		writeProblem(w, r, http.StatusUnprocessableEntity, "invalid-goalpost", "Rad etish sababini yozing", FieldError{"note", "majburiy"})
		return
	}
	me := principal(r.Context())
	if me.Via != "session" {
		writeProblem(w, r, http.StatusForbidden, "forbidden", "Qaror faqat interaktiv sessiyada qabul qilinadi")
		return
	}
	err = pgx.BeginFunc(r.Context(), s.db, func(tx pgx.Tx) error {
		var methodology, indicator, status string
		var proposer *int64
		if err := tx.QueryRow(r.Context(), `
			SELECT methodology, indicator, status::text, proposed_by FROM cfg.goalpost WHERE id = $1 FOR UPDATE`, id).
			Scan(&methodology, &indicator, &status, &proposer); err != nil {
			return err
		}
		if status != "proposed" {
			return errDecided
		}
		if proposer != nil && *proposer == me.UserID {
			return errOwnProposal
		}
		if decision == "approved" {
			if _, err := tx.Exec(r.Context(), `UPDATE cfg.goalpost SET status = 'superseded'
				WHERE methodology = $1 AND indicator = $2 AND status = 'approved'`, methodology, indicator); err != nil {
				return err
			}
		}
		if _, err := tx.Exec(r.Context(), `
			UPDATE cfg.goalpost SET status = $2::cfg.goalpost_status, decided_by = $3, decided_at = now(),
				decision_note = nullif($4, '') WHERE id = $1`, id, decision, me.UserID, req.Note); err != nil {
			return err
		}
		return audit.Record(r.Context(), tx, audit.Event{ActorID: &me.UserID, ActorRole: string(me.Role),
			Action: "goalpost." + decision, ObjectType: "goalpost", ObjectID: strconv.FormatInt(id, 10), IP: s.clientIP(r),
			Details: map[string]any{"methodology": methodology, "indicator": indicator, "note": req.Note}})
	})
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		notFound(w, r, "Taklif topilmadi")
	case errors.Is(err, errDecided):
		writeProblem(w, r, http.StatusConflict, "wrong-status", err.Error())
	case errors.Is(err, errOwnProposal):
		writeProblem(w, r, http.StatusForbidden, "own-proposal", err.Error())
	case err != nil:
		s.log.Error("goalpost decide", "id", requestID(r.Context()), "err", err)
		internalError(w, r)
	default:
		w.WriteHeader(http.StatusNoContent)
	}
}
