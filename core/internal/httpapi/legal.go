package httpapi

import (
	"errors"
	"net/http"
	"slices"
	"strconv"

	"github.com/Muhammadalixon-Qodirov/index/core/internal/auth"
	"github.com/Muhammadalixon-Qodirov/index/core/internal/legal"
)

// taskJSON topshiriqning umumiy ko'rinishi. paragraph_lex_id — rasmiy matndagi aniq bandga havola.
const taskJSON = `'id', t.id, 'clause', t.clause, 'paragraph_lex_id', p.lex_id, 'context', t.context, 'text', t.body,
	'details', t.details, 'deadline', t.deadline, 'deadline_text', t.deadline_text, 'deadline_kind', t.deadline_kind,
	'funding', t.funding, 'direction', t.direction, 'all_regions', t.all_regions,
	'regions', (SELECT coalesce(json_agg(tr.region ORDER BY rg.sort), '[]') FROM legal.task_region tr
		JOIN ref.region rg ON rg.soato = tr.region WHERE tr.task = t.id),
	'executors', (SELECT coalesce(json_agg(json_build_object('code', x.executor, 'lead', x.lead,
		'name', CASE WHEN e.code IS NULL THEN json_build_object('uz', x.name, 'ru', x.name, 'en', x.name)
			ELSE json_build_object('uz', e.name_uz, 'ru', e.name_ru, 'en', e.name_en) END) ORDER BY x.lead DESC, x.sort), '[]')
		FROM legal.task_executor x LEFT JOIN legal.executor e ON e.code = x.executor WHERE x.task = t.id)`

const documentJSON = `'id', d.id, 'lex_id', d.lex_id, 'kind', d.kind, 'number', d.number, 'title', d.title,
	'adopted', d.adopted, 'effective', d.effective, 'revision', d.revision`

func (s *Server) legalActor(r *http.Request) *legal.Actor {
	p := principal(r.Context())
	return &legal.Actor{UserID: p.UserID, FullName: p.FullName, Role: string(p.Role), IP: s.clientIP(r)}
}

// legalError modul xatosini HTTP javobga aylantiradi (nil — 204).
func (s *Server) legalError(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case err == nil:
		w.WriteHeader(http.StatusNoContent)
	case errors.Is(err, legal.ErrNotFound):
		notFound(w, r, err.Error())
	case errors.Is(err, legal.ErrNoDocument):
		notFound(w, r, err.Error())
	case errors.Is(err, legal.ErrInvalid), errors.Is(err, legal.ErrUnsupported):
		writeProblem(w, r, http.StatusUnprocessableEntity, "invalid-document", err.Error())
	case errors.Is(err, legal.ErrStatus), errors.Is(err, legal.ErrBusy):
		writeProblem(w, r, http.StatusConflict, "wrong-status", err.Error())
	case errors.Is(err, legal.ErrUpstream):
		writeProblem(w, r, http.StatusBadGateway, "upstream", err.Error())
	default:
		s.log.Error("legal", "id", requestID(r.Context()), "err", err)
		internalError(w, r)
	}
}

func pathID(w http.ResponseWriter, r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		badRequest(w, r, "Identifikator noto'g'ri", FieldError{"id", "musbat butun son"})
		return 0, false
	}
	return id, true
}

// --- topshiriq oluvchilar ---

// listAssignments foydalanuvchiga tegishli barcha topshiriqlar.
func (s *Server) listAssignments(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	s.sendJSON(w, r, "", `
		SELECT json_agg(json_build_object(`+taskJSON+`, 'own', u.own,
			'document', json_build_object(`+documentJSON+`, 'sent_at', d.decided_at),
			'acked_at', rc.acked_at) ORDER BY u.own DESC, t.deadline NULLS LAST, d.adopted DESC, t.id)
		FROM legal.user_task u JOIN legal.task t ON t.id = u.task
		JOIN legal.document d ON d.id = t.document
		JOIN legal.paragraph p ON p.document = t.document AND p.idx = t.paragraph
		LEFT JOIN legal.receipt rc ON rc.document = d.id AND rc.user_id = u.user_id AND rc.revision = d.revision
		WHERE u.user_id = $1`, principal(r.Context()).UserID)
}

