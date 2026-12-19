// Package quality kuzatuvlarni validatsiya qoidalari bo'yicha tekshiradi. Paket bazaga bog'liq
// emas: kirish — bitta indikatorning qiymatlari, chiqish — topilgan muammolar.
//
// Chegaralar mavjud panel (164 faol indikator, 2000–2025) ustida sozlangan: unda kritik qoidalar
// birorta ham topilma bermaydi, shuning uchun kritik muammo — deyarli aniq xato.
package quality

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"math"
	"slices"
	"sort"
	"strconv"
	"strings"
)

type Severity string

const (
	Info     Severity = "info"
	Warning  Severity = "warning"
	Error    Severity = "error"
	Critical Severity = "critical" // qiymat karantinga tushadi, hisob sikli to'xtaydi
)

// Rule — qoida tavsifi (interfeys va hujjat uchun).
type Rule struct {
	Code        string   `json:"code"`
	Severity    Severity `json:"severity"`
	Title       string   `json:"title"`
	Description string   `json:"description"`
}

const (
	RuleRegion    = "VR-01"
	RuleYear      = "VR-02"
	RuleDuplicate = "VR-03"
	RuleNumber    = "VR-04"
	RuleNegative  = "VR-05"
	RuleRange     = "VR-06"
	RuleJump      = "VR-07"
	RuleSpike     = "VR-08"
	RuleInteger   = "VR-09"
	RuleCoverage  = "VR-10"
	RuleIdentical = "VR-11"
	RuleComplete  = "VR-12"
	RuleScale     = "VR-13"
	RuleRevision  = "VR-14"
	RuleVariation = "VR-15"
	RuleTotal     = "VR-16"
)

const (
	jumpFactor      = 3.0  // hududning o'zgarishi umumiy (mediana) o'zgarishdan necha marta farq qilsa — sakrash
	neighbourFactor = 1.5  // cho'qqi uchun qo'shni yillar o'zaro shu nisbat ichida bo'lishi kerak
	minCount        = 30.0 // sanoq birliklarida kichik sonlarning tabiiy tebranishi hisobga olinmaydi
	scaleError      = 5.0  // barcha hududlar medianasi shuncha marta siljisa — shubha
	scaleCritical   = 90.0 // ming/mln, ulush/foiz chalkashligi; panelda eng katta haqiqiy siljish — 77 marta
	minRegions      = 10   // hududlararo xulosa uchun eng kam hudud soni
	maxMissingShare = 0.10 // TT 4.2.1: to'liqlik kamida 90%
	revisionShare   = 0.05 // manba eski qiymatni shundan ko'p o'zgartirsa — ogohlantirish
	totalTolerance  = 0.01 // hududlar yig'indisi va respublika jami orasidagi farq
	// MinVariation — hududlararo variatsiya koeffitsiyentining quyi chegarasi (TT 4.2.1).
	MinVariation = 0.02
)

// Rules — barcha qoidalar ro'yxati.
var Rules = []Rule{
	{RuleRegion, Error, "Hudud kodi", "Hudud SOATO kodi reyestrda bo'lishi kerak; noma'lum kodli qator yozilmaydi"},
	{RuleYear, Error, "Yil oralig'i", "Yil 1990 dan joriy yilgacha bo'lishi kerak; aks holda qator yozilmaydi"},
	{RuleDuplicate, Critical, "Takroriy yozuv", "Bir hudud va yil uchun bir-biriga zid ikki qiymat berilgan; ikkalasi ham yozilmaydi"},
	{RuleNumber, Error, "Son formati", "Qiymat chekli son bo'lishi kerak; aks holda qator yozilmaydi"},
	{RuleNegative, Critical, "Manfiy qiymat", "Indikatorlar manfiy bo'la olmaydi; qiymat karantinga tushadi"},
	{RuleRange, Critical, "Birlik oralig'i", "Foiz 0–100, promille 0–1000 oralig'ida bo'lishi kerak; qiymat karantinga tushadi"},
	{RuleJump, Warning, "Keskin sakrash", "Hudud qiymati oldingi yilga nisbatan boshqa hududlardan 3 martadan ko'p farqli o'zgargan"},
	{RuleSpike, Error, "Yakka cho'qqi", "Qiymat o'zaro yaqin ikki qo'shni yildan 3 martadan ko'p farq qiladi"},
	{RuleInteger, Warning, "Butun son", "Sanoq birligidagi (kishi, birlik) qiymat kasr bo'lmasligi kerak"},
	{RuleCoverage, Error, "Hududlar qamrovi", "Yil uchun 14 hududning hammasida qiymat bo'lishi kerak"},
	{RuleIdentical, Error, "Bir xil qiymat", "Barcha hududda bir xil qiymat: respublika qiymati ko'chirilgan yoki ma'lumot o'rniga nol yozilgan"},
	{RuleComplete, Warning, "To'liqlik", "Tahlil davrida yetishmayotgan qiymatlar ulushi 10% dan oshmasligi kerak (ISO/IEC 25012)"},
	{RuleScale, Critical, "Masshtab siljishi", "Barcha hududlar medianasi bir yilda 90 martadan ko'p siljigan (birlik almashgan); 5 martadan ko'pi — xato darajasida"},
	{RuleRevision, Warning, "Qayta ko'rib chiqish", "Manba ilgari e'lon qilgan qiymatni 5% dan ko'p o'zgartirgan; hisobotdagi qiymat muzlatib saqlanadi"},
	{RuleVariation, Warning, "Hududiy farq", "Yo'nalish bali bo'yicha hududlararo variatsiya koeffitsiyenti 2% dan past"},
	{RuleTotal, Warning, "Respublika jami", "14 hudud yig'indisi manbadagi respublika qiymatidan 1% dan ko'p farq qiladi"},
}

