package engine_test

import (
	"math"
	"path/filepath"
	"reflect"
	"runtime"
	"testing"

	"github.com/Muhammadalixon-Qodirov/index/core/internal/dataset"
	"github.com/Muhammadalixon-Qodirov/index/core/internal/engine"
)

func dataDir() string {
	_, file, _, _ := runtime.Caller(0)
	return filepath.Join(filepath.Dir(file), "..", "..", "..", "data")
}

func load(t testing.TB, scope dataset.Scope, goalposts bool) *engine.Input {
	t.Helper()
	in, err := dataset.Load(dataDir(), dataset.Options{
		Scope: scope, FirstYear: 2010, LastYear: 2024, UseGoalposts: goalposts, MaxImputedShare: 1,
	})
	if err != nil {
		t.Fatal(err)
	}
	return in
}

func near(a, b, tol float64) bool {
	if math.IsNaN(a) || math.IsNaN(b) {
		return math.IsNaN(a) && math.IsNaN(b)
	}
	return math.Abs(a-b) <= tol*math.Max(1, math.Abs(b))
}

// TestReproducesInterimReport — "Hisob to'g'riligi" mezoni: 1.0 metodologiyasi oraliq
// hisobot natijalarini (P5/P95, yo'nalish ballari, HITHI, ITI) qayta hosil qiladi.
func TestReproducesInterimReport(t *testing.T) {
	in := load(t, dataset.Baseline, false)
	ref, err := dataset.LoadReference(dataDir())
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(in.Regions, ref.Regions) || !reflect.DeepEqual(in.Years, ref.Years) {
		t.Fatal("hududlar yoki yillar tartibi nazorat faylidan farq qiladi")
	}
	res, err := engine.Run(in, nil)
	if err != nil {
		t.Fatal(err)
	}

	// Chegara qiymatlari paneldan hisoblanadi va hisobotdagisi bilan mos kelishi kerak.
	if len(res.Indicators) != len(ref.Goalposts) {
		t.Fatalf("indikatorlar %d, nazoratda %d", len(res.Indicators), len(ref.Goalposts))
	}
	for _, ir := range res.Indicators {
		g := ref.Goalposts[ir.Code]
		if !ir.Included || !near(ir.Goalpost.P5, g.P5, 1e-9) || !near(ir.Goalpost.P95, g.P95, 1e-9) {
			t.Errorf("%s: P5/P95 = %v/%v, nazorat %v/%v (included=%v)", ir.Code,
				ir.Goalpost.P5, ir.Goalpost.P95, g.P5, g.P95, ir.Included)
		}
	}

	for d, grid := range ref.DirectionScores {
		for r := range grid {
			for y, want := range grid[r] {
				got := res.Direction[d][r][y]
				w := math.NaN()
				if want != nil {
					w = *want
				}
				if !near(got, w, 1e-9) {
					t.Fatalf("%s %d/%d: %v, nazorat %v", d, in.Regions[r], in.Years[y], got, w)
				}
			}
		}
	}

	for r := range ref.HITHI {
		for y, want := range ref.HITHI[r] {
			if got := res.HITHI[r][y]; !near(got, want, 1e-9) {
				t.Fatalf("HITHI %d/%d: %v, nazorat %v", in.Regions[r], in.Years[y], got, want)
			}
		}
	}

	for i, it := range res.ITI {
		for _, c := range []struct {
			name      string
			got, want float64
			tol       float64
		}{
			{"Gini", it.Gini, ref.Dispersion["Gini"][i], 1e-9},
			{"Theil", it.Theil, ref.Dispersion["Theil"][i], 1e-9},
			{"CV", it.CV, ref.Dispersion["CV"][i], 1e-9},
			// Hisobotda Williamson vaznlari yil bo'yicha aniqlanmagan; INDEX 2024-yil aholisini
			// oladi. Farq ≤ 0,001, ITI ga ta'siri < 0,1 punkt (docs/metodologiya.md).
			{"Williamson", it.Williamson, ref.Dispersion["Williamson"][i], 1e-3},
			{"ITI", it.Value, ref.ITI[i], 0.1 / 70},
		} {
			if !near(c.got, c.want, c.tol) {
				t.Errorf("%d %s: %v, nazorat %v", it.Year, c.name, c.got, c.want)
			}
		}
	}

	// 2024-yil klasterlari (hisobot, 2.3-paragraf).
	wantCluster := map[int]string{
		1726: "K1", 1718: "K1", 1730: "K1", 1727: "K1",
		1703: "K2", 1710: "K2", 1714: "K2",
		1722: "K3", 1706: "K3", 1733: "K3",
		1735: "K4", 1708: "K4", 1712: "K4", 1724: "K4",
	}
	tminus := map[int]bool{1735: true, 1712: true, 1733: true}
	for _, s := range res.States {
		if s.Cluster != wantCluster[s.Region] {
			t.Errorf("%d: klaster %s, hisobotda %s", s.Region, s.Cluster, wantCluster[s.Region])
		}
		if (s.Trend == "T-") != tminus[s.Region] {
			t.Errorf("%d: trend %s", s.Region, s.Trend)
		}
		if s.ComputedTrend != "T+" {
			t.Errorf("%d: qoida bo'yicha trend %s (o'sish %.4f)", s.Region, s.ComputedTrend, s.Growth)
		}
	}

	// Strategik kompas nazorat misollari (Sirdaryo/DM, Toshkent shahri/IS).
	cf, err := dataset.ReadCompassFile(filepath.Join(dataDir(), "strategy", "compass_v1.json"))
	if err != nil {
		t.Fatal(err)
	}
	if len(cf.ControlExamples) == 0 {
		t.Fatal("nazorat misollari yo'q")
	}
	for _, ex := range cf.ControlExamples {
		found := false
		for _, m := range res.Strategy {
			if m.Region != ex.Region || m.Direction != ex.Direction {
				continue
			}
			found = true
			for k, want := range ex.Expected {
				if math.Abs(m.Shares[k]-want) > 0.005 {
					t.Errorf("%d/%s: ulushlar %v, hisobotda %v", ex.Region, ex.Direction, m.Shares, ex.Expected)
					break
				}
			}
		}
		if !found {
			t.Errorf("%d/%s uchun aralashma yo'q", ex.Region, ex.Direction)
		}
	}
}

