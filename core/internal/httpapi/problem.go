package httpapi

import (
	"encoding/json"
	"net/http"
)

// Problem — RFC 9457 "Problem Details for HTTP APIs" javobi.
type Problem struct {
	Type     string         `json:"type"`
	Title    string         `json:"title"`
	Status   int            `json:"status"`
	Detail   string         `json:"detail,omitempty"`
	Instance string         `json:"instance,omitempty"`
	Errors   []FieldError   `json:"errors,omitempty"`
	Extra    map[string]any `json:"-"`
}

type FieldError struct {
	Field  string `json:"field"`
	Detail string `json:"detail"`
}

// RFC 9457 nisbiy URI ga ruxsat beradi; tavsiflar docs/api/problems.md da.
const problemBase = "/problems/"

var problemTitles = map[int]string{
	http.StatusBadRequest:           "So'rov noto'g'ri",
	http.StatusUnauthorized:         "Autentifikatsiya talab etiladi",
	http.StatusForbidden:            "Ruxsat yo'q",
	http.StatusNotFound:             "Topilmadi",
	http.StatusMethodNotAllowed:     "Usul qo'llab-quvvatlanmaydi",
	http.StatusConflict:             "Ziddiyat",
	http.StatusUnsupportedMediaType: "Kontent turi qo'llab-quvvatlanmaydi",
	http.StatusUnprocessableEntity:  "Ma'lumot tekshiruvdan o'tmadi",
	http.StatusLocked:               "Vaqtincha bloklangan",
	http.StatusTooManyRequests:      "So'rovlar chegarasi oshdi",
	http.StatusInternalServerError:  "Ichki xato",
	http.StatusBadGateway:           "Tashqi manba javob bermadi",
	http.StatusServiceUnavailable:   "Xizmat vaqtincha mavjud emas",
}

func writeProblem(w http.ResponseWriter, r *http.Request, status int, kind, detail string, fields ...FieldError) {
	p := Problem{
		Type:     problemBase + kind,
		Title:    problemTitles[status],
		Status:   status,
		Detail:   detail,
		Instance: r.URL.Path,
		Errors:   fields,
	}
	if p.Title == "" {
		p.Title = http.StatusText(status)
	}
	w.Header().Set("Content-Type", "application/problem+json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(p)
}

func notFound(w http.ResponseWriter, r *http.Request, detail string) {
	writeProblem(w, r, http.StatusNotFound, "not-found", detail)
}

func badRequest(w http.ResponseWriter, r *http.Request, detail string, fields ...FieldError) {
	writeProblem(w, r, http.StatusBadRequest, "invalid-request", detail, fields...)
}

func internalError(w http.ResponseWriter, r *http.Request) {
	writeProblem(w, r, http.StatusInternalServerError, "internal", "So'rovni bajarishda xato yuz berdi. Murojaat identifikatori: "+requestID(r.Context()))
}