// positionsJSON hujjat yo'nalishlari bo'yicha hududning rasmiy natijadagi o'rni.
const positionsJSON = `(
	SELECT coalesce(json_agg(json_build_object('direction', q.direction, 'region', q.region, 'year', q.year,
		'score', q.score, 'rank', q.rank, 'of', q.total) ORDER BY q.region, dr.sort), '[]')
	FROM (
		SELECT ds.direction, ds.region, ds.year, ds.score, rank() OVER w AS rank, count(*) OVER (PARTITION BY ds.direction) AS total
		FROM calc.direction_score ds
		WHERE ds.score IS NOT NULL AND ds.run_id = (SELECT max(r.id) FROM calc.run r JOIN ref.methodology_version m ON m.version = r.methodology
				WHERE r.status = 'published' AND m.is_current)
		  AND ds.year = (SELECT max(year) FROM calc.direction_score x WHERE x.run_id = ds.run_id)
		WINDOW w AS (PARTITION BY ds.direction ORDER BY ds.score DESC)
	) q JOIN ref.direction dr ON dr.code = q.direction
	WHERE q.direction IN (SELECT direction FROM legal.task WHERE document = d.id AND active)
	  AND q.region = ANY (%REGIONS%))`

// getAssignment hujjat va undagi foydalanuvchiga tegishli topshiriqlar.
func (s *Server) getAssignment(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	p := principal(r.Context())
	w.Header().Set("Cache-Control", "no-store")
	s.sendJSON(w, r, "Hujjat topilmadi", `
		SELECT json_build_object(`+documentJSON+`, 'sent_at', d.decided_at,
			'opened_at', rc.opened_at, 'acked_at', rc.acked_at, 'signed', rc.signature_id IS NOT NULL,
			'total_tasks', (SELECT count(*) FROM legal.task t WHERE t.document = d.id AND t.active),
			'positions', `+positions(`SELECT region FROM iam.app_user WHERE id = $2 AND region IS NOT NULL
				UNION SELECT e.region FROM iam.app_user u JOIN iam.org o ON o.id = u.org_id
				JOIN legal.executor e ON e.code = o.executor WHERE u.id = $2 AND e.region IS NOT NULL`)+`,
			'tasks', (SELECT json_agg(json_build_object(`+taskJSON+`, 'own', u.own) ORDER BY t.id)
				FROM legal.user_task u JOIN legal.task t ON t.id = u.task
				JOIN legal.paragraph p ON p.document = t.document AND p.idx = t.paragraph
				WHERE u.user_id = $2 AND u.document = d.id))
		FROM legal.document d LEFT JOIN legal.receipt rc ON rc.document = d.id AND rc.user_id = $2 AND rc.revision = d.revision
		WHERE d.id = $1 AND EXISTS (SELECT 1 FROM legal.user_task u WHERE u.document = d.id AND u.user_id = $2)`, id, p.UserID)
}

func positions(regions string) string {
	const mark = "%REGIONS%"
	i := len(positionsJSON) - len(mark) - 2
	return positionsJSON[:i] + "ARRAY(" + regions + ")" + positionsJSON[i+len(mark):]
}

func (s *Server) openAssignment(w http.ResponseWriter, r *http.Request) {
	if id, ok := pathID(w, r); ok {
		s.legalError(w, r, s.legal.Open(r.Context(), id, principal(r.Context()).UserID))
	}
}

// ackAssignment «tanishdim» belgisini qo'yadi. Hududiy nazoratchi uni elektron imzo bilan tasdiqlaydi.
func (s *Server) ackAssignment(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var req struct {
		Password string `json:"password"`
	}
	if r.ContentLength != 0 && !decodeJSON(w, r, &req) {
		return
	}
	p := principal(r.Context())
	if p.Via != "session" {
		writeProblem(w, r, http.StatusForbidden, "forbidden", "«Tanishdim» belgisi faqat interaktiv sessiyada qo'yiladi")
		return
	}
	signed := p.Role == auth.Regional
	if signed && !s.confirmSignature(w, r, req.Password) {
		return
	}
	s.legalError(w, r, s.legal.Ack(r.Context(), id, signed, s.legalActor(r)))
}

func (s *Server) listNotices(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	s.sendJSON(w, r, "", `
		WITH mine AS (
			SELECT n.*, d.number, d.title, t.clause, t.deadline FROM legal.notice n
			JOIN legal.document d ON d.id = n.document AND d.status = 'sent' AND d.revision = n.revision
			LEFT JOIN legal.task t ON t.id = n.task
			WHERE n.user_id = $1)
		SELECT json_build_object('unread', (SELECT count(*) FROM mine WHERE read_at IS NULL),
			'items', (SELECT coalesce(json_agg(json_build_object('id', id, 'kind', kind, 'document', document, 'number', number,
				'title', title, 'clause', clause, 'deadline', deadline, 'created_at', created_at, 'read', read_at IS NOT NULL)
				ORDER BY read_at IS NOT NULL, created_at DESC, id DESC), '[]')
				FROM (SELECT * FROM mine ORDER BY read_at IS NOT NULL, created_at DESC, id DESC LIMIT 50) l))`,
		principal(r.Context()).UserID)
}

