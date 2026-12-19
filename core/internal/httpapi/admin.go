package httpapi

import (
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/Muhammadalixon-Qodirov/index/core/internal/audit"
	"github.com/Muhammadalixon-Qodirov/index/core/internal/auth"
)

// nowFunc testlarda vaqtni almashtirish uchun.
var nowFunc = time.Now

func (s *Server) listUsers(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	s.sendJSON(w, r, "", `
		SELECT json_agg(json_build_object(
			'id', u.id, 'login', u.login, 'full_name', u.full_name, 'email', u.email, 'role', u.role,
			'region', u.region, 'org_id', u.org_id, 'active', u.active,
			'locked', u.locked_until IS NOT NULL AND u.locked_until > now(), 'locked_until', u.locked_until,
			'last_login_at', u.last_login_at, 'created_at', u.created_at) ORDER BY u.id)
		FROM iam.app_user u`)
}

func (s *Server) createUser(w http.ResponseWriter, r *http.Request) {
	var req auth.NewUser
	if !decodeJSON(w, r, &req) {
		return
	}
	id, err := s.auth.CreateUser(r.Context(), req, principal(r.Context()), s.clientIP(r))
	switch {
	case errors.Is(err, auth.ErrLoginTaken):
		writeProblem(w, r, http.StatusConflict, "conflict", err.Error(), FieldError{"login", "band"})
	case errors.Is(err, auth.ErrWeakPassword):
		writeProblem(w, r, http.StatusUnprocessableEntity, "weak-password", err.Error(), FieldError{"password", err.Error()})
	case err != nil:
		writeProblem(w, r, http.StatusUnprocessableEntity, "invalid-user", err.Error())
	default:
		w.Header().Set("Location", "/api/v1/admin/users/"+strconv.FormatInt(id, 10))
		writeJSON(w, http.StatusCreated, map[string]any{"id": id})
	}
}

// updateUser rol, faollik, hudud va blokdan chiqarishni o'zgartiradi. Administrator
// o'zini o'zi faolsizlantira yoki o'z rolini o'zgartira olmaydi.
func (s *Server) updateUser(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		badRequest(w, r, "Foydalanuvchi identifikatori noto'g'ri")
		return
	}
	var req struct {
		Role   *auth.Role `json:"role"`
		Active *bool      `json:"active"`
		Region *int       `json:"region"`
		OrgID  *int64     `json:"org_id"`
		Unlock bool       `json:"unlock"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	me := principal(r.Context())
	if id == me.UserID && (req.Role != nil || (req.Active != nil && !*req.Active)) {
		writeProblem(w, r, http.StatusConflict, "self-modification", "O'z rolingizni o'zgartira yoki hisobingizni o'chira olmaysiz")
		return
	}
	if req.Role != nil && !req.Role.Valid() {
		badRequest(w, r, "Noma'lum rol", FieldError{"role", fmt.Sprint(auth.Roles)})
		return
	}
	changes := map[string]any{}
	err = pgx.BeginFunc(r.Context(), s.db, func(tx pgx.Tx) error {
		var role *string
		if req.Role != nil {
			v := string(*req.Role)
			role, changes["role"] = &v, v
		}
		if req.Active != nil {
			changes["active"] = *req.Active
		}
		if req.Region != nil {
			changes["region"] = *req.Region
		}
		if req.OrgID != nil {
			changes["org_id"] = *req.OrgID
		}
		if req.Unlock {
			changes["unlock"] = true
		}
		tag, err := tx.Exec(r.Context(), `
			UPDATE iam.app_user SET
				role   = coalesce($2::iam.role, role),
				active = coalesce($3, active),
				region = coalesce($4, region),
				org_id = coalesce($6, org_id),
				locked_until    = CASE WHEN $5 THEN NULL ELSE locked_until END,
				failed_attempts = CASE WHEN $5 THEN 0 ELSE failed_attempts END
			WHERE id = $1`, id, role, req.Active, req.Region, req.Unlock, req.OrgID)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return pgx.ErrNoRows
		}
		// Faolsizlantirilgan yoki roli o'zgargan foydalanuvchining sessiyalari yopiladi.
		if req.Role != nil || (req.Active != nil && !*req.Active) {
			if _, err := tx.Exec(r.Context(), `UPDATE iam.session SET revoked_at = now()
				WHERE user_id = $1 AND revoked_at IS NULL`, id); err != nil {
				return err
			}
		}
		return audit.Record(r.Context(), tx, audit.Event{ActorID: &me.UserID, ActorRole: string(me.Role),
			Action: "user.update", ObjectType: "user", ObjectID: strconv.FormatInt(id, 10), IP: s.clientIP(r),
			Details: changes})
	})
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		notFound(w, r, "Foydalanuvchi topilmadi")
	case err != nil:
		writeProblem(w, r, http.StatusUnprocessableEntity, "invalid-user", "O'zgarishni saqlab bo'lmadi: "+err.Error())
	default:
		w.WriteHeader(http.StatusNoContent)
	}
}

func (s *Server) listOrgs(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	s.sendJSON(w, r, "", `
		SELECT json_agg(json_build_object(
			'id', o.id, 'name', o.name_uz, 'kind', o.kind, 'region', o.region, 'executor', o.executor,
			'users', (SELECT count(*) FROM iam.app_user u WHERE u.org_id = o.id)) ORDER BY o.name_uz)
		FROM iam.org o`)
}

func (s *Server) createOrg(w http.ResponseWriter, r *http.Request) {
	var req auth.NewOrg
	if !decodeJSON(w, r, &req) {
		return
	}
	id, err := s.auth.CreateOrg(r.Context(), req, principal(r.Context()), s.clientIP(r))
	switch {
	case errors.Is(err, auth.ErrOrgTaken):
		writeProblem(w, r, http.StatusConflict, "conflict", err.Error(), FieldError{"name", "band"})
	case errors.Is(err, auth.ErrInvalidOrg):
		writeProblem(w, r, http.StatusUnprocessableEntity, "invalid-org", err.Error())
	case err != nil:
		internalError(w, r)
	default:
		writeJSON(w, http.StatusCreated, map[string]any{"id": id})
	}
}

func (s *Server) listAudit(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	var fields []FieldError
	before := intParam(q.Get("before"), "before", &fields)
	limit := 50
	if v := q.Get("limit"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 || n > 500 {
			fields = append(fields, FieldError{"limit", "1–500"})
		}
		limit = n
	}
	if len(fields) > 0 {
		badRequest(w, r, "So'rov parametrlari noto'g'ri", fields...)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	s.sendJSON(w, r, "", `
		SELECT json_agg(json_build_object(
			'id', e.id, 'at', e.at, 'actor', CASE WHEN e.actor_id IS NULL THEN NULL ELSE
				json_build_object('id', e.actor_id, 'login', u.login, 'role', e.actor_role) END,
			'action', e.action, 'object_type', e.object_type, 'object_id', e.object_id,
			'ip', host(e.ip), 'details', e.details, 'hash', encode(e.hash, 'hex')) ORDER BY e.id DESC)
		FROM (SELECT * FROM audit.event
		      WHERE ($1::bigint IS NULL OR id < $1) AND ($2 = '' OR action LIKE $2 || '%')
		      ORDER BY id DESC LIMIT $3) e
		LEFT JOIN iam.app_user u ON u.id = e.actor_id`, before, q.Get("action"), limit)
}

func (s *Server) verifyAudit(w http.ResponseWriter, r *http.Request) {
	res, err := audit.Verify(r.Context(), s.db)
	if err != nil {
		internalError(w, r)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, res)
}
