package engine

import (
	"math"
	"slices"
)

var nan = math.NaN()

// fillRow ichki bo'shliqlarni chiziqli interpolyatsiya, chetdagilarini eng yaqin kuzatuv
// bilan to'ldiradi. Kuzatuvi umuman yo'q qator NaN bo'lib qoladi.
func fillRow(row []float64) (out []float64, imputed []bool) {
	out = make([]float64, len(row))
	imputed = make([]bool, len(row))
	known := make([]int, 0, len(row))
	for i, v := range row {
		if !math.IsNaN(v) {
			known = append(known, i)
		}
	}
	if len(known) == 0 {
		copy(out, row)
		return out, imputed
	}
	k := 0
	for i, v := range row {
		if !math.IsNaN(v) {
			out[i] = v
			continue
		}
		imputed[i] = true
		for k < len(known) && known[k] < i {
			k++
		}
		switch {
		case k == 0: // chap chet
			out[i] = row[known[0]]
		case k == len(known): // o'ng chet
			out[i] = row[known[len(known)-1]]
		default:
			i0, i1 := known[k-1], known[k]
			t := float64(i-i0) / float64(i1-i0)
			out[i] = row[i0] + (row[i1]-row[i0])*t
		}
	}
	return out, imputed
}

// percentile — chiziqli interpolyatsiyali persentil (numpy "linear" usuli), p ∈ [0, 1].
// sorted o'sish tartibida va NaN siz bo'lishi kerak.
func percentile(sorted []float64, p float64) float64 {
	n := len(sorted)
	if n == 0 {
		return nan
	}
	h := float64(n-1) * p
	lo := int(math.Floor(h))
	if lo >= n-1 {
		return sorted[n-1]
	}
	return sorted[lo] + (h-float64(lo))*(sorted[lo+1]-sorted[lo])
}

func finiteSorted(grid [][]float64) []float64 {
	var v []float64
	for _, row := range grid {
		for _, x := range row {
			if !math.IsNaN(x) {
				v = append(v, x)
			}
		}
	}
	slices.Sort(v)
	return v
}

func clamp(x, lo, hi float64) float64 {
	return math.Max(lo, math.Min(hi, x))
}

func mean(x []float64) float64 {
	s := 0.0
	for _, v := range x {
		s += v
	}
	return s / float64(len(x))
}

// sampleSD — tanlanma standart og'ishi (n−1).
func sampleSD(x []float64) float64 {
	if len(x) < 2 {
		return nan
	}
	m := mean(x)
	s := 0.0
	for _, v := range x {
		s += (v - m) * (v - m)
	}
	return math.Sqrt(s / float64(len(x)-1))
}

// gini — Jini koeffitsiyenti: Σᵢ Σⱼ |xᵢ − xⱼ| / (2 n² μ).
func gini(x []float64) float64 {
	n := float64(len(x))
	s := 0.0
	for _, a := range x {
		for _, b := range x {
			s += math.Abs(a - b)
		}
	}
	return s / (2 * n * n * mean(x))
}

// theilL — Teyl L indeksi (o'rtacha logarifmik og'ish): (1/n) Σ ln(μ / xᵢ).
func theilL(x []float64) float64 {
	m := mean(x)
	s := 0.0
	for _, v := range x {
		s += math.Log(m / v)
	}
	return s / float64(len(x))
}

// cvPercent — variatsiya koeffitsiyenti, foizda (tanlanma SD).
func cvPercent(x []float64) float64 {
	return sampleSD(x) / mean(x) * 100
}

// williamson — aholi soni bilan vaznlangan variatsiya koeffitsiyenti:
// √(Σ (pᵢ/P)(xᵢ − μw)²) / μw, μw — aholi vaznli o'rtacha.
func williamson(x, pop []float64) float64 {
	total := 0.0
	for _, p := range pop {
		total += p
	}
	mw := 0.0
	for i, v := range x {
		mw += pop[i] / total * v
	}
	s := 0.0
	for i, v := range x {
		s += pop[i] / total * (v - mw) * (v - mw)
	}
	return math.Sqrt(s) / mw
}

// ols — y = a + b·x eng kichik kvadratlar regressiyasi.
func ols(x, y []float64) (a, b, r2 float64) {
	mx, my := mean(x), mean(y)
	var sxy, sxx, syy float64
	for i := range x {
		dx, dy := x[i]-mx, y[i]-my
		sxy += dx * dy
		sxx += dx * dx
		syy += dy * dy
	}
	if sxx == 0 {
		return nan, nan, nan
	}
	b = sxy / sxx
	a = my - b*mx
	if syy == 0 {
		return a, b, nan
	}
	r2 = sxy * sxy / (sxx * syy)
	return a, b, r2
}
