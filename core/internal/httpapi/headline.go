package httpapi

import (
	"net/http"

	"github.com/Muhammadalixon-Qodirov/index/core/internal/headline"
)

// headlineIndicators bosh sahifadagi asosiy ko'rsatkichlarni barcha hudud va yillar bilan qaytaradi.
// Ular manbadagi asl qiymatlar, shuning uchun metodologiya versiyasiga bog'liq emas.
func (s *Server) headlineIndicators(w http.ResponseWriter, r *http.Request) {
	set, err := headline.Load(r.Context(), s.db)
	if err != nil {
		s.log.Error("headline", "id", requestID(r.Context()), "err", err)
		internalError(w, r)
		return
	}
	w.Header().Set("Cache-Control", "public, max-age=60")
	writeJSON(w, http.StatusOK, set)
}