// readNotices xabarnomalarni o'qilgan deb belgilaydi (ids bo'sh — hammasi).
func (s *Server) readNotices(w http.ResponseWriter, r *http.Request) {
	var req struct {
		IDs []int64 `json:"ids"`
	}
	if r.ContentLength != 0 && !decodeJSON(w, r, &req) {
		return
	}
	_, err := s.db.Exec(r.Context(), `UPDATE legal.notice SET read_at = now()
		WHERE user_id = $1 AND read_at IS NULL AND (cardinality($2::bigint[]) = 0 OR id = ANY ($2))`,
		principal(r.Context()).UserID, append([]int64{}, req.IDs...))
	s.legalError(w, r, err)
}

// --- operator ---

var documentStatuses = []string{"no_text", "new", "sent", "irrelevant"}

func (s *Server) listDocuments(w http.ResponseWriter, r *http.Request) {
	status := r.URL.Query().Get("status")
	if status != "" && !slices.Contains(documentStatuses, status) {
		badRequest(w, r, "So'rov parametrlari noto'g'ri", FieldError{"status", "no_text | new | sent | irrelevant"})
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	s.sendJSON(w, r, "", `
		SELECT json_agg(json_build_object(`+documentJSON+`, 'status', d.status, 'note', d.note, 'decided_at', d.decided_at,
			'tasks', (SELECT count(*) FROM legal.task t WHERE t.document = d.id AND t.active),
			'directions', (SELECT coalesce(json_agg(x.direction ORDER BY x.n DESC, x.direction), '[]') FROM (SELECT direction, count(*) AS n
				FROM legal.task WHERE document = d.id AND active AND direction IS NOT NULL GROUP BY 1) x),
			'recipients', coalesce(c.recipients, 0), 'acked', coalesce(c.acked, 0))
			ORDER BY d.adopted DESC, d.id DESC)
		FROM legal.document d LEFT JOIN (
			SELECT m.document, count(*) AS recipients, count(rc.acked_at) AS acked
			FROM (SELECT DISTINCT user_id, document FROM legal.user_task) m
			JOIN legal.document x ON x.id = m.document
			LEFT JOIN legal.receipt rc ON rc.document = m.document AND rc.user_id = m.user_id AND rc.revision = x.revision
			GROUP BY m.document) c ON c.document = d.id
		WHERE $1 = '' OR d.status::text = $1`, status)
}

// getDocument operator ko'rinishi: barcha topshiriqlar (o'chirilganlari ham) va tanishish nazorati.
func (s *Server) getDocument(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	s.sendJSON(w, r, "Hujjat topilmadi", `
		SELECT json_build_object(`+documentJSON+`, 'status', d.status, 'note', d.note, 'checked_at', d.checked_at,
			'sent_at', CASE WHEN d.status = 'sent' THEN d.decided_at END,
			'decider', (SELECT full_name FROM iam.app_user WHERE id = d.decided_by),
			'total_tasks', (SELECT count(*) FROM legal.task t WHERE t.document = d.id AND t.active),
			'positions', `+positions(`SELECT DISTINCT tr.region FROM legal.task_region tr JOIN legal.task t ON t.id = tr.task
				WHERE t.document = d.id AND t.active
				  AND (SELECT count(DISTINCT tr.region) FROM legal.task_region tr JOIN legal.task t ON t.id = tr.task
				       WHERE t.document = d.id AND t.active) <= 2`)+`,
			'tasks', (SELECT coalesce(json_agg(json_build_object(`+taskJSON+`, 'active', t.active,
					'edited', t.edited_at IS NOT NULL) ORDER BY t.id), '[]')
				FROM legal.task t JOIN legal.paragraph p ON p.document = t.document AND p.idx = t.paragraph
				WHERE t.document = d.id),
			'control', (SELECT coalesce(json_agg(json_build_object('user', u.full_name, 'role', u.role, 'org', o.name_uz,
					'region', u.region, 'tasks', m.tasks, 'own', m.own, 'opened_at', rc.opened_at, 'acked_at', rc.acked_at,
					'signed', rc.signature_id IS NOT NULL) ORDER BY rc.acked_at IS NOT NULL, rc.opened_at IS NOT NULL, u.full_name), '[]')
				FROM (SELECT user_id, count(*) AS tasks, count(*) FILTER (WHERE own) AS own FROM legal.user_task
				      WHERE document = d.id GROUP BY user_id) m
				JOIN iam.app_user u ON u.id = m.user_id LEFT JOIN iam.org o ON o.id = u.org_id
				LEFT JOIN legal.receipt rc ON rc.document = d.id AND rc.user_id = u.id AND rc.revision = d.revision))
		FROM legal.document d WHERE d.id = $1`, id)
}

func (s *Server) addDocument(w http.ResponseWriter, r *http.Request) {
	var req struct {
		URL string `json:"url"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	id, outcome, err := s.legal.Add(r.Context(), req.URL, s.legalActor(r))
	if err != nil {
		s.legalError(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"id": id, "outcome": outcome})
}

func (s *Server) sendDocument(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	n, err := s.legal.Send(r.Context(), id, s.legalActor(r))
	if err != nil {
		s.legalError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]int{"recipients": n})
}

func (s *Server) dismissDocument(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var req struct {
		Reason string `json:"reason"`
	}
	if decodeJSON(w, r, &req) {
		s.legalError(w, r, s.legal.Dismiss(r.Context(), id, req.Reason, s.legalActor(r)))
	}
}

func (s *Server) reopenDocument(w http.ResponseWriter, r *http.Request) {
	if id, ok := pathID(w, r); ok {
		s.legalError(w, r, s.legal.Reopen(r.Context(), id, s.legalActor(r)))
	}
}

func (s *Server) editTask(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var req legal.TaskEdit
	if decodeJSON(w, r, &req) {
		s.legalError(w, r, s.legal.EditTask(r.Context(), id, req, s.legalActor(r)))
	}
}

func (s *Server) documentSyncState(w http.ResponseWriter, _ *http.Request) {
	running, last := s.legal.State()
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, map[string]any{"running": running, "last": last})
}

func (s *Server) startDocumentSync(w http.ResponseWriter, r *http.Request) {
	if running, _ := s.legal.State(); running {
		s.legalError(w, r, legal.ErrBusy)
		return
	}
	actor := s.legalActor(r)
	go func() {
		if _, err := s.legal.Sync(s.background, actor); err != nil {
			s.log.Warn("lex.uz tekshiruvi", "err", err)
		}
	}()
	w.Header().Set("Location", "/api/v1/documents/sync")
	writeJSON(w, http.StatusAccepted, map[string]string{"status": "started", "href": "/api/v1/documents/sync"})
}

// --- ochiq qism ---

func (s *Server) listExecutors(w http.ResponseWriter, r *http.Request) {
	s.sendJSON(w, r, "", `
		SELECT json_agg(json_build_object('code', code, 'kind', kind, 'region', region,
			'name', json_build_object('uz', name_uz, 'ru', name_ru, 'en', name_en)) ORDER BY sort)
		FROM legal.executor`)
}

// regionDocuments hududning huquqiy konteksti: operator tekshirgan hujjatlar. Avval aynan shu hudud
// nomi keltirilgan hujjatlar, keyin barcha hududlarga tegishlilari.
func (s *Server) regionDocuments(w http.ResponseWriter, r *http.Request) {
	soato, err := strconv.Atoi(r.PathValue("soato"))
	if err != nil {
		badRequest(w, r, "Hudud kodi noto'g'ri", FieldError{"soato", "butun son"})
		return
	}
	s.sendJSON(w, r, "", `
		SELECT json_agg(json_build_object(`+documentJSON+`, 'tasks', x.tasks, 'all_regions', NOT x.named, 'directions', x.directions,
			'next_deadline', x.next) ORDER BY x.named DESC, d.adopted DESC, d.id DESC)
		FROM (
			SELECT t.document, count(*) AS tasks, bool_or(m.region IS NOT NULL) AS named,
				coalesce(json_agg(DISTINCT t.direction) FILTER (WHERE t.direction IS NOT NULL), '[]') AS directions,
				min(t.deadline) FILTER (WHERE t.deadline >= current_date) AS next
			FROM legal.task t LEFT JOIN legal.task_region m ON m.task = t.id AND m.region = $1
			WHERE t.active AND (t.all_regions OR m.region IS NOT NULL) GROUP BY t.document) x
		JOIN legal.document d ON d.id = x.document AND d.status = 'sent'`, soato)
}
