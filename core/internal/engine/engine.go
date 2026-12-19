package engine

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"hash"
	"math"
	"slices"
	"sort"
	"strconv"
)

// Stage — hisob siklining bosqichi (TT 4.3.1).
type Stage struct {
	N    int
	Name string
}

var Stages = []Stage{
	{1, "Kirish ma'lumotlarini tekshirish"},
	{2, "Bo'shliqlarni to'ldirish"},
	{3, "Chegara qiymatlari (P5/P95)"},
	{4, "Normallashtirish"},
	{5, "Yo'nalish ballari"},
	{6, "HITHI agregatsiyasi"},
	{7, "Reyting, klaster va tendensiya"},
	{8, "ITI hisoblash"},
	{9, "Konvergensiya tahlili"},
	{10, "Strategik kompas"},
}

// Progress har bosqich tugaganda chaqiriladi; metrics — bosqichning qisqa ko'rsatkichlari.
type Progress func(stage int, metrics map[string]any)

// ErrInvalidInput — kirish ma'lumotlari tuzilmasi noto'g'ri (1-bosqich).
var ErrInvalidInput = errors.New("kirish ma'lumotlari noto'g'ri")

// Run to'liq hisob siklini bajaradi.
func Run(in *Input, progress Progress) (*Result, error) {
	if progress == nil {
		progress = func(int, map[string]any) {}
	}
	if err := validate(in); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrInvalidInput, err)
	}
	res := &Result{InputHash: in.Hash()}
	progress(1, map[string]any{"indicators": len(in.Indicators), "regions": len(in.Regions), "years": len(in.Years), "input_hash": res.InputHash})

	nr, ny := len(in.Regions), len(in.Years)

	// 2. Bo'shliqlarni to'ldirish.
	res.Indicators = make([]IndicatorResult, len(in.Indicators))
	imputedTotal, excluded := 0, 0
	for k := range in.Indicators {
		ind := &in.Indicators[k]
		ir := IndicatorResult{Code: ind.Code, Direction: ind.Direction, Included: true,
			Filled: make([][]float64, nr), Imputed: make([][]bool, nr)}
		known, filled := 0, 0
		for r := 0; r < nr; r++ {
			ir.Filled[r], ir.Imputed[r] = fillRow(ind.Values[r])
			for y := 0; y < ny; y++ {
				if !math.IsNaN(ir.Filled[r][y]) {
					filled++
					if !ir.Imputed[r][y] {
						known++
					}
				}
			}
		}
		switch {
		case known == 0:
			ir.Included, ir.Reason = false, "Tahlil davrida kuzatuv yo'q"
		default:
			ir.ImputedShare = float64(filled-known) / float64(filled)
			imputedTotal += filled - known
			if ir.ImputedShare > in.MaxImputedShare {
				ir.Included = false
				ir.Reason = fmt.Sprintf("To'ldirilgan qiymatlar ulushi %.1f%% (chegara %.0f%%)",
					ir.ImputedShare*100, in.MaxImputedShare*100)
			}
		}
		if !ir.Included {
			excluded++
		}
		res.Indicators[k] = ir
	}
	progress(2, map[string]any{"imputed_cells": imputedTotal, "excluded": excluded})

	// 3. Chegara qiymatlari.
	fixed := 0
	for k := range res.Indicators {
		ir := &res.Indicators[k]
		if !ir.Included {
			continue
		}
		if gp, ok := in.Goalposts[ir.Code]; ok {
			ir.Goalpost, ir.GoalpostFixed = gp, true
			fixed++
			continue
		}
		v := finiteSorted(ir.Filled)
		ir.Goalpost = Goalpost{P5: percentile(v, 0.05), P95: percentile(v, 0.95)}
	}
	progress(3, map[string]any{"approved": fixed, "computed": len(in.Indicators) - excluded - fixed})

	// 4. Normallashtirish.
	constant := 0
	for k := range res.Indicators {
		ir := &res.Indicators[k]
		ir.Scores = newGrid(nr, ny)
		if !ir.Included {
			continue
		}
		if ir.Goalpost.P95 == ir.Goalpost.P5 {
			// Indikator hududlarni farqlamaydi: barcha kataklar neytral 50 ball oladi
			// (kuzatuvi yo'q hududlar ham) — aks holda u yo'nalish baliga noxolis ta'sir qiladi.
			constant++
			for r := range ir.Scores {
				for y := range ir.Scores[r] {
					ir.Scores[r][y] = 50
				}
			}
			continue
		}
		normalize(ir, &in.Indicators[k])
	}
	progress(4, map[string]any{"constant_indicators": constant})

	// 5. Yo'nalish ballari — indikator ballarining arifmetik o'rtachasi.
	res.Direction = make(map[string][][]float64, len(in.Directions))
	empty := []string{}
	for _, d := range in.Directions {
		sum, cnt := newGrid(nr, ny), make([][]int, nr)
		for r := range cnt {
			cnt[r] = make([]int, ny)
			for y := range sum[r] {
				sum[r][y] = 0
			}
		}
		for k := range res.Indicators {
			ir := &res.Indicators[k]
			if !ir.Included || ir.Direction != d {
				continue
			}
			for r := 0; r < nr; r++ {
				for y := 0; y < ny; y++ {
					if s := ir.Scores[r][y]; !math.IsNaN(s) {
						sum[r][y] += s
						cnt[r][y]++
					}
				}
			}
		}
		any := false
		for r := 0; r < nr; r++ {
			for y := 0; y < ny; y++ {
				if cnt[r][y] == 0 {
					sum[r][y] = nan
				} else {
					sum[r][y] /= float64(cnt[r][y])
					any = true
				}
			}
		}
		if !any {
			empty = append(empty, d)
		}
		res.Direction[d] = sum
	}
	progress(5, map[string]any{"directions": len(in.Directions), "without_scores": empty})

	// 6. HITHI — yo'nalish ballarining geometrik o'rtachasi (ball ε dan past olinmaydi).
	res.HITHI = newGrid(nr, ny)
	for r := 0; r < nr; r++ {
		for y := 0; y < ny; y++ {
			logSum, n := 0.0, 0
			for _, d := range in.Directions {
				if s := res.Direction[d][r][y]; !math.IsNaN(s) {
					logSum += math.Log(math.Max(s, in.Epsilon))
					n++
				}
			}
			if n > 0 {
				res.HITHI[r][y] = math.Exp(logSum / float64(n))
			}
		}
	}
	progress(6, map[string]any{"cells": nr * ny})

	// 7. Reyting, klaster, tendensiya.
	refIdx := slices.Index(in.Years, in.Compass.RefYear)
	if refIdx < 0 {
		refIdx = ny - 1
	}
	res.Rank, res.Cluster = rankAndCluster(res.HITHI, in.Compass.Clusters)
	res.States = states(in, res, refIdx)
	overridden := 0
	for _, s := range res.States {
		if s.OverrideReason != "" {
			overridden++
		}
	}
	progress(7, map[string]any{"ref_year": in.Years[refIdx], "trend_overrides": overridden})

	// 8. ITI.
	res.ITI = iti(in, res.HITHI)
	progress(8, map[string]any{"first": res.ITI[0].Value, "last": res.ITI[len(res.ITI)-1].Value})

	// 9. Konvergensiya.
	res.Convergence = append(res.Convergence, convergence("HITHI", in.Years, res.HITHI))
	for _, d := range in.Directions {
		if c := convergence(d, in.Years, res.Direction[d]); c.Beta.N > 0 {
			res.Convergence = append(res.Convergence, c)
		}
	}
	progress(9, map[string]any{"scopes": len(res.Convergence)})

	// 10. Strategik kompas: w = base · κ · τ / Z.
	res.Strategy = strategy(in, res.States)
	progress(10, map[string]any{"mixes": len(res.Strategy)})
	return res, nil
}

