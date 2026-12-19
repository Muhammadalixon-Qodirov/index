package quality

import (
	"encoding/csv"
	"os"
	"path/filepath"
	"strconv"
	"testing"
)

var regions = []int{1703, 1706, 1708, 1710, 1712, 1714, 1718, 1722, 1724, 1726, 1727, 1730, 1733, 1735}

var scope = Scope{Regions: regions, FirstYear: 2010, LastYear: 2024}

// panel — silliq o'sadigan toza qator.
func panel() map[Key]float64 {
	v := map[Key]float64{}
	for i, r := range regions {
		for y := 2010; y <= 2024; y++ {
			v[Key{r, y}] = float64(1000 + 100*i + 10*(y-2010))
		}
	}
	return v
}

func count(issues []Issue, rule string, sev Severity) int {
	n := 0
	for _, is := range issues {
		if is.Rule == rule && is.Severity == sev {
			n++
		}
	}
	return n
}

func TestCleanPanelHasNoIssues(t *testing.T) {
	if is := Check(Indicator{Code: "TI-001", Unit: "kishi"}, panel(), scope); len(is) != 0 {
		t.Fatalf("toza panelda topilma: %+v", is)
	}
}

// Har bir qoida uchun ataylab kiritilgan bitta xato.
func TestInjectedErrors(t *testing.T) {
	people, percent := Indicator{Code: "TI-001", Unit: "kishi"}, Indicator{Code: "TI-002", Unit: "%"}
	half := func() map[Key]float64 {
		v := panel()
		for k := range v {
			v[k] /= 50
		}
		return v
	}
	for _, c := range []struct {
		name string
		ind  Indicator
		base func() map[Key]float64
		edit func(map[Key]float64)
		rule string
		sev  Severity
	}{
		{"manfiy", people, panel, func(v map[Key]float64) { v[Key{1703, 2020}] = -5 }, RuleNegative, Critical},
		{"foiz > 100", percent, half, func(v map[Key]float64) { v[Key{1703, 2020}] = 101 }, RuleRange, Critical},
		{"kasr odam", people, panel, func(v map[Key]float64) { v[Key{1703, 2020}] += 0.5 }, RuleInteger, Warning},
		{"cho'qqi", people, panel, func(v map[Key]float64) { v[Key{1703, 2020}] *= 10 }, RuleSpike, Error},
		{"oxirgi yil sakrashi", people, panel, func(v map[Key]float64) { v[Key{1703, 2024}] *= 10 }, RuleJump, Warning},
		{"qamrov", people, panel, func(v map[Key]float64) { delete(v, Key{1703, 2020}) }, RuleCoverage, Error},
		{"bir xil", people, panel, func(v map[Key]float64) {
			for _, r := range regions {
				v[Key{r, 2020}] = 1500
			}
		}, RuleIdentical, Error},
		{"to'liqlik", people, panel, func(v map[Key]float64) {
			for _, r := range regions {
				delete(v, Key{r, 2010})
				delete(v, Key{r, 2011})
			}
		}, RuleComplete, Warning},
		{"ming birlik", people, panel, func(v map[Key]float64) {
			for _, r := range regions {
				v[Key{r, 2020}] *= 1000
			}
		}, RuleScale, Critical},
		{"mediana 6 marta", people, panel, func(v map[Key]float64) {
			for _, r := range regions {
				v[Key{r, 2024}] *= 6
			}
		}, RuleScale, Error},
	} {
		t.Run(c.name, func(t *testing.T) {
			v := c.base()
			c.edit(v)
			is := Check(c.ind, v, scope)
			if count(is, c.rule, c.sev) != 1 || len(is) != 1 {
				t.Fatalf("kutilgan bitta %s/%s, topildi: %+v", c.rule, c.sev, is)
			}
		})
	}
}

func rows(v map[Key]float64) []Row {
	var out []Row
	for _, k := range sortedKeys(v) {
		out = append(out, Row{strconv.Itoa(k.Region), k.Year, strconv.FormatFloat(v[k], 'f', -1, 64)})
	}
	return out
}

func stored(v map[Key]float64) map[Key]Stored {
	out := map[Key]Stored{}
	for k, x := range v {
		out[k] = Stored{Value: x}
	}
	return out
}

func TestPlanBatch(t *testing.T) {
	ind := Indicator{Code: "TI-001", Unit: "kishi"}
	cur := stored(panel())
	cur[Key{1703, 2015}] = Stored{Value: 1, Manual: true}

	in := panel()
	in[Key{1706, 2024}] = -3        // karantin
	in[Key{1708, 2024}] *= 1.2      // manba qayta ko'rib chiqqan
	for _, r := range regions[1:] { // yangi yil, bitta hudud yetishmaydi
		in[Key{r, 2025}] = in[Key{r, 2023}] + 20
	}
	rs := append(rows(in),
		Row{"9999", 2023, "1"}, Row{"9999", 2024, "1"}, Row{"1703", 2030, "1"}, Row{"1703", 2025, "abc"},
		Row{"1710", 2024, "77"}) // 1710/2024 uchun ikkinchi, zid qiymat

	p := PlanBatch(ind, cur, Batch{Rows: rs, MaxYear: 2026}, scope)
	want := Counts{Read: len(rs), Inserted: 13, Updated: 1, Unchanged: 210 - 4, Protected: 1, Rejected: 6, Quarantined: 1}
	if p.Counts != want {
		t.Fatalf("hisob:\n %+v\nkutilgan\n %+v", p.Counts, want)
	}
	if len(p.Write) != 14 {
		t.Errorf("yoziladigan kataklar: %d", len(p.Write))
	}
	seen := map[string]int{}
	for _, f := range p.Findings {
		seen[f.Rule]++
		if (f.Rule == RuleNegative) != (len(f.Pending) > 0) {
			t.Errorf("%s: karantin %v", f.Rule, f.Pending)
		}
	}
	for _, r := range []string{RuleRegion, RuleYear, RuleNumber, RuleDuplicate, RuleNegative, RuleRevision, RuleCoverage} {
		if seen[r] != 1 {
			t.Errorf("%s: %d ta topilma (%v)", r, seen[r], seen)
		}
	}
	if !p.Critical() {
		t.Error("kritik topilma kutilgan")
	}
}

