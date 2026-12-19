package httpapi

import (
	"encoding/csv"
	"errors"
	"math"
	"net/http"
	"time"

	"github.com/Muhammadalixon-Qodirov/index/core/internal/calc"
	"github.com/Muhammadalixon-Qodirov/index/core/internal/engine"
	"github.com/Muhammadalixon-Qodirov/index/core/internal/xlsx"
)

const scenarioLabel = "SSENARIY — RASMIY NATIJA EMAS"

type scenarioSide struct {
	HITHI      *float64            `json:"hithi"`
	Rank       int                 `json:"rank"`
	Cluster    string              `json:"cluster"`
	Trend      string              `json:"trend"`
	Directions map[string]*float64 `json:"directions"`
	Mix        map[string]float64  `json:"mix"`      // yo'nalishlar bo'yicha o'rtacha D-B-N-I
	Strategy   map[string]any      `json:"strategy"` // yo'nalish -> {D, B, N, I}
}

type scenarioRegion struct {
	SOATO    int          `json:"soato"`
	Base     scenarioSide `json:"base"`
	Scenario scenarioSide `json:"scenario"`
}

// scenario koeffitsiyent yoki indikator o'zgarishining ta'sirini real vaqtda ko'rsatadi.
// Natija saqlanmaydi; ekran va eksport faylida rasmiy emasligi belgilanadi.
func (s *Server) scenario(w http.ResponseWriter, r *http.Request) {
	format := r.URL.Query().Get("format")
	if format != "" && format != "json" && format != "csv" && format != "xlsx" {
		badRequest(w, r, "Format noto'g'ri", FieldError{"format", "json | csv | xlsx"})
		return
	}
	var req calc.Scenario
	if !decodeJSON(w, r, &req) {
		return
	}
	ref, ok := s.resolveRun(w, r)
	if !ok {
		return
	}
	res, err := s.runner.Scenario(r.Context(), ref.ID, req)
	if errors.Is(err, calc.ErrScenario) {
		writeProblem(w, r, http.StatusUnprocessableEntity, "invalid-scenario", err.Error())
		return
	}
	if err != nil {
		s.log.Error("scenario", "id", requestID(r.Context()), "err", err)
		internalError(w, r)
		return
	}

	regions := make([]scenarioRegion, len(res.Regions))
	for i, soato := range res.Regions {
		regions[i] = scenarioRegion{soato, side(res, res.Base, i), side(res, res.Scenario, i)}
	}
	w.Header().Set("Cache-Control", "private, no-store")
	w.Header().Set("X-Official", "false")
	if format == "csv" || format == "xlsx" {
		s.exportScenario(w, r, ref, res, regions, format)
		return
	}
	iti := func(e *engine.Result) map[string]any {
		y := e.ITI[len(e.ITI)-1]
		return map[string]any{"value": number(y.Value), "level": y.Level}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"official": false, "label": scenarioLabel, "run": ref, "year": res.Year, "changes": req,
		"iti": map[string]any{"base": iti(res.Base), "scenario": iti(res.Scenario)}, "regions": regions,
	})
}

func side(res *calc.ScenarioResult, e *engine.Result, i int) scenarioSide {
	last := len(e.HITHI[i]) - 1
	out := scenarioSide{HITHI: number(e.HITHI[i][last]), Rank: e.Rank[i][last], Cluster: e.States[i].Cluster,
		Trend: e.States[i].Trend, Directions: map[string]*float64{}, Mix: map[string]float64{}, Strategy: map[string]any{}}
	for _, d := range res.Directions {
		out.Directions[d] = number(e.Direction[d][i][last])
	}
	for _, m := range e.Strategy {
		if m.Region != res.Regions[i] {
			continue
		}
		shares := map[string]float64{}
		for k, code := range calc.InstrumentCodes {
			shares[code] = m.Shares[k]
			out.Mix[code] += m.Shares[k] / float64(len(res.Directions))
		}
		out.Strategy[m.Direction] = shares
	}
	return out
}

func number(v float64) *float64 {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return nil
	}
	return &v
}

func (s *Server) exportScenario(w http.ResponseWriter, r *http.Request, ref *runRef, res *calc.ScenarioResult,
	regions []scenarioRegion, format string) {
	names := map[int]string{}
	rows, err := s.db.Query(r.Context(), `SELECT soato, name_uz FROM ref.region`)
	if err == nil {
		for rows.Next() {
			var soato int
			var name string
			if err = rows.Scan(&soato, &name); err != nil {
				break
			}
			names[soato] = name
		}
		rows.Close()
		err = errors.Join(err, rows.Err())
	}
	if err != nil {
		s.log.Error("scenario export", "err", err)
		internalError(w, r)
		return
	}
	// Belgi har bir qatorda: qator boshqa faylga ko'chirilsa ham rasmiy natija bilan adashtirilmaydi.
	cols := []string{"holat", "soato", "hudud", "yil", "hithi_asos", "hithi_ssenariy", "farq", "orin_asos",
		"orin_ssenariy", "klaster_asos", "klaster_ssenariy", "direktiv", "bilvosita", "normativ", "indikativ"}
	data := make([][]any, len(regions))
	for i, x := range regions {
		var a, b, diff any
		if x.Base.HITHI != nil && x.Scenario.HITHI != nil {
			a, b, diff = *x.Base.HITHI, *x.Scenario.HITHI, *x.Scenario.HITHI-*x.Base.HITHI
		}
		data[i] = []any{scenarioLabel, int64(x.SOATO), names[x.SOATO], int64(res.Year), a, b, diff,
			int64(x.Base.Rank), int64(x.Scenario.Rank), x.Base.Cluster, x.Scenario.Cluster,
			x.Scenario.Mix["D"], x.Scenario.Mix["B"], x.Scenario.Mix["N"], x.Scenario.Mix["I"]}
	}
	w.Header().Set("Content-Disposition", `attachment; filename="index-ssenariy-rasmiy-emas.`+format+`"`)
	if format == "csv" {
		w.Header().Set("Content-Type", "text/csv; charset=utf-8")
		_, _ = w.Write([]byte("\xEF\xBB\xBF"))
		cw := csv.NewWriter(w)
		_ = cw.Write(cols)
		rec := make([]string, len(cols))
		for _, row := range data {
			for i, v := range row {
				rec[i] = csvCell(v)
			}
			_ = cw.Write(rec)
		}
		cw.Flush()
		return
	}
	w.Header().Set("Content-Type", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
	meta := [][]any{{"Holat", scenarioLabel}, {"Asos sikl", ref.ID}, {"Metodologiya", ref.Methodology},
		{"Yaratilgan", time.Now().UTC().Format(time.RFC3339)}}
	if err := xlsx.Write(w, xlsx.Sheet{Name: "Ssenariy (rasmiy emas)", Columns: cols, Rows: data},
		xlsx.Sheet{Name: "Ma'lumot", Columns: []string{"Maydon", "Qiymat"}, Rows: meta}); err != nil {
		s.log.Error("scenario xlsx", "err", err)
	}
}