func validate(in *Input) error {
	nr, ny := len(in.Regions), len(in.Years)
	switch {
	case nr < 2:
		return errors.New("kamida ikki hudud kerak")
	case ny < 2:
		return errors.New("kamida ikki yil kerak")
	case len(in.Population) != nr:
		return errors.New("aholi soni har bir hudud uchun berilishi kerak")
	case in.Epsilon <= 0:
		return errors.New("ε musbat bo'lishi kerak")
	case len(in.Compass.Clusters) == 0:
		return errors.New("klasterlar berilmagan")
	}
	for i := 1; i < ny; i++ {
		if in.Years[i] != in.Years[i-1]+1 {
			return fmt.Errorf("yillar uzluksiz emas: %d dan keyin %d", in.Years[i-1], in.Years[i])
		}
	}
	for i, p := range in.Population {
		if !(p > 0) {
			return fmt.Errorf("hudud %d: aholi soni musbat emas", in.Regions[i])
		}
	}
	dirs := map[string]bool{}
	for _, d := range in.Directions {
		dirs[d] = true
		if _, ok := in.Compass.Base[d]; !ok {
			return fmt.Errorf("yo'nalish %s uchun bazaviy D-B-N-I ulushlari yo'q", d)
		}
	}
	for _, c := range in.Compass.Clusters {
		if _, ok := in.Compass.Kappa[c.Code]; !ok {
			return fmt.Errorf("klaster %s uchun κ yo'q", c.Code)
		}
	}
	for _, t := range []string{"T+", "T-"} {
		if _, ok := in.Compass.Tau[t]; !ok {
			return fmt.Errorf("%s uchun τ yo'q", t)
		}
	}
	seen := map[string]bool{}
	for _, ind := range in.Indicators {
		if seen[ind.Code] {
			return fmt.Errorf("takroriy indikator %s", ind.Code)
		}
		seen[ind.Code] = true
		if !dirs[ind.Direction] {
			return fmt.Errorf("%s: noma'lum yo'nalish %s", ind.Code, ind.Direction)
		}
		switch ind.Orientation {
		case Positive, Negative:
		case Optimal:
			if math.IsNaN(ind.Optimum) {
				return fmt.Errorf("%s: U-tipli indikatorda optimum yo'q", ind.Code)
			}
		default:
			return fmt.Errorf("%s: noma'lum yo'nalganlik %q", ind.Code, ind.Orientation)
		}
		if len(ind.Values) != nr {
			return fmt.Errorf("%s: panel %d qator, %d kutilgan", ind.Code, len(ind.Values), nr)
		}
		for _, row := range ind.Values {
			if len(row) != ny {
				return fmt.Errorf("%s: panel ustunlari %d, %d kutilgan", ind.Code, len(row), ny)
			}
			for _, v := range row {
				if math.IsInf(v, 0) {
					return fmt.Errorf("%s: cheksiz qiymat", ind.Code)
				}
			}
		}
	}
	return nil
}

