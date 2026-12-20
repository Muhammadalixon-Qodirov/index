// Package dataset data/ paketidan (bazasiz) hisob kirishini yig'adi.
//
// U ikki joyda ishlatiladi: hisoblash yadrosining nazorat testlarida va `indexd verify`
// buyrug'ida — har kim oraliq hisobot natijalarini bazasiz qayta hosil qila olishi uchun.
package dataset

import (
	"encoding/csv"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strconv"

	"github.com/Muhammadalixon-Qodirov/index/core/internal/engine"
)

// Scope — qaysi kuzatuvlar olinadi.
type Scope string

const (
	Baseline Scope = "baseline" // faqat oraliq hisobotga kirgan kuzatuvlar (metodologiya 1.0)
	Full     Scope = "full"     // to'liq panel (metodologiya 1.1)
)

type Options struct {
	Scope           Scope
	FirstYear       int
	LastYear        int
	UseGoalposts    bool // reference/report_v1.json dagi P5/P95 ni tasdiqlangan deb olish
	MaxImputedShare float64
}

// Load data katalogidan engine.Input quradi.
func Load(dir string, o Options) (*engine.Input, error) {
	in := &engine.Input{
		Methodology:     map[Scope]string{Baseline: "1.0", Full: "1.1"}[o.Scope],
		Epsilon:         0.1,
		MaxImputedShare: o.MaxImputedShare,
		ITI:             engine.DefaultITI(),
	}
	if o.Scope == Full && o.LastYear > 2024 {
		in.Methodology = "1.3"
	}
	for y := o.FirstYear; y <= o.LastYear; y++ {
		in.Years = append(in.Years, y)
	}

	regions, err := readCSV(filepath.Join(dir, "regions.csv"))
	if err != nil {
		return nil, err
	}
	regionIdx := map[string]int{}
	for i, r := range regions {
		soato, _ := strconv.Atoi(r["soato"])
		pop, err := strconv.ParseFloat(r["population_2024_thousand"], 64)
		if err != nil {
			return nil, fmt.Errorf("%s aholisi: %w", r["soato"], err)
		}
		in.Regions = append(in.Regions, soato)
		in.Population = append(in.Population, pop)
		regionIdx[r["soato"]] = i
	}

	dirs, err := readCSV(filepath.Join(dir, "directions.csv"))
	if err != nil {
		return nil, err
	}
	for _, d := range dirs {
		in.Directions = append(in.Directions, d["code"])
	}

	inds, err := readCSV(filepath.Join(dir, "indicators.csv"))
	if err != nil {
		return nil, err
	}
	pos := map[string]int{}
	for _, r := range inds {
		if r["status"] != "active" {
			continue
		}
		ind := engine.Indicator{
			Code: r["code"], Direction: r["direction"],
			Orientation: engine.Orientation(r["orientation"][0]),
			Optimum:     math.NaN(),
			Values:      make([][]float64, len(in.Regions)),
		}
		if r["optimum"] != "" {
			if ind.Optimum, err = strconv.ParseFloat(r["optimum"], 64); err != nil {
				return nil, fmt.Errorf("%s optimum: %w", r["code"], err)
			}
		}
		for i := range ind.Values {
			ind.Values[i] = make([]float64, len(in.Years))
			for y := range ind.Values[i] {
				ind.Values[i][y] = math.NaN()
			}
		}
		pos[ind.Code] = len(in.Indicators)
		in.Indicators = append(in.Indicators, ind)
	}

	obs, err := readCSV(filepath.Join(dir, "observations.csv"))
	if err != nil {
		return nil, err
	}
	if o.Scope == Full {
		// SIAT dan keyin yuklangan qiymat paketdagining o'rnini bosadi
		updates, err := readCSV(filepath.Join(dir, "siat_updates.csv"))
		if err != nil {
			return nil, err
		}
		obs = append(obs, updates...)
	}
	for _, r := range obs {
		k, ok := pos[r["indicator"]]
		if !ok || (o.Scope == Baseline && r["in_report"] != "1") {
			continue
		}
		year, _ := strconv.Atoi(r["year"])
		if year < o.FirstYear || year > o.LastYear {
			continue
		}
		ri, ok := regionIdx[r["region"]]
		if !ok {
			return nil, fmt.Errorf("noma'lum hudud %s", r["region"])
		}
		v, err := strconv.ParseFloat(r["value"], 64)
		if err != nil {
			return nil, fmt.Errorf("%s/%s/%s: %w", r["indicator"], r["region"], r["year"], err)
		}
		in.Indicators[k].Values[ri][year-o.FirstYear] = v
	}
	if o.Scope == Full {
		engine.BlankUnreported(in)
	}

	if o.UseGoalposts {
		ref, err := LoadReference(dir)
		if err != nil {
			return nil, err
		}
		in.Goalposts = map[string]engine.Goalpost{}
		for code, g := range ref.Goalposts {
			in.Goalposts[code] = engine.Goalpost{P5: g.P5, P95: g.P95}
		}
	}

	in.Compass, err = LoadCompass(filepath.Join(dir, "strategy", "compass_v1.json"))
	return in, err
}

