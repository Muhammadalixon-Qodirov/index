package httpapi

import (
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/Muhammadalixon-Qodirov/index/core/internal/auth"
)

type meResponse struct {
	*auth.Principal
	Permissions []auth.Permission `json:"permissions"`
}

func newMe(p *auth.Principal) meResponse {
	return meResponse{Principal: p, Permissions: p.Role.Permissions()}
}

func (s *Server) login(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Login    string `json:"login"`
		Password string `json:"password"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	if strings.TrimSpace(req.Login) == "" || req.Password == "" {
		badRequest(w, r, "Login va parol majburiy")
		return
	}
	token, p, err := s.auth.Login(r.Context(), req.Login, req.Password, s.clientIP(r), r.UserAgent())
	var locked *auth.LockedError
	switch {
	case errors.As(err, &locked):
		w.Header().Set("Retry-After", strconv.Itoa(int(locked.Until.Sub(nowFunc()).Seconds())+1))
		writeProblem(w, r, http.StatusLocked, "account-locked",
			"Ketma-ket "+strconv.Itoa(auth.MaxFailedAttempts)+" marta noto'g'ri parol kiritildi. "+locked.Error())
		return
	case errors.Is(err, auth.ErrInvalidCredentials), errors.Is(err, auth.ErrInactive):
		// Hisob faol emasligi ham umumiy xabar bilan qaytadi — loginlarni sanab chiqishga yo'l qo'ymaslik uchun.
		writeProblem(w, r, http.StatusUnauthorized, "invalid-credentials", auth.ErrInvalidCredentials.Error())
		return
	case err != nil:
		s.log.Error("login", "id", requestID(r.Context()), "err", err)
		internalError(w, r)
		return
	}
	s.setSessionCookie(w, token)
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, map[string]any{"user": newMe(p), "token": token})
}

func (s *Server) logout(w http.ResponseWriter, r *http.Request) {
	if token, _ := sessionToken(r); token != "" {
		if err := s.auth.Logout(r.Context(), token, s.clientIP(r)); err != nil {
			s.log.Error("logout", "err", err)
		}
	}
	s.clearSessionCookie(w)
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) me(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, newMe(principal(r.Context())))
}

func (s *Server) changePassword(w http.ResponseWriter, r *http.Request) {
	p := principal(r.Context())
	if p.Via != "session" {
		writeProblem(w, r, http.StatusForbidden, "forbidden", "Parolni faqat sessiya orqali almashtirish mumkin")
		return
	}
	var req struct {
		Current string `json:"current_password"`
		New     string `json:"new_password"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	token, _ := sessionToken(r)
	err := s.auth.ChangePassword(r.Context(), p, req.Current, req.New, token, s.clientIP(r))
	switch {
	case errors.Is(err, auth.ErrInvalidCredentials):
		writeProblem(w, r, http.StatusUnprocessableEntity, "invalid-credentials", "Joriy parol noto'g'ri",
			FieldError{"current_password", "noto'g'ri"})
	case errors.Is(err, auth.ErrWeakPassword):
		writeProblem(w, r, http.StatusUnprocessableEntity, "weak-password", err.Error(), FieldError{"new_password", err.Error()})
	case err != nil:
		internalError(w, r)
	default:
		w.WriteHeader(http.StatusNoContent)
	}
}

func (s *Server) listAPIKeys(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	s.sendJSON(w, r, "", `
		SELECT json_agg(json_build_object('id', id, 'name', name, 'prefix', 'ixk_' || prefix,
			'hourly_limit', hourly_limit, 'created_at', created_at, 'last_used', last_used, 'revoked_at', revoked_at)
			ORDER BY id DESC)
		FROM iam.api_key WHERE user_id = $1`, principal(r.Context()).UserID)
}

func (s *Server) createAPIKey(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name string `json:"name"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	id, key, err := s.auth.CreateAPIKey(r.Context(), principal(r.Context()), req.Name, s.clientIP(r))
	if err != nil {
		badRequest(w, r, err.Error(), FieldError{"name", err.Error()})
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusCreated, map[string]any{
		"id": id, "name": strings.TrimSpace(req.Name), "key": key,
		"note": "Kalit faqat hozir ko'rsatiladi — uni xavfsiz joyda saqlang",
	})
}

func (s *Server) revokeAPIKey(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		badRequest(w, r, "Kalit identifikatori noto'g'ri")
		return
	}
	ok, err := s.auth.RevokeAPIKey(r.Context(), principal(r.Context()), id, s.clientIP(r))
	switch {
	case err != nil:
		internalError(w, r)
	case !ok:
		notFound(w, r, "Kalit topilmadi")
	default:
		w.WriteHeader(http.StatusNoContent)
	}
}