func TestApprovedGoalpostsGiveSameResult(t *testing.T) {
	computed, err := engine.Run(load(t, dataset.Baseline, false), nil)
	if err != nil {
		t.Fatal(err)
	}
	approved, err := engine.Run(load(t, dataset.Baseline, true), nil)
	if err != nil {
		t.Fatal(err)
	}
	for r := range computed.HITHI {
		for y := range computed.HITHI[r] {
			if !near(computed.HITHI[r][y], approved.HITHI[r][y], 1e-12) {
				t.Fatalf("HITHI farq qiladi: %v / %v", computed.HITHI[r][y], approved.HITHI[r][y])
			}
		}
	}
	for _, ir := range approved.Indicators {
		if !ir.GoalpostFixed {
			t.Fatalf("%s: tasdiqlangan chegara ishlatilmadi", ir.Code)
		}
	}
}

func TestDeterministic(t *testing.T) {
	in := load(t, dataset.Full, false)
	a, err := engine.Run(in, nil)
	if err != nil {
		t.Fatal(err)
	}
	b, err := engine.Run(load(t, dataset.Full, false), nil)
	if err != nil {
		t.Fatal(err)
	}
	if a.InputHash != b.InputHash {
		t.Fatal("bir xil kirish uchun xesh farq qiladi")
	}
	if !reflect.DeepEqual(stripNaN(a.HITHI), stripNaN(b.HITHI)) || !reflect.DeepEqual(a.Strategy, b.Strategy) {
		t.Fatal("bir xil kirish uchun natija farq qiladi")
	}

	in.Indicators[0].Values[0][0]++
	if in.Hash() == a.InputHash {
		t.Fatal("kirish o'zgarganda xesh o'zgarmadi")
	}
}

func TestFullPanelRestoresRegions(t *testing.T) {
	base, err := engine.Run(load(t, dataset.Baseline, false), nil)
	if err != nil {
		t.Fatal(err)
	}
	full, err := engine.Run(load(t, dataset.Full, false), nil)
	if err != nil {
		t.Fatal(err)
	}
	// Baseline da UJ yo'nalishida 13 hudud neytral 50 ball oladi; to'liq panelda — farqlanadi.
	distinct := map[float64]bool{}
	for r := range full.Direction["UJ"] {
		distinct[full.Direction["UJ"][r][14]] = true
	}
	if len(distinct) < 10 {
		t.Errorf("to'liq panelda UJ ballari hududlarni farqlamayapti: %v", distinct)
	}
	if reflect.DeepEqual(base.HITHI, full.HITHI) {
		t.Error("to'liq panel natijani o'zgartirmadi")
	}
}

func TestProgressReportsEveryStage(t *testing.T) {
	var got []int
	if _, err := engine.Run(load(t, dataset.Baseline, false), func(stage int, _ map[string]any) {
		got = append(got, stage)
	}); err != nil {
		t.Fatal(err)
	}
	if want := []int{1, 2, 3, 4, 5, 6, 7, 8, 9, 10}; !reflect.DeepEqual(got, want) {
		t.Fatalf("bosqichlar %v", got)
	}
}

func TestRejectsInvalidInput(t *testing.T) {
	in := load(t, dataset.Baseline, false)
	in.Years = append(in.Years[:3], in.Years[4:]...)
	if _, err := engine.Run(in, nil); err == nil {
		t.Fatal("uzilgan yillar qabul qilindi")
	}
}

func BenchmarkRun(b *testing.B) {
	in := load(b, dataset.Full, false)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := engine.Run(in, nil); err != nil {
			b.Fatal(err)
		}
	}
}

func stripNaN(g [][]float64) [][]float64 {
	out := make([][]float64, len(g))
	for r := range g {
		out[r] = make([]float64, len(g[r]))
		for y, v := range g[r] {
			if math.IsNaN(v) {
				v = -1
			}
			out[r][y] = v
		}
	}
	return out
}