func TestPlanBatchQuarantinesScaleError(t *testing.T) {
	cur := stored(panel())
	in := map[Key]float64{}
	for _, r := range regions {
		in[Key{r, 2025}] = cur[Key{r, 2024}].Value * 1000
	}
	p := PlanBatch(Indicator{Code: "TI-001", Unit: "kishi"}, cur, Batch{Rows: rows(in), MaxYear: 2026}, scope)
	if p.Counts.Quarantined != 14 || len(p.Write) != 0 || len(p.Findings) != 1 || p.Findings[0].Rule != RuleScale {
		t.Fatalf("%+v", p)
	}
}

func TestPlanBatchTotals(t *testing.T) {
	in := panel()
	sum := 0.0
	for _, r := range regions {
		sum += in[Key{r, 2024}]
	}
	ind := Indicator{Code: "TI-001", Unit: "kishi"}
	ok := PlanBatch(ind, nil, Batch{Rows: rows(in), MaxYear: 2026, National: map[int]float64{2024: sum}}, scope)
	if len(ok.Findings) != 0 {
		t.Errorf("to'g'ri jami: %+v", ok.Findings)
	}
	bad := PlanBatch(ind, nil, Batch{Rows: rows(in), MaxYear: 2026, National: map[int]float64{2024: sum * 1.1}}, scope)
	if len(bad.Findings) != 1 || bad.Findings[0].Rule != RuleTotal {
		t.Errorf("noto'g'ri jami: %+v", bad.Findings)
	}
}

func TestManualOverridesSource(t *testing.T) {
	cur := stored(panel())
	v := cur[Key{1703, 2024}].Value
	p := PlanBatch(Indicator{Code: "TI-001", Unit: "kishi"}, cur,
		Batch{Manual: true, MaxYear: 2026, Rows: []Row{{"1703", 2024, num(v)}}}, scope)
	if len(p.Write) != 1 || p.Counts.Unchanged != 1 {
		t.Fatalf("bir xil qiymat ham qo'lda kiritilgan deb belgilanishi kerak: %+v", p)
	}
}

func TestParseNumber(t *testing.T) {
	for in, want := range map[string]float64{"12": 12, " 1 234,5 ": 1234.5, "1\u00a0000": 1000, "-3.5": -3.5} {
		if got, ok := ParseNumber(in); !ok || got != want {
			t.Errorf("%q: %v %v", in, got, ok)
		}
	}
	for _, in := range []string{"", "…", "NaN", "Inf", "1,234,5"} {
		if _, ok := ParseNumber(in); ok {
			t.Errorf("%q qabul qilinmasligi kerak", in)
		}
	}
}

// Chegaralar haqiqiy panelda sozlangan: kritik topilma bo'lsa, hisob asossiz to'xtab qolardi.
func TestSeedPanelHasNoCriticalIssues(t *testing.T) {
	inds := readCSV(t, "indicators.csv")
	byCode := map[string]Indicator{}
	for _, r := range inds {
		if r["status"] == "active" {
			byCode[r["code"]] = Indicator{Code: r["code"], Name: r["name_uz"], Unit: r["unit_uz"]}
		}
	}
	vals := map[string]map[Key]float64{}
	for _, r := range readCSV(t, "observations.csv") {
		if vals[r["indicator"]] == nil {
			vals[r["indicator"]] = map[Key]float64{}
		}
		reg, _ := strconv.Atoi(r["region"])
		y, _ := strconv.Atoi(r["year"])
		vals[r["indicator"]][Key{reg, y}], _ = strconv.ParseFloat(r["value"], 64)
	}
	byRule := map[string]int{}
	for code, ind := range byCode {
		for _, is := range Check(ind, vals[code], scope) {
			byRule[is.Rule+"/"+string(is.Severity)]++
			if is.Severity == Critical {
				t.Errorf("%s: %s", code, is.Message)
			}
		}
	}
	t.Logf("topilmalar: %v", byRule)
}

func readCSV(t *testing.T, name string) []map[string]string {
	t.Helper()
	f, err := os.Open(filepath.Join("..", "..", "..", "data", name))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	recs, err := csv.NewReader(f).ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	var out []map[string]string
	for _, r := range recs[1:] {
		m := map[string]string{}
		for i, h := range recs[0] {
			m[h] = r[i]
		}
		out = append(out, m)
	}
	return out
}
