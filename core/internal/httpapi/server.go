// Package httpapi INDEX ning REST API (/api/v1) qatlamini amalga oshiradi.
package httpapi

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"log/slog"
	"net/http"
	"runtime/debug"
	"slices"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Muhammadalixon-Qodirov/index/core/internal/ask"
	"github.com/Muhammadalixon-Qodirov/index/core/internal/auth"
	"github.com/Muhammadalixon-Qodirov/index/core/internal/calc"
	"github.com/Muhammadalixon-Qodirov/index/core/internal/ingest"
	"github.com/Muhammadalixon-Qodirov/index/core/internal/legal"
	"github.com/Muhammadalixon-Qodirov/index/core/internal/sign"
)

type Server struct {
	db           *pgxpool.Pool
	log          *slog.Logger
	origins      []string
	version      string
	auth         *auth.Service
	signer       sign.Signer
	runner       *calc.Runner
	ingest       *ingest.Service
	legal        *legal.Service
	ask          *ask.Service
	limiter      *limiter
	anonLimit    int
	cookieSecure bool
	trustProxy   bool
	sessionTTL   time.Duration
	// background — fon vazifalari (hisob sikli) konteksti: so'rov tugashi bilan bekor bo'lmaydi,
	// server to'xtaganda bekor qilinadi.
	background context.Context
}

type Options struct {
	DB             *pgxpool.Pool
	Logger         *slog.Logger
	AllowedOrigins []string
	Version        string

	Auth   *auth.Service
	Signer sign.Signer
	Runner *calc.Runner
	Ingest *ingest.Service
	Legal  *legal.Service
	Ask    *ask.Service // nil bo'lsa til modelisiz ishlaydi

	// AnonymousHourlyLimit 0 bo'lsa so'rovlar chegarasi o'chiriladi.
	AnonymousHourlyLimit int
	CookieSecure         bool
	TrustProxy           bool
	SessionTTL           time.Duration
	Background           context.Context
}

func New(o Options) *Server {
	s := &Server{
		db: o.DB, log: o.Logger, origins: o.AllowedOrigins, version: o.Version,
		auth: o.Auth, signer: o.Signer, runner: o.Runner, ingest: o.Ingest, legal: o.Legal, ask: o.Ask,
		anonLimit: o.AnonymousHourlyLimit, cookieSecure: o.CookieSecure, trustProxy: o.TrustProxy,
		sessionTTL: o.SessionTTL, background: o.Background,
	}
	if s.anonLimit > 0 {
		s.limiter = newLimiter()
	}
	if s.ask == nil {
		s.ask = ask.NewService(o.DB, o.Logger, nil)
	}
	if s.sessionTTL == 0 {
		s.sessionTTL = 12 * time.Hour
	}
	if s.background == nil {
		s.background = context.Background()
	}
	return s
}