// Indicator — qoidalar uchun zarur pasport ma'lumotlari.
type Indicator struct {
	Code string
	Name string
	Unit string
}

func (i Indicator) isCount() bool {
	return i.Unit == "kishi" || i.Unit == "birlik"
}

// upperBound birlikdan kelib chiqadigan yuqori chegara (0 — chegara yo'q). O'sish sur'ati kabi
// "nisbatan foiz" birliklari 100 dan oshishi mumkin.
func (i Indicator) upperBound() float64 {
	u := strings.ToLower(strings.TrimSpace(i.Unit))
	switch {
	case strings.Contains(u, "nisbatan") || strings.Contains(u, "o'sish"):
		return 0
	case u == "%" || u == "foiz":
		return 100
	case u == "promille" || u == "‰":
		return 1000
	}
	return 0
}

type Key struct{ Region, Year int }

type Cell struct {
	Region int     `json:"region"`
	Year   int     `json:"year"`
	Value  float64 `json:"value"`
}

// Issue — topilgan muammo. Cells — unga aloqador qiymatlar.
type Issue struct {
	Rule        string
	Severity    Severity
	Indicator   string
	Region      *int
	Year        *int
	Message     string
	Details     map[string]any
	Cells       []Cell
	Fingerprint string
}

// Scope — tekshiruv doirasi: hududlar va metodologiyaning tahlil davri.
type Scope struct {
	Regions   []int
	FirstYear int
	LastYear  int
}

// Check bitta indikatorning barcha qiymatlarini tekshiradi.
func Check(ind Indicator, values map[Key]float64, sc Scope) []Issue {
	c := &checker{ind: ind, sc: sc, v: make(map[Key]float64, len(values))}
	for k, v := range values {
		c.v[k] = v
		if !slices.Contains(c.years, k.Year) {
			c.years = append(c.years, k.Year)
		}
	}
	sort.Ints(c.years)
	c.coverage() // birinchi: keyingi qoidalar shubhali qiymatlarni chetga olib qo'yadi
	c.bounds()
	c.integers()
	c.identical()
	c.dynamics()
	return c.issues
}

type checker struct {
	ind    Indicator
	sc     Scope
	v      map[Key]float64
	years  []int
	issues []Issue
}

func (c *checker) add(rule string, sev Severity, region, year *int, cells []Cell, details map[string]any, format string, args ...any) {
	is := Issue{Rule: rule, Severity: sev, Indicator: c.ind.Code, Region: region, Year: year,
		Message: fmt.Sprintf(format, args...), Details: details, Cells: cells}
	is.Fingerprint = fingerprint(is)
	c.issues = append(c.issues, is)
}

// fingerprint muammoni uning mazmuni bo'yicha aniqlaydi: aloqador qiymat o'zgarsa, bu yangi muammo.
func fingerprint(is Issue, extra ...string) string {
	h := sha256.New()
	fmt.Fprintf(h, "%s|%s|%s|%s", is.Rule, is.Indicator, optInt(is.Region), optInt(is.Year))
	for _, cell := range is.Cells {
		fmt.Fprintf(h, "|%d:%d:%s", cell.Region, cell.Year, strconv.FormatFloat(cell.Value, 'g', -1, 64))
	}
	for _, e := range extra {
		fmt.Fprintf(h, "|%s", e)
	}
	return hex.EncodeToString(h.Sum(nil))
}

func optInt(p *int) string {
	if p == nil {
		return ""
	}
	return strconv.Itoa(*p)
}

func ptr(v int) *int { return &v }

