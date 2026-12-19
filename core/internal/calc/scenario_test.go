package calc_test

import (
	"context"
	"errors"
	"math"
	"testing"

	"github.com/Muhammadalixon-Qodirov/index/core/internal/calc"
	"github.com/Muhammadalixon-Qodirov/index/core/internal/engine"
)

func TestScenario(t *testing.T) {
	pool, runner := setup(t)
	ctx := context.Background()
	for _, m := range []string{"1.0", "1.1", "1.2"} {
		id, err := runner.Run(ctx, calc.Request{Methodology: m})
		if err != nil {
			t.Fatal(err)
		}
		// Sikldan keyin kiritilgan qiymat ssenariy asosiga ta'sir qilmasligi kerak.
		if _, err := pool.Exec(ctx, `UPDATE obs.observation SET value = value * 2 WHERE indicator = 'AS-029' AND year = 2024`); err != nil {
			t.Fatal(err)
		}
		region, up := 1724, 50.0
		res, err := runner.Scenario(ctx, id, calc.Scenario{
			Indicators: []calc.IndicatorChange{{Indicator: "AS-029", Region: &region, Percent: &up}},
			Tau:        map[string]engine.Vec4{"T+": {3, 1, 1, 1}},
		})
		if err != nil {
			t.Fatal(err)
		}
		last := len(res.Base.HITHI[0]) - 1
		for i, soato := range res.Regions {
			var stored float64
			var rank int
			if err := pool.QueryRow(ctx, `SELECT value, rank FROM calc.hithi WHERE run_id = $1 AND region = $2 AND year = $3`,
				id, soato, res.Year).Scan(&stored, &rank); err != nil {
				t.Fatal(err)
			}
			if math.Abs(stored-res.Base.HITHI[i][last]) > 1e-9 || rank != res.Base.Rank[i][last] {
				t.Errorf("%s: %d asosi rasmiy natijaga teng emas: %v va %v", m, soato, res.Base.HITHI[i][last], stored)
			}
			diff := res.Scenario.HITHI[i][last] - res.Base.HITHI[i][last]
			if soato == region && diff <= 0 || soato != region && diff != 0 {
				t.Errorf("%s: %d hududida HITHI farqi %v", m, soato, diff)
			}
		}
		// T+ uchun τ o'zgardi: faqat T+ hududlarning aralashmasi o'zgarishi kerak.
		rising, nd := 0, len(res.Directions)
		for i, st := range res.Scenario.States {
			up := st.Trend == "T+"
			if up {
				rising++
			}
			if changed := res.Base.Strategy[i*nd].Shares != res.Scenario.Strategy[i*nd].Shares; changed != up {
				t.Errorf("%s: %d (%s) aralashmasi o'zgardi = %v", m, st.Region, st.Trend, changed)
			}
		}
		if rising == 0 || rising == len(res.Regions) {
			t.Errorf("%s: T+ hududlar soni %d — tekshiruv ma'nosiz", m, rising)
		}
		if _, err := pool.Exec(ctx, `UPDATE obs.observation SET value = value / 2 WHERE indicator = 'AS-029' AND year = 2024`); err != nil {
			t.Fatal(err)
		}
		var runs, hithi int
		if err := pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM calc.run), (SELECT count(*) FROM calc.hithi WHERE run_id = $1)`,
			id).Scan(&runs, &hithi); err != nil {
			t.Fatal(err)
		}
		if want := map[string]int{"1.0": 1, "1.1": 2, "1.2": 3}[m]; runs != want || hithi != 14*15 {
			t.Errorf("ssenariy bazaga yozdi: %d sikl, %d qator", runs, hithi)
		}
	}
}

func TestScenarioValidation(t *testing.T) {
	_, runner := setup(t)
	ctx := context.Background()
	id, err := runner.Run(ctx, calc.Request{Methodology: "1.0"})
	if err != nil {
		t.Fatal(err)
	}
	ten, nowhere, steep := 10.0, 9999, 5000.0
	for name, sc := range map[string]calc.Scenario{
		"noma'lum indikator":    {Indicators: []calc.IndicatorChange{{Indicator: "ZZ-001", Percent: &ten}}},
		"noma'lum hudud":        {Indicators: []calc.IndicatorChange{{Indicator: "AS-029", Region: &nowhere, Percent: &ten}}},
		"o'zgarishsiz":          {Indicators: []calc.IndicatorChange{{Indicator: "AS-029"}}},
		"juda katta foiz":       {Indicators: []calc.IndicatorChange{{Indicator: "AS-029", Percent: &steep}}},
		"takroriy":              {Indicators: []calc.IndicatorChange{{Indicator: "AS-029", Percent: &ten}, {Indicator: "AS-029", Value: &ten}}},
		"yig'indi 100% emas":    {Base: map[string]engine.Vec4{"TI": {0.5, 0.5, 0.5, 0}}},
		"nol koeffitsiyent":     {Kappa: map[string]engine.Vec4{"K1": {0, 1, 1, 1}}},
		"noma'lum trend":        {Tau: map[string]engine.Vec4{"T0": {1, 1, 1, 1}}},
		"klaster tartibi":       {ClusterMins: map[string]float64{"K1": 10}},
		"eng quyi klaster":      {ClusterMins: map[string]float64{"K4": 10}},
		"trend chegarasi katta": {TrendThreshold: &ten},
	} {
		if _, err := runner.Scenario(ctx, id, sc); !errors.Is(err, calc.ErrScenario) {
			t.Errorf("%s: %v", name, err)
		}
	}
}
