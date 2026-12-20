package main

import (
	"flag"
	"fmt"
	"io"
	"math"
	"os"
	"text/tabwriter"
	"time"

	"github.com/Muhammadalixon-Qodirov/index/core/internal/dataset"
	"github.com/Muhammadalixon-Qodirov/index/core/internal/engine"
)

// cmdVerify bazasiz, faqat data/ paketi asosida hisobni bajaradi va oraliq hisobotning
// nazorat qiymatlari bilan solishtiradi. Farq ruxsat etilgan chegaradan oshsa — xato.
func cmdVerify(args []string, out io.Writer) error {
	fs := flag.NewFlagSet("verify", flag.ContinueOnError)
	dir := fs.String("data", "data", "ma'lumot paketi katalogi")
	scope := fs.String("scope", "baseline", "baseline (hisobot) | full (to'liq panel)")
	maxImputed := fs.Float64("max-imputed", 1, "to'ldirilgan qiymatlar ulushi chegarasi")
	last := fs.Int("last", 2024, "davrning oxirgi yili (hisobot bilan solishtirish faqat 2024 gacha)")
	if err := fs.Parse(args); err != nil {
		return err
	}
	in, err := dataset.Load(*dir, dataset.Options{
		Scope: dataset.Scope(*scope), FirstYear: 2010, LastYear: *last, MaxImputedShare: *maxImputed,
	})
	if err != nil {
		return err
	}
	start := time.Now()
	res, err := engine.Run(in, nil)
	if err != nil {
		return err
	}
	took := time.Since(start)
	ref, err := dataset.LoadReference(*dir)
	if err != nil {
		return err
	}

	included := 0
	for _, ir := range res.Indicators {
		if ir.Included {
			included++
		}
	}
	fmt.Fprintf(out, "Metodologiya %s · %d hudud · %d–%d · indikatorlar %d/%d · %s\n",
		in.Methodology, len(in.Regions), in.Years[0], in.Years[len(in.Years)-1],
		included, len(res.Indicators), took.Round(time.Microsecond))
	fmt.Fprintf(out, "Kirish xeshi: %s\n\n", res.InputHash)

	type row struct {
		name     string
		diff     float64
		tol      float64
		compared int
	}
	var rows []row
	cmp := func(name string, tol float64, n int, get func(i int) (got, want float64)) {
		r := row{name: name, tol: tol}
		for i := 0; i < n; i++ {
			got, want := get(i)
			if math.IsNaN(got) && math.IsNaN(want) {
				continue
			}
			r.compared++
			d := math.Abs(got - want)
			if math.IsNaN(d) {
				d = math.Inf(1)
			}
			r.diff = math.Max(r.diff, d)
		}
		rows = append(rows, r)
	}

	ny := len(in.Years)
	gp := map[string]engine.Goalpost{}
	for _, ir := range res.Indicators {
		gp[ir.Code] = ir.Goalpost
	}
	codes := make([]string, 0, len(ref.Goalposts))
	for c := range ref.Goalposts {
		codes = append(codes, c)
	}
	cmp("P5/P95 chegaralari", 1e-9, len(codes)*2, func(i int) (float64, float64) {
		c := codes[i/2]
		g, ok := gp[c]
		if !ok {
			return math.NaN(), ref.Goalposts[c].P5
		}
		if i%2 == 0 {
			return g.P5, ref.Goalposts[c].P5
		}
		return g.P95, ref.Goalposts[c].P95
	})
	for _, d := range in.Directions {
		grid := ref.DirectionScores[d]
		cmp("Yo'nalish bali "+d, 1e-9, len(grid)*ny, func(i int) (float64, float64) {
			w := grid[i/ny][i%ny]
			want := math.NaN()
			if w != nil {
				want = *w
			}
			return res.Direction[d][i/ny][i%ny], want
		})
	}
	cmp("HITHI", 1e-9, len(ref.HITHI)*ny, func(i int) (float64, float64) {
		return res.HITHI[i/ny][i%ny], ref.HITHI[i/ny][i%ny]
	})
	for _, c := range []struct {
		name string
		tol  float64
		get  func(engine.ITIYear) float64
	}{
		{"Gini", 1e-9, func(y engine.ITIYear) float64 { return y.Gini }},
		{"Theil L", 1e-9, func(y engine.ITIYear) float64 { return y.Theil }},
		{"CV", 1e-9, func(y engine.ITIYear) float64 { return y.CV }},
		{"Williamson", 1e-3, func(y engine.ITIYear) float64 { return y.Williamson }},
	} {
		key := map[string]string{"Theil L": "Theil"}[c.name]
		if key == "" {
			key = c.name
		}
		cmp(c.name, c.tol, len(res.ITI), func(i int) (float64, float64) {
			return c.get(res.ITI[i]), ref.Dispersion[key][i]
		})
	}
	cmp("ITI", 0.1, len(res.ITI), func(i int) (float64, float64) { return res.ITI[i].Value, ref.ITI[i] })

	tw := tabwriter.NewWriter(out, 0, 0, 2, ' ', 0)
	fmt.Fprintln(tw, "Ko'rsatkich\tSolishtirildi\tMaks. farq\tChegara\tNatija")
	failed := 0
	for _, r := range rows {
		status := "mos"
		if r.diff > r.tol {
			status = "FARQ"
			failed++
		}
		fmt.Fprintf(tw, "%s\t%d\t%.3g\t%g\t%s\n", r.name, r.compared, r.diff, r.tol, status)
	}
	tw.Flush()

	fmt.Fprintln(out, "\nHududlar holati (klaster yili):")
	tw = tabwriter.NewWriter(out, 0, 0, 2, ' ', 0)
	fmt.Fprintln(tw, "SOATO\tHITHI\tKlaster\tO'sish/yil\tTrend\tIzoh")
	for r, s := range res.States {
		note := ""
		if s.OverrideReason != "" {
			note = "qoida bo'yicha " + s.ComputedTrend + "; " + s.OverrideReason
		}
		fmt.Fprintf(tw, "%d\t%.2f\t%s\t%+.2f%%\t%s\t%s\n", s.Region, res.HITHI[r][ny-1], s.Cluster, s.Growth*100, s.Trend, note)
	}
	tw.Flush()

	for _, c := range res.Convergence {
		if c.Scope != "HITHI" {
			continue
		}
		first, last := c.Sigma[0], c.Sigma[len(c.Sigma)-1]
		fmt.Fprintf(out, "\nσ-konvergensiya (HITHI): SD %.2f → %.2f, CV %.2f%% → %.2f%%, qiyalik %+.3f p/yil\n",
			first.SD, last.SD, first.CV, last.CV, c.SigmaTrend)
		fmt.Fprintf(out, "β-konvergensiya (HITHI): β = %.4f, R² = %.3f, n = %d\n", c.Beta.Beta, c.Beta.R2, c.Beta.N)
	}

	if in.Methodology == "1.0" && failed > 0 {
		return fmt.Errorf("%d ko'rsatkich nazorat qiymatlaridan farq qiladi", failed)
	}
	return nil
}

func init() {
	commands["verify"] = func(args []string) error { return cmdVerify(args, os.Stdout) }
}