// Handler barcha marshrutlarni middleware zanjiri bilan qaytaradi.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	handle := mux.HandleFunc

	handle("GET /healthz", s.healthz)
	handle("GET /readyz", s.readyz)

	// Reyestrlar (ochiq).
	handle("GET /api/v1/meta", s.meta)
	handle("GET /api/v1/regions", s.listRegions)
	handle("GET /api/v1/regions/{soato}", s.getRegion)
	handle("GET /api/v1/directions", s.listDirections)
	handle("GET /api/v1/indicators", s.listIndicators)
	handle("GET /api/v1/indicators/{code}", s.getIndicator)
	handle("GET /api/v1/indicators/{code}/observations", s.indicatorObservations)
	handle("GET /api/v1/methodology/versions", s.listMethodology)
	handle("GET /api/v1/sources", s.listSources)
	handle("GET /api/v1/geo/regions", s.regionsGeoJSON)

	handle("GET /api/v1/headline", s.headlineIndicators)

	// Natijalar (ochiq qismda — faqat rasmiy e'lon qilingan sikl).
	handle("GET /api/v1/results/overview", s.resultsOverview)
	handle("GET /api/v1/results/hithi", s.resultsHITHI)
	handle("GET /api/v1/results/directions", s.resultsDirections)
	handle("GET /api/v1/results/regions/{soato}", s.resultsRegion)
	handle("GET /api/v1/results/iti", s.resultsITI)
	handle("GET /api/v1/results/convergence", s.resultsConvergence)
	handle("GET /api/v1/results/strategy", s.resultsStrategy)
	handle("GET /api/v1/results/indicators/{code}", s.resultsIndicator)
	handle("GET /api/v1/geo/hithi", s.geoHITHI)
	handle("GET /api/v1/export/{dataset}", s.export)

	// Tahlil (analytics moduli natijalari). Prognoz, xavf zonalari va ssenariy — yopiq qism.
	handle("GET /api/v1/analytics/sensitivity", s.sensitivity)
	handle("GET /api/v1/analytics/clusters", s.clusterProfiles)
	handle("GET /api/v1/analytics/forecast", requirePerm(auth.PermAnalyticsRead, s.forecast))
	handle("GET /api/v1/analytics/risk-zones", requirePerm(auth.PermAnalyticsRead, s.riskZones))
	handle("GET /api/v1/analytics/anomalies", requirePerm(auth.PermQualityRead, s.anomalies))
	handle("GET /api/v1/analytics/compass", requirePerm(auth.PermAnalyticsRead, s.compass))
	handle("POST /api/v1/scenario", requirePerm(auth.PermAnalyticsRead, s.scenario))

	// Tumanlar: qiymatlar ochiq, yetishmovchilik bahosi — yopiq qism.
	handle("GET /api/v1/districts", s.listDistricts)
	handle("GET /api/v1/districts/metrics", s.listDistrictMetrics)
	handle("GET /api/v1/districts/values", s.districtValues)
	handle("GET /api/v1/districts/compare", s.compareDistricts)
	handle("GET /api/v1/districts/gaps", requirePerm(auth.PermAnalyticsRead, s.districtGaps))
	handle("GET /api/v1/districts/{code}", s.getDistrict)
	handle("GET /api/v1/districts/{code}/gaps", requirePerm(auth.PermAnalyticsRead, s.districtProfile))

	// Hisob sikllari.
	handle("GET /api/v1/runs", s.listRuns)
	handle("GET /api/v1/runs/{id}", s.getRun)
	handle("GET /api/v1/runs/{id}/signature", s.runSignature)
	handle("POST /api/v1/runs", requirePerm(auth.PermRunsCreate, s.createRun))
	handle("POST /api/v1/runs/{id}/publish", requirePerm(auth.PermRunsPublish, s.publishRun))
	handle("POST /api/v1/runs/{id}/withdraw", requirePerm(auth.PermRunsPublish, s.withdrawRun))

	// Ma'lumot yig'ish va sifat nazorati.
	handle("GET /api/v1/goalposts", requirePerm(auth.PermGoalpostPropose, s.listGoalposts))
	handle("POST /api/v1/goalposts", requirePerm(auth.PermGoalpostPropose, s.proposeGoalpost))
	handle("POST /api/v1/goalposts/{id}/approve", requirePerm(auth.PermGoalpostApprove, s.approveGoalpost))
	handle("POST /api/v1/goalposts/{id}/reject", requirePerm(auth.PermGoalpostApprove, s.rejectGoalpost))

	handle("GET /api/v1/quality/rules", s.listRules)
	handle("GET /api/v1/quality/summary", requirePerm(auth.PermQualityRead, s.qualitySummary))
	handle("GET /api/v1/quality/issues", requirePerm(auth.PermQualityRead, s.listIssues))
	handle("POST /api/v1/quality/issues/{id}/resolve", requirePerm(auth.PermDataEnter, s.resolveIssue))
	handle("POST /api/v1/quality/scan", requirePerm(auth.PermDataEnter, s.scanQuality))
	handle("GET /api/v1/ingest", requirePerm(auth.PermQualityRead, s.listIngests))
	handle("GET /api/v1/ingest/manual/{indicator}/{year}", requirePerm(auth.PermDataEnter, s.manualForm))
	handle("POST /api/v1/ingest/manual", requirePerm(auth.PermDataEnter, s.manualEntry))
	handle("GET /api/v1/ingest/siat", requirePerm(auth.PermQualityRead, s.syncState))
	handle("POST /api/v1/ingest/siat", requirePerm(auth.PermDataEnter, s.startSync))
	handle("GET /api/v1/ingest/siat/bindings", requirePerm(auth.PermQualityRead, s.listBindings))
	handle("PUT /api/v1/ingest/siat/bindings/{indicator}", requirePerm(auth.PermDataEnter, s.checkBinding))
	handle("POST /api/v1/ingest/siat/bindings/{indicator}/confirm", requirePerm(auth.PermDataEnter, s.confirmBinding))

	// Qaror va topshiriqlar. Hujjatlar ochiq manbadan, lekin topshiriqlar operator tekshirgandan keyin ko'rinadi.
	handle("GET /api/v1/executors", s.listExecutors)
	handle("GET /api/v1/regions/{soato}/documents", s.regionDocuments)
	handle("GET /api/v1/assignments", requirePerm(auth.PermAssignmentsAck, s.listAssignments))
	handle("GET /api/v1/assignments/{id}", requirePerm(auth.PermAssignmentsAck, s.getAssignment))
	handle("POST /api/v1/assignments/{id}/open", requirePerm(auth.PermAssignmentsAck, s.openAssignment))
	handle("POST /api/v1/assignments/{id}/ack", requirePerm(auth.PermAssignmentsAck, s.ackAssignment))
	handle("GET /api/v1/notices", requirePerm(auth.PermAssignmentsAck, s.listNotices))
	handle("POST /api/v1/notices/read", requirePerm(auth.PermAssignmentsAck, s.readNotices))
	handle("GET /api/v1/documents", requirePerm(auth.PermAssignmentsAdmin, s.listDocuments))
	handle("POST /api/v1/documents", requirePerm(auth.PermAssignmentsAdmin, s.addDocument))
	handle("GET /api/v1/documents/sync", requirePerm(auth.PermAssignmentsAdmin, s.documentSyncState))
	handle("POST /api/v1/documents/sync", requirePerm(auth.PermAssignmentsAdmin, s.startDocumentSync))
	handle("GET /api/v1/documents/{id}", requirePerm(auth.PermAssignmentsAdmin, s.getDocument))
	handle("POST /api/v1/documents/{id}/send", requirePerm(auth.PermAssignmentsAdmin, s.sendDocument))
	handle("POST /api/v1/documents/{id}/dismiss", requirePerm(auth.PermAssignmentsAdmin, s.dismissDocument))
	handle("POST /api/v1/documents/{id}/reopen", requirePerm(auth.PermAssignmentsAdmin, s.reopenDocument))
	handle("PATCH /api/v1/tasks/{id}", requirePerm(auth.PermAssignmentsAdmin, s.editTask))

	// Yordamchi (ochiq).
	handle("POST /api/v1/ask", s.askQuestion)

	// Autentifikatsiya va shaxsiy kabinet.
	handle("POST /api/v1/auth/login", s.login)
	handle("POST /api/v1/auth/logout", s.logout)
	handle("GET /api/v1/auth/me", requireAuth(s.me))
	handle("POST /api/v1/auth/password", requireAuth(s.changePassword))
	handle("GET /api/v1/me/api-keys", requirePerm(auth.PermAPIKeys, s.listAPIKeys))
	handle("POST /api/v1/me/api-keys", requirePerm(auth.PermAPIKeys, s.createAPIKey))
	handle("DELETE /api/v1/me/api-keys/{id}", requirePerm(auth.PermAPIKeys, s.revokeAPIKey))

	// Ma'muriy qism.
	handle("GET /api/v1/admin/users", requirePerm(auth.PermUsersManage, s.listUsers))
	handle("POST /api/v1/admin/users", requirePerm(auth.PermUsersManage, s.createUser))
	handle("PATCH /api/v1/admin/users/{id}", requirePerm(auth.PermUsersManage, s.updateUser))
	handle("GET /api/v1/admin/orgs", requirePerm(auth.PermUsersManage, s.listOrgs))
	handle("POST /api/v1/admin/orgs", requirePerm(auth.PermUsersManage, s.createOrg))
	handle("GET /api/v1/admin/audit", requirePerm(auth.PermAuditRead, s.listAudit))
	handle("GET /api/v1/admin/audit/verify", requirePerm(auth.PermAuditRead, s.verifyAudit))

	handle("/", func(w http.ResponseWriter, r *http.Request) {
		notFound(w, r, "Bunday manzil mavjud emas")
	})

	var h http.Handler = mux
	h = s.rateLimit(h)
	h = s.authenticate(h)
	h = s.cors(h)
	h = securityHeaders(h)
	h = s.recoverer(h)
	h = s.accessLog(h)
	h = withRequestID(h)
	return h
}