// CompassFile — strategy/compass_v*.json tuzilmasi.
type CompassFile struct {
	Version     string               `json:"version"`
	Source      string               `json:"source"`
	Instruments []string             `json:"instruments"`
	BaseMatrix  map[string][]float64 `json:"base_matrix"`
	Clusters    []struct {
		Code     string   `json:"code"`
		MinHITHI *float64 `json:"min_hithi"`
		Name     struct {
			UZ string `json:"uz"`
			RU string `json:"ru"`
			EN string `json:"en"`
		} `json:"name"`
	} `json:"clusters"`
	RefYear        int                  `json:"cluster_reference_year"`
	Kappa          map[string][]float64 `json:"kappa"`
	KappaNotes     map[string]string    `json:"kappa_notes"`
	Tau            map[string][]float64 `json:"tau"`
	TrendRule      string               `json:"trend_rule"`
	TrendThreshold float64              `json:"trend_threshold"`
	TrendOverrides map[string]struct {
		Trend  string `json:"trend"`
		Reason string `json:"reason"`
	} `json:"trend_overrides"`
	Expert          map[string][]float64 `json:"states_expert_mix"`
	ControlExamples []struct {
		Region    int       `json:"region"`
		Direction string    `json:"direction"`
		Cluster   string    `json:"cluster"`
		Trend     string    `json:"trend"`
		Expected  []float64 `json:"expected_shares"`
	} `json:"control_examples"`
}

func ReadCompassFile(path string) (*CompassFile, error) {
	var c CompassFile
	if err := readJSON(path, &c); err != nil {
		return nil, err
	}
	return &c, nil
}

// LoadCompass faylni engine.Compass ga aylantiradi.
func LoadCompass(path string) (engine.Compass, error) {
	c, err := ReadCompassFile(path)
	if err != nil {
		return engine.Compass{}, err
	}
	return c.Engine()
}

func (c *CompassFile) Engine() (engine.Compass, error) {
	out := engine.Compass{
		Base: map[string]engine.Vec4{}, Kappa: map[string]engine.Vec4{}, Tau: map[string]engine.Vec4{},
		RefYear: c.RefYear, TrendThreshold: c.TrendThreshold,
		TrendOverrides: map[int]engine.TrendOverride{},
	}
	vec := func(key string, v []float64) (engine.Vec4, error) {
		var r engine.Vec4
		if len(v) != engine.Instruments {
			return r, fmt.Errorf("%s: %d ta qiymat kutilgan, %d berildi", key, engine.Instruments, len(v))
		}
		copy(r[:], v)
		return r, nil
	}
	var err error
	for k, v := range c.BaseMatrix {
		if out.Base[k], err = vec(k, v); err != nil {
			return out, err
		}
	}
	for k, v := range c.Kappa {
		if out.Kappa[k], err = vec(k, v); err != nil {
			return out, err
		}
	}
	for k, v := range c.Tau {
		if out.Tau[k], err = vec(k, v); err != nil {
			return out, err
		}
	}
	for _, cl := range c.Clusters {
		m := math.NaN()
		if cl.MinHITHI != nil {
			m = *cl.MinHITHI
		}
		out.Clusters = append(out.Clusters, engine.Cluster{Code: cl.Code, Min: m})
	}
	for k, o := range c.TrendOverrides {
		r, err := strconv.Atoi(k)
		if err != nil {
			return out, fmt.Errorf("trend_overrides: hudud kodi %q", k)
		}
		out.TrendOverrides[r] = engine.TrendOverride{Trend: o.Trend, Reason: o.Reason}
	}
	return out, nil
}

// Reference — oraliq hisobotning nazorat qiymatlari (reference/report_v1.json).
type Reference struct {
	Regions   []int `json:"regions"`
	Years     []int `json:"years"`
	Goalposts map[string]struct {
		P5          float64 `json:"p5"`
		P95         float64 `json:"p95"`
		Orientation string  `json:"orientation"`
	} `json:"goalposts"`
	DirectionScores map[string][][]*float64 `json:"direction_scores"`
	HITHI           [][]float64             `json:"hithi"`
	ITI             []float64               `json:"iti"`
	Dispersion      map[string][]float64    `json:"dispersion"`
	DispersionNorm  map[string][]float64    `json:"dispersion_normalized"`
}

func LoadReference(dir string) (*Reference, error) {
	var r Reference
	if err := readJSON(filepath.Join(dir, "reference", "report_v1.json"), &r); err != nil {
		return nil, err
	}
	return &r, nil
}

func readCSV(path string) ([]map[string]string, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	recs, err := csv.NewReader(f).ReadAll()
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	if len(recs) == 0 {
		return nil, fmt.Errorf("%s: bo'sh", path)
	}
	out := make([]map[string]string, 0, len(recs)-1)
	for _, rec := range recs[1:] {
		m := make(map[string]string, len(rec))
		for i, h := range recs[0] {
			m[h] = rec[i]
		}
		out = append(out, m)
	}
	return out, nil
}

func readJSON(path string, v any) error {
	raw, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	if err := json.Unmarshal(raw, v); err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	return nil
}
