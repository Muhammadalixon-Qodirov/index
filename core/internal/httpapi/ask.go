package httpapi

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/Muhammadalixon-Qodirov/index/core/internal/ask"
	"github.com/Muhammadalixon-Qodirov/index/core/internal/auth"
)

const (
	maxQuestion = 500
	// askHourlyLimit — umumiy chegaradan tashqari, bitta mijozning savollari uchun.
	askHourlyLimit = 200
	// modelHourlyLimit — til modeli ishlatiladigan savollar. Tugasa, savolga qoidalar javob beradi.
	modelHourlyLimit = 40
)

// askQuestion yordamchiga savol beradi. Ochiq: javob rasmiy natija va tekshirilgan hujjatlardan olinadi,
// prognoz va xavf zonalari esa faqat huquqi bor xodimga ko'rsatiladi.
func (s *Server) askQuestion(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Question string     `json:"question"`
		Lang     string     `json:"lang"`
		Previous *ask.Query `json:"previous"`
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	in.Question = strings.TrimSpace(in.Question)
	if in.Question == "" || utf8.RuneCountInString(in.Question) > maxQuestion {
		badRequest(w, r, "Savol bo'sh bo'lmasligi va 500 belgidan oshmasligi kerak")
		return
	}
	p := principal(r.Context())
	who := ask.Asker{Analytics: p.Can(auth.PermAnalyticsRead)}
	if p != nil && p.Region != nil {
		who.Region = *p.Region
	}
	if s.limiter != nil {
		key := s.clientIP(r)
		if p != nil {
			key = "user:" + strconv.FormatInt(p.UserID, 10)
		}
		who.Model = func() bool {
			ok, _, _ := s.limiter.allow("model:"+key, modelHourlyLimit)
			return ok
		}
		ok, left, wait := s.limiter.allow("ask:"+key, askHourlyLimit)
		w.Header().Set("X-Questions-Remaining", strconv.Itoa(left))
		if !ok {
			w.Header().Set("Retry-After", strconv.Itoa(int(wait.Seconds())+1))
			writeProblem(w, r, http.StatusTooManyRequests, "rate-limited", "Savollar juda ko'p. Biroz kutib, qayta urinib ko'ring")
			return
		}
	}
	ctx, cancel := context.WithTimeout(r.Context(), 50*time.Second)
	defer cancel()
	a, err := s.ask.Ask(ctx, in.Question, in.Lang, in.Previous, who)
	if errors.Is(err, ask.ErrNoRun) {
		writeProblem(w, r, http.StatusNotFound, "not-found", "Rasmiy natija hali e'lon qilinmagan")
		return
	}
	if err != nil {
		s.log.Error("yordamchi", "id", requestID(r.Context()), "err", err)
		internalError(w, r)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, a)
}