// bounds — VR-05, VR-06. Topilgan qiymat keyingi qoidalarda qatnashmaydi.
func (c *checker) bounds() {
	upper := c.ind.upperBound()
	for _, y := range c.years {
		for _, r := range c.sc.Regions {
			k := Key{r, y}
			v, ok := c.v[k]
			if !ok {
				continue
			}
			cell := []Cell{{r, y, v}}
			switch {
			case v < 0:
				c.add(RuleNegative, Critical, ptr(r), ptr(y), cell, map[string]any{"value": v},
					"Manfiy qiymat: %s", num(v))
			case upper > 0 && v > upper:
				c.add(RuleRange, Critical, ptr(r), ptr(y), cell, map[string]any{"value": v, "max": upper},
					"%s birligida qiymat %s dan oshmasligi kerak: %s", c.ind.Unit, num(upper), num(v))
			default:
				continue
			}
			delete(c.v, k)
		}
	}
}

func (c *checker) integers() {
	if !c.ind.isCount() {
		return
	}
	var cells []Cell
	for _, y := range c.years {
		for _, cell := range c.row(y) {
			if cell.Value != math.Trunc(cell.Value) {
				cells = append(cells, cell)
			}
		}
	}
	if len(cells) > 0 {
		c.add(RuleInteger, Warning, nil, nil, cells, nil, "%q birligida %d ta kasr qiymat bor", c.ind.Unit, len(cells))
	}
}

func (c *checker) row(year int) []Cell {
	out := make([]Cell, 0, len(c.sc.Regions))
	for _, r := range c.sc.Regions {
		if v, ok := c.v[Key{r, year}]; ok {
			out = append(out, Cell{r, year, v})
		}
	}
	return out
}

// identical — VR-11. Ketma-ket emas, barcha yillar bitta muammoga yig'iladi.
func (c *checker) identical() {
	var cells []Cell
	var years []int
	zero := true
	for _, y := range c.years {
		row := c.row(y)
		if len(row) < minRegions {
			continue
		}
		same := true
		for _, x := range row[1:] {
			same = same && x.Value == row[0].Value
		}
		if same {
			cells = append(cells, row...)
			years = append(years, y)
			zero = zero && row[0].Value == 0
		}
	}
	if len(years) == 0 {
		return
	}
	why := "respublika qiymati ko'chirilgan bo'lishi mumkin"
	if zero {
		why = "hammasi nol — ma'lumot yo'qligi nol deb yozilgan bo'lishi mumkin"
	}
	c.add(RuleIdentical, Error, nil, nil, cells, map[string]any{"years": years, "zero": zero},
		"%s: barcha hududda bir xil qiymat (%s)", joinYears(years), why)
}

// coverage — VR-10 va VR-12.
func (c *checker) coverage() {
	expected := len(c.sc.Regions) * (c.sc.LastYear - c.sc.FirstYear + 1)
	present := 0
	for _, y := range c.years {
		row := c.row(y)
		if y >= c.sc.FirstYear && y <= c.sc.LastYear {
			present += len(row)
		}
		if len(row) == 0 || len(row) == len(c.sc.Regions) {
			continue
		}
		have := map[int]bool{}
		for _, x := range row {
			have[x.Region] = true
		}
		var missing []int
		for _, r := range c.sc.Regions {
			if !have[r] {
				missing = append(missing, r)
			}
		}
		is := Issue{Rule: RuleCoverage, Severity: Error, Indicator: c.ind.Code, Year: ptr(y),
			Message: fmt.Sprintf("%d-yil: %d ta hududdan %d tasida qiymat yo'q", y, len(c.sc.Regions), len(missing)),
			Details: map[string]any{"missing": missing}}
		is.Fingerprint = fingerprint(is, fmt.Sprint(missing))
		c.issues = append(c.issues, is)
	}
	if expected == 0 {
		return
	}
	if share := 1 - float64(present)/float64(expected); share > maxMissingShare {
		is := Issue{Rule: RuleComplete, Severity: Warning, Indicator: c.ind.Code,
			Message: fmt.Sprintf("%d–%d davrida qiymatlarning %.1f%% i yetishmaydi (chegara 10%%)",
				c.sc.FirstYear, c.sc.LastYear, share*100),
			Details: map[string]any{"missing_share": share, "missing": expected - present, "expected": expected}}
		is.Fingerprint = fingerprint(is, strconv.Itoa(present), strconv.Itoa(expected))
		c.issues = append(c.issues, is)
	}
}