func normalize(ir *IndicatorResult, ind *Indicator) {
	p5, p95 := ir.Goalpost.P5, ir.Goalpost.P95
	span := p95 - p5
	delta := math.Max(p95-ind.Optimum, ind.Optimum-p5)
	for r, row := range ir.Filled {
		for y, x := range row {
			if math.IsNaN(x) {
				continue
			}
			x = clamp(x, p5, p95)
			var s float64
			switch ind.Orientation {
			case Positive:
				s = (x - p5) / span * 100
			case Negative:
				s = (p95 - x) / span * 100
			case Optimal:
				s = (1 - math.Abs(x-ind.Optimum)/delta) * 100
			}
			ir.Scores[r][y] = clamp(s, 0, 100)
		}
	}
}

func rankAndCluster(h [][]float64, clusters []Cluster) ([][]int, [][]string) {
	nr, ny := len(h), len(h[0])
	rank := make([][]int, nr)
	cl := make([][]string, nr)
	for r := range rank {
		rank[r] = make([]int, ny)
		cl[r] = make([]string, ny)
	}
	for y := 0; y < ny; y++ {
		idx := make([]int, 0, nr)
		for r := 0; r < nr; r++ {
			if !math.IsNaN(h[r][y]) {
				idx = append(idx, r)
				cl[r][y] = clusterOf(h[r][y], clusters)
			}
		}
		// Teng qiymatlarda hudud tartibi saqlanadi (barqaror saralash) — natija deterministik.
		sort.SliceStable(idx, func(a, b int) bool { return h[idx[a]][y] > h[idx[b]][y] })
		for pos, r := range idx {
			rank[r][y] = pos + 1
		}
	}
	return rank, cl
}

func clusterOf(v float64, clusters []Cluster) string {
	for _, c := range clusters {
		if math.IsNaN(c.Min) || v >= c.Min {
			return c.Code
		}
	}
	return clusters[len(clusters)-1].Code
}

