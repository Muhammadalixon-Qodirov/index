package calc

import (
	"context"
	"errors"
	"fmt"
	"math"
	"slices"

	"github.com/jackc/pgx/v5"

	"github.com/Muhammadalixon-Qodirov/index/core/internal/engine"
)

// ErrScenario — ssenariy parametrlari noto'g'ri (xabar foydalanuvchiga ko'rsatiladi).
var ErrScenario = errors.New("ssenariy noto'g'ri")

// InstrumentCodes — engine.Vec4 elementlarining tartibi.
var InstrumentCodes = [engine.Instruments]string{"D", "B", "N", "I"}

// Scenario — "agar shunday qilinsa nima bo'ladi" parametrlari. Berilmagan qism o'zgarmaydi.
type Scenario struct {
	Indicators []IndicatorChange `json:"indicators"`
	// Compass — kompas koeffitsiyentlari; qiymatlar D, B, N, I tartibida.
	Base           map[string]engine.Vec4 `json:"base"`            // yo'nalish -> bazaviy ulushlar
	Kappa          map[string]engine.Vec4 `json:"kappa"`           // klaster -> κ
	Tau            map[string]engine.Vec4 `json:"tau"`             // trend -> τ
	ClusterMins    map[string]float64     `json:"cluster_mins"`    // klaster -> HITHI quyi chegarasi
	TrendThreshold *float64               `json:"trend_threshold"` // T+ uchun yillik o'sish (ulush)
}

// IndicatorChange oxirgi yil qiymatini o'zgartiradi: Percent — foizga, Value — aniq qiymatga.
type IndicatorChange struct {
	Indicator string   `json:"indicator"`
	Region    *int     `json:"region"` // nil — barcha hududlar
	Percent   *float64 `json:"percent"`
	Value     *float64 `json:"value"`
}

const maxScenarioChanges = 200

// ScenarioResult — asos (siklning o'zi) va ssenariy natijasi yonma-yon.
type ScenarioResult struct {
	Year           int
	Regions        []int
	Directions     []string
	Base, Scenario *engine.Result
}

// Scenario tanlangan siklni o'zgartirilgan parametrlar bilan xotirada qayta hisoblaydi. Bazaga hech
// narsa yozilmaydi. Kirish joriy kuzatuvlardan emas, siklning o'zida saqlangan qiymatlardan olinadi,
// chegaralar (P5/P95) ham siklniki: shuning uchun asos rasmiy natijaga teng, farq esa faqat
// foydalanuvchi o'zgarishlaridan kelib chiqadi.
func (r *Runner) Scenario(ctx context.Context, runID int64, sc Scenario) (*ScenarioResult, error) {
	var in *engine.Input
	err := pgx.BeginTxFunc(ctx, r.db, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly},
		func(tx pgx.Tx) (err error) {
			in, err = runInput(ctx, tx, runID)
			return err
		})
	if err != nil {
		return nil, err
	}
	base, err := engine.Run(in, nil)
	if err != nil {
		return nil, err
	}
	if err := applyScenario(in, base, sc); err != nil {
		return nil, err
	}
	res, err := engine.Run(in, nil)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrScenario, err)
	}
	return &ScenarioResult{Year: in.Years[len(in.Years)-1], Regions: in.Regions, Directions: in.Directions,
		Base: base, Scenario: res}, nil
}

// runInput siklning saqlangan natijalaridan uning kirishini tiklaydi.
func runInput(ctx context.Context, tx pgx.Tx, runID int64) (*engine.Input, error) {
	var methodology, compass string
	if err := tx.QueryRow(ctx, `SELECT methodology, compass FROM calc.run WHERE id = $1`, runID).
		Scan(&methodology, &compass); err != nil {
		return nil, err
	}
	in, err := loadInput(ctx, tx, methodology, compass)
	if err != nil {
		return nil, err
	}
	regions := map[int]int{}
	for i, s := range in.Regions {
		regions[s] = i
	}
	dirs := map[string]int{}
	for i, d := range in.Directions {
		dirs[d] = i
	}

	in.Indicators, in.Goalposts = nil, map[string]engine.Goalpost{}
	in.MaxImputedShare = 1 // chiqarilgan indikatorlar quyida umuman olinmaydi
	pos := map[string]int{}
	rows, err := tx.Query(ctx, `
		SELECT g.indicator, i.direction, i.orientation::text, i.optimum, g.p5, g.p95
		FROM calc.indicator_goalpost g JOIN ref.indicator i ON i.code = g.indicator
		JOIN ref.direction d ON d.code = i.direction
		WHERE g.run_id = $1 AND g.included ORDER BY d.sort, i.ordinal`, runID)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		ind := engine.Indicator{Optimum: math.NaN()}
		var orient string
		var opt *float64
		var g engine.Goalpost
		if err := rows.Scan(&ind.Code, &ind.Direction, &orient, &opt, &g.P5, &g.P95); err != nil {
			return nil, err
		}
		ind.Orientation = engine.Orientation(orient[0])
		if opt != nil {
			ind.Optimum = *opt
		}
		ind.Values = make([][]float64, len(in.Regions))
		for i := range ind.Values {
			ind.Values[i] = slices.Repeat([]float64{math.NaN()}, len(in.Years))
		}
		pos[ind.Code] = len(in.Indicators)
		in.Indicators = append(in.Indicators, ind)
		in.Goalposts[ind.Code] = g
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	// To'ldirilgan qiymatlar olinmaydi: yadro ularni o'zi xuddi shunday tiklaydi.
	rows, err = tx.Query(ctx, `
		SELECT indicator, region, year, value FROM calc.indicator_score
		WHERE run_id = $1 AND NOT imputed AND value IS NOT NULL`, runID)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var code string
		var region, year int
		var v float64
		if err := rows.Scan(&code, &region, &year, &v); err != nil {
			return nil, err
		}
		if k, ok := pos[code]; ok {
			in.Indicators[k].Values[regions[region]][year-in.Years[0]] = v
		}
	}
	return in, rows.Err()
}

