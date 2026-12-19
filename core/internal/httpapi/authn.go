package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net"
	"net/http"
	"slices"
	"strings"

	"github.com/Muhammadalixon-Qodirov/index/core/internal/auth"
)

const sessionCookie = "index_session"

const principalKey ctxKey = iota + 100

func principal(ctx context.Context) *auth.Principal {
	p, _ := ctx.Value(principalKey).(*auth.Principal)
	return p
}

// authenticate so'rovdagi hisob ma'lumotlarini tekshiradi. Hisob ma'lumoti berilgan, lekin
// yaroqsiz bo'lsa — 401 (anonim sifatida jim davom ettirilmaydi).
func (s *Server) authenticate(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if s.auth == nil {
			next.ServeHTTP(w, r)
			return
		}
		var (
			p   *auth.Principal
			err error
		)
		token, fromCookie := sessionToken(r)
		switch {
		case r.Header.Get("X-API-Key") != "":
			p, err = s.auth.AuthenticateAPIKey(r.Context(), r.Header.Get("X-API-Key"))
		case token != "":
			p, err = s.auth.Authenticate(r.Context(), token)
			if err != nil && fromCookie && errors.Is(err, auth.ErrUnauthenticated) {
				// Muddati o'tgan cookie — tozalaymiz va anonim sifatida davom etamiz.
				s.clearSessionCookie(w)
				p, err = nil, nil
			}
		}
		if err != nil {
			if errors.Is(err, auth.ErrUnauthenticated) {
				writeProblem(w, r, http.StatusUnauthorized, "unauthenticated", "Sessiya yoki API kalit yaroqsiz")
				return
			}
			s.log.Error("authenticate", "id", requestID(r.Context()), "err", err)
			internalError(w, r)
			return
		}
		// Cookie orqali kelgan o'zgartiruvchi so'rovlar CSRF dan himoyalanadi: faqat JSON tana
		// va ruxsat etilgan Origin (oddiy HTML forma JSON yubora olmaydi).
		if p != nil && fromCookie && !safeMethod(r.Method) {
			if origin := r.Header.Get("Origin"); origin != "" && !slices.Contains(s.origins, origin) && !sameOrigin(r, origin) {
				writeProblem(w, r, http.StatusForbidden, "csrf", "So'rov manbasi ruxsat etilmagan")
				return
			}
			if r.ContentLength != 0 && !isJSON(r) {
				writeProblem(w, r, http.StatusUnsupportedMediaType, "unsupported-media-type", "Content-Type: application/json kutilgan")
				return
			}
		}
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), principalKey, p)))
	})
}

func sessionToken(r *http.Request) (string, bool) {
	if h := r.Header.Get("Authorization"); h != "" {
		if t, ok := strings.CutPrefix(h, "Bearer "); ok {
			return strings.TrimSpace(t), false
		}
	}
	if c, err := r.Cookie(sessionCookie); err == nil && c.Value != "" {
		return c.Value, true
	}
	return "", false
}

func safeMethod(m string) bool {
	return m == http.MethodGet || m == http.MethodHead || m == http.MethodOptions
}

func sameOrigin(r *http.Request, origin string) bool {
	return strings.TrimPrefix(strings.TrimPrefix(origin, "https://"), "http://") == r.Host
}

func isJSON(r *http.Request) bool {
	mt, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	return err == nil && mt == "application/json"
}

func (s *Server) setSessionCookie(w http.ResponseWriter, token string) {
	http.SetCookie(w, &http.Cookie{
		Name: sessionCookie, Value: token, Path: "/", HttpOnly: true, Secure: s.cookieSecure,
		SameSite: http.SameSiteLaxMode, MaxAge: int(s.sessionTTL.Seconds()),
	})
}

func (s *Server) clearSessionCookie(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{Name: sessionCookie, Value: "", Path: "/", HttpOnly: true,
		Secure: s.cookieSecure, SameSite: http.SameSiteLaxMode, MaxAge: -1})
}

// requireAuth — faqat autentifikatsiyadan o'tgan foydalanuvchi.
func requireAuth(h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if principal(r.Context()) == nil {
			writeProblem(w, r, http.StatusUnauthorized, "unauthenticated", "Tizimga kiring")
			return
		}
		h(w, r)
	}
}

// requirePerm — rol ruxsati. Server tomonida har bir himoyalangan amal shu orqali o'tadi.
func requirePerm(perm auth.Permission, h http.HandlerFunc) http.HandlerFunc {
	return requireAuth(func(w http.ResponseWriter, r *http.Request) {
		if !principal(r.Context()).Can(perm) {
			writeProblem(w, r, http.StatusForbidden, "forbidden", "Bu amal uchun ruxsatingiz yo'q")
			return
		}
		h(w, r)
	})
}

// clientIP mijoz manzili. X-Forwarded-For faqat ishonchli proksi rejimida hisobga
// olinadi va undan oxirgi qiymat olinadi: oldingilarini mijozning o'zi yozib yuborishi mumkin.
func (s *Server) clientIP(r *http.Request) string {
	if s.trustProxy {
		if xff := r.Header.Values("X-Forwarded-For"); len(xff) > 0 {
			last := xff[len(xff)-1]
			last = last[strings.LastIndexByte(last, ',')+1:]
			if ip := net.ParseIP(strings.TrimSpace(last)); ip != nil {
				return ip.String()
			}
		}
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

// decodeJSON so'rov tanasini o'qiydi: 1 MiB chegara, noma'lum maydonlar taqiqlangan.
func decodeJSON(w http.ResponseWriter, r *http.Request, v any) bool {
	if !isJSON(r) {
		writeProblem(w, r, http.StatusUnsupportedMediaType, "unsupported-media-type", "Content-Type: application/json kutilgan")
		return false
	}
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20))
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		badRequest(w, r, "So'rov tanasi noto'g'ri JSON: "+err.Error())
		return false
	}
	if dec.Decode(&struct{}{}) != io.EOF {
		badRequest(w, r, "So'rov tanasida bitta JSON obyekt bo'lishi kerak")
		return false
	}
	return true
}
