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
	askHourlyLimit = 600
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
	if s.limiter != nil {
		key := "ask:" + s.clientIP(r)
		if p != nil {
			key = "ask:user:" + strconv.FormatInt(p.UserID, 10)
		}
		if ok, _, wait := s.limiter.allow(key, askHourlyLimit); !ok {
			w.Header().Set("Retry-After", strconv.Itoa(int(wait.Seconds())+1))
			writeProblem(w, r, http.StatusTooManyRequests, "rate-limited", "Savollar juda ko'p. Biroz kutib, qayta urinib ko'ring")
			return
		}
	}
	who := ask.Asker{Analytics: p.Can(auth.PermAnalyticsRead)}
	if p != nil && p.Region != nil {
		who.Region = *p.Region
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