func (s *Server) healthz(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (s *Server) readyz(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
	defer cancel()
	if err := s.db.Ping(ctx); err != nil {
		writeProblem(w, r, http.StatusServiceUnavailable, "database-unavailable", "Ma'lumotlar bazasi javob bermayapti")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ready"})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(v)
}

// --- middleware ---

type ctxKey int

const requestIDKey ctxKey = iota

func requestID(ctx context.Context) string {
	id, _ := ctx.Value(requestIDKey).(string)
	return id
}

func withRequestID(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id := r.Header.Get("X-Request-ID")
		if id == "" || len(id) > 64 {
			var b [8]byte
			_, _ = rand.Read(b[:])
			id = hex.EncodeToString(b[:])
		}
		w.Header().Set("X-Request-ID", id)
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), requestIDKey, id)))
	})
}

type statusRecorder struct {
	http.ResponseWriter
	status int
	bytes  int
}

func (r *statusRecorder) WriteHeader(code int) {
	r.status = code
	r.ResponseWriter.WriteHeader(code)
}

func (r *statusRecorder) Write(b []byte) (int, error) {
	if r.status == 0 {
		r.status = http.StatusOK
	}
	n, err := r.ResponseWriter.Write(b)
	r.bytes += n
	return n, err
}

func (s *Server) accessLog(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		rec := &statusRecorder{ResponseWriter: w}
		next.ServeHTTP(rec, r)
		s.log.LogAttrs(r.Context(), slog.LevelInfo, "http",
			slog.String("id", requestID(r.Context())),
			slog.String("method", r.Method),
			slog.String("path", r.URL.Path),
			slog.Int("status", rec.status),
			slog.Int("bytes", rec.bytes),
			slog.Duration("took", time.Since(start)),
		)
	})
}