func applyScenario(in *engine.Input, base *engine.Result, sc Scenario) error {
	bad := func(format string, a ...any) error {
		return fmt.Errorf("%w: "+format, append([]any{ErrScenario}, a...)...)
	}
	finite := func(v float64) bool { return !math.IsNaN(v) && !math.IsInf(v, 0) }

	if len(sc.Indicators) > maxScenarioChanges {
		return bad("ko'pi bilan %d ta o'zgarish", maxScenarioChanges)
	}
	last := len(in.Years) - 1
	seen := map[[2]int]bool{}
	for _, c := range sc.Indicators {
		k := slices.IndexFunc(in.Indicators, func(i engine.Indicator) bool { return i.Code == c.Indicator })
		if k < 0 {
			return bad("%q indikatori bu siklda hisobga kirmagan", c.Indicator)
		}
		if (c.Percent == nil) == (c.Value == nil) {
			return bad("%s: percent yoki value dan bittasi kerak", c.Indicator)
		}
		if c.Percent != nil && (!finite(*c.Percent) || *c.Percent < -100 || *c.Percent > 1000) {
			return bad("%s: foiz −100 va 1000 oralig'ida bo'lishi kerak", c.Indicator)
		}
		if c.Value != nil && !finite(*c.Value) {
			return bad("%s: qiymat son bo'lishi kerak", c.Indicator)
		}
		targets := []int{}
		for r, soato := range in.Regions {
			if c.Region == nil || *c.Region == soato {
				targets = append(targets, r)
			}
		}
		if len(targets) == 0 {
			return bad("%d hududi topilmadi", *c.Region)
		}
		for _, r := range targets {
			if seen[[2]int{k, r}] {
				return bad("%s: %d hududi uchun o'zgarish ikki marta berilgan", c.Indicator, in.Regions[r])
			}
			seen[[2]int{k, r}] = true
			switch now := base.Indicators[k].Filled[r][last]; {
			case c.Value != nil:
				in.Indicators[k].Values[r][last] = *c.Value
			case !math.IsNaN(now):
				in.Indicators[k].Values[r][last] = now * (1 + *c.Percent/100)
			}
		}
	}

	for d, v := range sc.Base {
		if !slices.Contains(in.Directions, d) {
			return bad("%q yo'nalishi yo'q", d)
		}
		sum := 0.0
		for _, x := range v {
			if !finite(x) || x < 0 {
				return bad("%s: ulushlar manfiy bo'lmasligi kerak", d)
			}
			sum += x
		}
		if math.Abs(sum-1) > 1e-6 {
			return bad("%s: ulushlar yig'indisi 100%% bo'lishi kerak, hozir %.2f%%", d, sum*100)
		}
		in.Compass.Base[d] = v
	}
	coef := func(name string, into, from map[string]engine.Vec4) error {
		for key, v := range from {
			if _, ok := into[key]; !ok {
				return bad("%s: %q topilmadi", name, key)
			}
			for _, x := range v {
				if !finite(x) || x <= 0 || x > 10 {
					return bad("%s %s: koeffitsiyent 0 dan katta, 10 dan oshmasligi kerak", name, key)
				}
			}
			into[key] = v
		}
		return nil
	}
	if err := coef("κ", in.Compass.Kappa, sc.Kappa); err != nil {
		return err
	}
	if err := coef("τ", in.Compass.Tau, sc.Tau); err != nil {
		return err
	}
	for code, v := range sc.ClusterMins {
		i := slices.IndexFunc(in.Compass.Clusters, func(c engine.Cluster) bool { return c.Code == code })
		if i < 0 || math.IsNaN(in.Compass.Clusters[i].Min) {
			return bad("%q klasterining quyi chegarasi yo'q", code)
		}
		if !finite(v) || v < 0 || v > 100 {
			return bad("%s: chegara 0–100 oralig'ida bo'lishi kerak", code)
		}
		in.Compass.Clusters[i].Min = v
	}
	for i := 1; i < len(in.Compass.Clusters); i++ {
		if a, b := in.Compass.Clusters[i-1], in.Compass.Clusters[i]; !math.IsNaN(b.Min) && a.Min <= b.Min {
			return bad("%s chegarasi %s nikidan yuqori bo'lishi kerak", a.Code, b.Code)
		}
	}
	if t := sc.TrendThreshold; t != nil {
		if !finite(*t) || math.Abs(*t) > 1 {
			return bad("trend chegarasi −1 va 1 oralig'ida (ulush) bo'lishi kerak")
		}
		in.Compass.TrendThreshold = *t
	}
	return nil
}
