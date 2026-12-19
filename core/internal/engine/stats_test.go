package engine

import (
	"math"
	"testing"
)

func TestFillRow(t *testing.T) {
	n := math.NaN()
	got, imp := fillRow([]float64{n, 2, n, n, 8, n})
	want := []float64{2, 2, 4, 6, 8, 8}
	wantImp := []bool{true, false, true, true, false, true}
	for i := range want {
		if got[i] != want[i] || imp[i] != wantImp[i] {
			t.Fatalf("fillRow = %v %v, kutilgan %v %v", got, imp, want, wantImp)
		}
	}
	empty, _ := fillRow([]float64{n, n})
	if !math.IsNaN(empty[0]) || !math.IsNaN(empty[1]) {
		t.Fatal("kuzatuvsiz qator NaN bo'lib qolishi kerak")
	}
}

func TestPercentileMatchesLinearMethod(t *testing.T) {
	// numpy.percentile([1, 2, 3, 4, 10], [5, 95]) = [1.2, 8.8]
	v := []float64{1, 2, 3, 4, 10}
	if p := percentile(v, 0.05); math.Abs(p-1.2) > 1e-12 {
		t.Errorf("P5 = %v", p)
	}
	if p := percentile(v, 0.95); math.Abs(p-8.8) > 1e-12 {
		t.Errorf("P95 = %v", p)
	}
	if p := percentile([]float64{7}, 0.95); p != 7 {
		t.Errorf("bitta qiymat: %v", p)
	}
}

func TestInequalityMeasures(t *testing.T) {
	equal := []float64{5, 5, 5, 5}
	if gini(equal) != 0 || theilL(equal) != 0 || cvPercent(equal) != 0 || williamson(equal, []float64{1, 2, 3, 4}) != 0 {
		t.Fatal("teng taqsimotda tengsizlik 0 bo'lishi kerak")
	}
	// Ikki qiymat {1, 3}: Gini = |1−3|·2 / (2·4·2) = 0.25
	if g := gini([]float64{1, 3}); math.Abs(g-0.25) > 1e-12 {
		t.Errorf("gini = %v", g)
	}
	// Aholi vaznlari teng bo'lsa Williamson = populyatsion CV.
	x := []float64{2, 4, 6, 8}
	w := williamson(x, []float64{1, 1, 1, 1})
	pcv := math.Sqrt(5) / 5 // SD_pop = √5, μ = 5
	if math.Abs(w-pcv) > 1e-12 {
		t.Errorf("williamson = %v, kutilgan %v", w, pcv)
	}
}

func TestOLS(t *testing.T) {
	a, b, r2 := ols([]float64{0, 1, 2, 3}, []float64{1, 3, 5, 7})
	if math.Abs(a-1) > 1e-12 || math.Abs(b-2) > 1e-12 || math.Abs(r2-1) > 1e-12 {
		t.Errorf("ols = %v %v %v", a, b, r2)
	}
}