func (s *Server) recoverer(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if v := recover(); v != nil {
				if v == http.ErrAbortHandler {
					panic(v)
				}
				s.log.Error("panic", "id", requestID(r.Context()), "err", v, "stack", string(debug.Stack()))
				internalError(w, r)
			}
		}()
		next.ServeHTTP(w, r)
	})
}

func securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("X-Frame-Options", "DENY")
		h.Set("Referrer-Policy", "strict-origin-when-cross-origin")
		h.Set("Content-Security-Policy", "default-src 'none'; frame-ancestors 'none'")
		next.ServeHTTP(w, r)
	})
}

func (s *Server) cors(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		origin := r.Header.Get("Origin")
		if origin != "" && slices.Contains(s.origins, origin) {
			h := w.Header()
			h.Set("Access-Control-Allow-Origin", origin)
			h.Set("Access-Control-Allow-Credentials", "true")
			h.Add("Vary", "Origin")
			h.Set("Access-Control-Expose-Headers", "X-Request-ID, RateLimit-Limit, RateLimit-Remaining, Retry-After, Content-Disposition")
			if r.Method == http.MethodOptions {
				h.Set("Access-Control-Allow-Methods", "GET, POST, PUT, PATCH, DELETE")
				h.Set("Access-Control-Allow-Headers", "Authorization, Content-Type, X-Request-ID, X-API-Key")
				h.Set("Access-Control-Max-Age", "600")
				w.WriteHeader(http.StatusNoContent)
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}