// dynamics — VR-13, VR-08, VR-07 (shu tartibda: kattaroq sabab topilsa, kichigi takrorlanmaydi).
func (c *checker) dynamics() {
	skip := map[int]bool{} // oldingi yil bilan solishtirib bo'lmaydigan yillar
	median := map[int]float64{}
	prevOf := map[int]int{}
	prev := 0
	for _, y := range c.years {
		if prev == 0 || y-prev > 3 {
			prev, skip[y] = y, true
			continue
		}
		var ratios []float64
		for _, r := range c.sc.Regions {
			a, ok1 := c.v[Key{r, prev}]
			b, ok2 := c.v[Key{r, y}]
			if ok1 && ok2 && a > 0 && b > 0 {
				ratios = append(ratios, b/a)
			}
		}
		if len(ratios) < minRegions {
			prev, skip[y] = y, true
			continue
		}
		m := medianOf(ratios)
		f := math.Max(m, 1/m)
		if f >= scaleError {
			sev := Error
			if f >= scaleCritical {
				sev = Critical
			}
			c.add(RuleScale, sev, nil, ptr(y), c.row(y), map[string]any{"median_ratio": m, "previous_year": prev},
				"%d-yilda barcha hududlar medianasi %d-yilga nisbatan %s marta %s", y, prev, num(math.Round(f*10)/10), direction(m))
			skip[y] = true
			if sev == Critical {
				for _, r := range c.sc.Regions {
					delete(c.v, Key{r, y})
				}
				continue // keyingi yil oxirgi ishonchli yil bilan solishtiriladi
			}
		}
		median[y], prevOf[y] = m, prev
		prev = y
	}

	spike := map[Key]bool{}
	for _, y := range c.years {
		if skip[y] || skip[y+1] {
			continue
		}
		for _, r := range c.sc.Regions {
			a, ok1 := c.v[Key{r, y - 1}]
			x, ok2 := c.v[Key{r, y}]
			b, ok3 := c.v[Key{r, y + 1}]
			if !ok1 || !ok2 || !ok3 || a <= 0 || x <= 0 || b <= 0 || c.small(a, x) {
				continue
			}
			if math.Max(a/b, b/a) > neighbourFactor {
				continue
			}
			base := math.Sqrt(a * b)
			if f := math.Max(x/base, base/x); f > jumpFactor {
				spike[Key{r, y}] = true
				c.add(RuleSpike, Error, ptr(r), ptr(y), []Cell{{r, y, x}},
					map[string]any{"value": x, "previous": a, "next": b},
					"%s qiymati qo'shni yillardan (%s va %s) %.1f marta farq qiladi", num(x), num(a), num(b), f)
			}
		}
	}

	for _, y := range c.years {
		if skip[y] {
			continue
		}
		p := prevOf[y]
		var cells []Cell
		var items []map[string]any
		for _, r := range c.sc.Regions {
			a, ok1 := c.v[Key{r, p}]
			x, ok2 := c.v[Key{r, y}]
			if !ok1 || !ok2 || a <= 0 || x <= 0 || c.small(a, x) || spike[Key{r, y}] || spike[Key{r, p}] {
				continue
			}
			rel := x / a / median[y]
			if math.Max(rel, 1/rel) > jumpFactor {
				cells = append(cells, Cell{r, y, x})
				items = append(items, map[string]any{"region": r, "previous": a, "value": x, "ratio": x / a})
			}
		}
		if len(cells) > 0 {
			c.add(RuleJump, Warning, single(cells), ptr(y), cells, map[string]any{"cells": items, "median_ratio": median[y], "previous_year": p},
				"%d-yilda %d ta hududda %d-yilga nisbatan keskin sakrash", y, len(cells), p)
		}
	}
}

func single(cells []Cell) *int {
	if len(cells) == 1 {
		return ptr(cells[0].Region)
	}
	return nil
}

func (c *checker) small(a, b float64) bool {
	return c.ind.isCount() && math.Max(a, b) < minCount
}

func direction(m float64) string {
	if m > 1 {
		return "oshgan"
	}
	return "kamaygan"
}

func medianOf(v []float64) float64 {
	s := slices.Clone(v)
	sort.Float64s(s)
	n := len(s)
	if n%2 == 1 {
		return s[n/2]
	}
	return (s[n/2-1] + s[n/2]) / 2
}

func num(v float64) string { return strconv.FormatFloat(v, 'f', -1, 64) }

func joinYears(ys []int) string {
	var parts []string
	for i := 0; i < len(ys); {
		j := i
		for j+1 < len(ys) && ys[j+1] == ys[j]+1 {
			j++
		}
		if j > i {
			parts = append(parts, fmt.Sprintf("%d–%d", ys[i], ys[j]))
		} else {
			parts = append(parts, strconv.Itoa(ys[i]))
		}
		i = j + 1
	}
	return strings.Join(parts, ", ")
}