func states(in *Input, res *Result, refIdx int) []RegionState {
	out := make([]RegionState, len(in.Regions))
	for r, soato := range in.Regions {
		row := res.HITHI[r]
		first, last := -1, refIdx
		for y := 0; y <= refIdx; y++ {
			if !math.IsNaN(row[y]) {
				first = y
				break
			}
		}
		st := RegionState{Region: soato, Cluster: res.Cluster[r][refIdx], Growth: nan}
		if first >= 0 && last > first && !math.IsNaN(row[last]) && row[first] > 0 {
			st.Growth = math.Pow(row[last]/row[first], 1/float64(last-first)) - 1
		}
		st.ComputedTrend = "T-"
		if st.Growth > in.Compass.TrendThreshold {
			st.ComputedTrend = "T+"
		}
		st.Trend = st.ComputedTrend
		if o, ok := in.Compass.TrendOverrides[soato]; ok {
			st.Trend, st.OverrideReason = o.Trend, o.Reason
		}
		out[r] = st
	}
	return out
}

func iti(in *Input, h [][]float64) []ITIYear {
	p := in.ITI
	out := make([]ITIYear, 0, len(in.Years))
	for y, year := range in.Years {
		var x, pop []float64
		for r := range in.Regions {
			if v := h[r][y]; !math.IsNaN(v) && v > 0 {
				x = append(x, v)
				pop = append(pop, in.Population[r])
			}
		}
		if len(x) < 2 {
			continue
		}
		it := ITIYear{Year: year, Gini: gini(x), Theil: theilL(x), CV: cvPercent(x), Williamson: williamson(x, pop)}
		norm := func(c, cmax float64) float64 { return clamp((1-c/cmax)*100, 0, 100) }
		it.GiniN = norm(it.Gini, p.GiniMax)
		it.TheilN = norm(it.Theil, p.TheilMax)
		it.CVN = norm(it.CV, p.CVMax)
		it.WilliamsonN = norm(it.Williamson, p.WilliamsonMax)
		it.Value = (it.GiniN + it.TheilN + it.CVN + it.WilliamsonN) / 4
		for _, l := range p.Levels {
			if it.Value >= l.Min {
				it.Level = l.Code
				break
			}
		}
		out = append(out, it)
	}
	return out
}

// convergence σ (har yil CV) va β (boshlang'ich daraja ~ o'rtacha yillik log-o'sish) tahlili.
// β uchun birinchi va oxirgi yilda qiymati bor hududlar olinadi.
func convergence(scope string, years []int, grid [][]float64) Convergence {
	c := Convergence{Scope: scope, SigmaTrend: nan, Beta: BetaResult{Beta: nan, Intercept: nan, R2: nan, Lambda: nan, HalfLife: nan}}
	var ty, tcv []float64
	for y, year := range years {
		var x []float64
		for r := range grid {
			if v := grid[r][y]; !math.IsNaN(v) {
				x = append(x, v)
			}
		}
		if len(x) < 3 {
			continue
		}
		m, sd := mean(x), sampleSD(x)
		pt := SigmaPoint{Year: year, Mean: m, SD: sd, CV: nan}
		if m > 0 {
			pt.CV = sd / m * 100
			ty = append(ty, float64(year))
			tcv = append(tcv, pt.CV)
		}
		c.Sigma = append(c.Sigma, pt)
	}
	if len(ty) >= 3 {
		_, c.SigmaTrend, _ = ols(ty, tcv)
	}

	T := float64(years[len(years)-1] - years[0])
	var lx, g []float64
	for r := range grid {
		x0, xT := grid[r][0], grid[r][len(years)-1]
		if x0 > 0 && xT > 0 { // NaN taqqoslashda false
			lx = append(lx, math.Log(x0))
			g = append(g, math.Log(xT/x0)/T)
		}
	}
	if len(lx) >= 3 {
		a, b, r2 := ols(lx, g)
		c.Beta = BetaResult{Beta: b, Intercept: a, R2: r2, Lambda: nan, HalfLife: nan, N: len(lx)}
		if b < 0 && 1+b*T > 0 {
			c.Beta.Lambda = -math.Log(1+b*T) / T
			c.Beta.HalfLife = math.Ln2 / c.Beta.Lambda
		}
	}
	return c
}

func strategy(in *Input, st []RegionState) []StrategyMix {
	out := make([]StrategyMix, 0, len(st)*len(in.Directions))
	for _, s := range st {
		kappa := in.Compass.Kappa[s.Cluster]
		tau := in.Compass.Tau[s.Trend]
		for _, d := range in.Directions {
			base := in.Compass.Base[d]
			var w Vec4
			z := 0.0
			for k := 0; k < Instruments; k++ {
				w[k] = base[k] * kappa[k] * tau[k]
				z += w[k]
			}
			for k := range w {
				if z < 1e-12 {
					w[k] = 1.0 / Instruments
				} else {
					w[k] /= z
				}
			}
			out = append(out, StrategyMix{Region: s.Region, Direction: d, Shares: w})
		}
	}
	return out
}

func newGrid(nr, ny int) [][]float64 {
	g := make([][]float64, nr)
	for r := range g {
		g[r] = make([]float64, ny)
		for y := range g[r] {
			g[r][y] = nan
		}
	}
	return g
}

// Hash kirishning kanonik SHA-256 muhri. Natijaga ta'sir qiluvchi har bir maydon kiradi;
// xaritalar kalit bo'yicha saralanib yoziladi.
func (in *Input) Hash() string {
	h := sha256.New()
	w := func(parts ...string) {
		for _, p := range parts {
			h.Write([]byte(p))
			h.Write([]byte{0x1f})
		}
		h.Write([]byte{0x1e})
	}
	f := func(v float64) string { return strconv.FormatFloat(v, 'g', -1, 64) }
	ints := func(v []int) string {
		s := ""
		for _, x := range v {
			s += strconv.Itoa(x) + ","
		}
		return s
	}
	w("methodology", in.Methodology)
	w("regions", ints(in.Regions))
	w("years", ints(in.Years))
	w(append([]string{"directions"}, in.Directions...)...)
	pop := "population"
	for _, p := range in.Population {
		pop += "," + f(p)
	}
	w(pop)
	w("params", f(in.Epsilon), f(in.MaxImputedShare),
		f(in.ITI.GiniMax), f(in.ITI.TheilMax), f(in.ITI.CVMax), f(in.ITI.WilliamsonMax))
	for _, l := range in.ITI.Levels {
		w("level", l.Code, f(l.Min))
	}
	for _, ind := range in.Indicators {
		w("indicator", ind.Code, ind.Direction, string(ind.Orientation), f(ind.Optimum))
		for _, row := range ind.Values {
			writeFloats(h, row)
		}
	}
	for _, k := range sortedKeys(in.Goalposts) {
		g := in.Goalposts[k]
		w("goalpost", k, f(g.P5), f(g.P95))
	}
	c := in.Compass
	w("compass", strconv.Itoa(c.RefYear), f(c.TrendThreshold))
	for _, k := range sortedKeys(c.Base) {
		writeVec(w, "base", k, c.Base[k], f)
	}
	for _, cl := range c.Clusters {
		w("cluster", cl.Code, f(cl.Min))
	}
	for _, k := range sortedKeys(c.Kappa) {
		writeVec(w, "kappa", k, c.Kappa[k], f)
	}
	for _, k := range sortedKeys(c.Tau) {
		writeVec(w, "tau", k, c.Tau[k], f)
	}
	regs := make([]int, 0, len(c.TrendOverrides))
	for r := range c.TrendOverrides {
		regs = append(regs, r)
	}
	slices.Sort(regs)
	for _, r := range regs {
		w("override", strconv.Itoa(r), c.TrendOverrides[r].Trend)
	}
	return hex.EncodeToString(h.Sum(nil))
}

func writeFloats(h hash.Hash, row []float64) {
	var b [8]byte
	for _, v := range row {
		bits := math.Float64bits(v)
		if math.IsNaN(v) {
			bits = 0x7ff8000000000001 // barcha NaN lar bir xil yoziladi
		}
		for i := 0; i < 8; i++ {
			b[i] = byte(bits >> (8 * i))
		}
		h.Write(b[:])
	}
}

func writeVec(w func(...string), kind, key string, v Vec4, f func(float64) string) {
	w(kind, key, f(v[0]), f(v[1]), f(v[2]), f(v[3]))
}

func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	return keys
}
