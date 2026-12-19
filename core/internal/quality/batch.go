package quality

import (
	"fmt"
	"math"
	"slices"
	"sort"
	"strconv"
	"strings"
)

// Row — manbadan yoki operatordan kelgan, hali tekshirilmagan qator.
type Row struct {
	Region string
	Year   int
	Value  string // bo'sh — qiymat yo'q
}

// Stored — bazadagi joriy qiymat.
type Stored struct {
	Value  float64
	Manual bool
}

// Batch — bitta indikator uchun kiritilayotgan to'plam.
type Batch struct {
	Rows     []Row
	National map[int]float64 // manbadagi respublika qiymatlari (bo'lsa)
	Manual   bool            // operator kiritgan: manba qiymatidan ustun
	MaxYear  int
}

// Counts — yuklash natijasi.
type Counts struct {
	Read        int `json:"read"`
	Inserted    int `json:"inserted"`
	Updated     int `json:"updated"`
	Unchanged   int `json:"unchanged"`
	Protected   int `json:"protected"` // qo'lda kiritilgani uchun o'zgartirilmagan
	Rejected    int `json:"rejected"`
	Quarantined int `json:"quarantined"`
}

// Plan — bazaga nima yozilishi. Finding.Pending — karantinga tushgan qiymatlar.
type Plan struct {
	Write    []Cell
	Counts   Counts
	Findings []Finding
}

type Finding struct {
	Issue
	Pending []Cell
}

// Critical — kritik topilma bormi.
func (p Plan) Critical() bool {
	return slices.ContainsFunc(p.Findings, func(f Finding) bool { return f.Severity == Critical })
}

// PlanBatch to'plamni bazaga yozishdan oldin tekshiradi. Yaroqsiz qatorlar rad etiladi, kritik
// qoidaga tushgan qiymatlar karantinga ajratiladi, qolganlari yozishga tayyorlanadi.
func PlanBatch(ind Indicator, current map[Key]Stored, b Batch, sc Scope) Plan {
	var p Plan
	p.Counts.Read = len(b.Rows)
	incoming := map[Key]float64{}
	conflict := map[Key][]float64{}
	unknown := map[string]bool{} // noma'lum hudud kodi bir marta xabar qilinadi, har yili uchun emas
	reject := func(rule string, row Row, format string, args ...any) {
		p.Counts.Rejected++
		is := Issue{Rule: rule, Severity: Error, Indicator: ind.Code, Message: fmt.Sprintf(format, args...),
			Details: map[string]any{"region": row.Region, "year": row.Year, "value": clip(row.Value)}}
		is.Fingerprint = fingerprint(is, row.Region, strconv.Itoa(row.Year), row.Value)
		p.Findings = append(p.Findings, Finding{Issue: is})
	}
	for _, row := range b.Rows {
		region, err := strconv.Atoi(row.Region)
		if err != nil || !slices.Contains(sc.Regions, region) {
			if unknown[row.Region] {
				p.Counts.Rejected++
				continue
			}
			unknown[row.Region] = true
			reject(RuleRegion, Row{Region: row.Region}, "Hudud kodi reyestrda yo'q: %q", clip(row.Region))
			continue
		}
		if row.Year < 1990 || row.Year > b.MaxYear {
			reject(RuleYear, row, "Yil 1990–%d oralig'ida bo'lishi kerak: %d", b.MaxYear, row.Year)
			continue
		}
		v, ok := ParseNumber(row.Value)
		if !ok {
			reject(RuleNumber, row, "Qiymat son emas: %q", clip(row.Value))
			continue
		}
		k := Key{region, row.Year}
		if old, dup := incoming[k]; dup && old != v {
			if len(conflict[k]) == 0 {
				conflict[k] = []float64{old}
			}
			conflict[k] = append(conflict[k], v)
			continue
		}
		incoming[k] = v
	}
	for _, k := range sortedKeys(conflict) {
		delete(incoming, k)
		p.Counts.Rejected += len(conflict[k])
		is := Issue{Rule: RuleDuplicate, Severity: Critical, Indicator: ind.Code, Region: ptr(k.Region), Year: ptr(k.Year),
			Message: fmt.Sprintf("Bir katak uchun zid qiymatlar: %v", conflict[k]), Details: map[string]any{"values": conflict[k]}}
		is.Fingerprint = fingerprint(is, fmt.Sprint(conflict[k]))
		p.Findings = append(p.Findings, Finding{Issue: is})
	}

	merged := make(map[Key]float64, len(current)+len(incoming))
	for k, s := range current {
		merged[k] = s.Value
	}
	changed := map[Key]bool{}
	touchedYear := map[int]bool{}
	var revised []Cell
	maxShift := 0.0
	for _, k := range sortedKeys(incoming) {
		v := incoming[k]
		old, exists := current[k]
		switch {
		case !b.Manual && exists && old.Manual:
			p.Counts.Protected++
			delete(incoming, k)
			continue
		case exists && equal(old.Value, v):
			p.Counts.Unchanged++
			if !b.Manual || old.Manual {
				delete(incoming, k)
			}
			continue
		}
		merged[k], changed[k], touchedYear[k.Year] = v, true, true
		if exists && !b.Manual {
			if d := Shift(old.Value, v); d > revisionShare {
				revised = append(revised, Cell{k.Region, k.Year, v})
				maxShift = math.Max(maxShift, d)
			}
		}
	}

	quarantined := map[Key]bool{}
	for _, is := range Check(ind, merged, sc) {
		switch is.Rule {
		case RuleComplete:
			continue // butun indikatorga tegishli, to'liq skanerlashda tekshiriladi
		case RuleCoverage:
			if !touchedYear[*is.Year] {
				continue
			}
		default:
			if !slices.ContainsFunc(is.Cells, func(c Cell) bool { return changed[Key{c.Region, c.Year}] }) {
				continue
			}
		}
		f := Finding{Issue: is}
		if is.Severity == Critical {
			for _, c := range is.Cells {
				if k := (Key{c.Region, c.Year}); changed[k] && !quarantined[k] {
					quarantined[k] = true
					f.Pending = append(f.Pending, c)
				}
			}
		}
		p.Findings = append(p.Findings, f)
	}
	if len(revised) > 0 {
		is := Issue{Rule: RuleRevision, Severity: Warning, Indicator: ind.Code, Cells: revised,
			Message: fmt.Sprintf("Manba ilgari e'lon qilingan %d ta qiymatni qayta ko'rib chiqqan (eng katta farq %.0f%%)",
				len(revised), maxShift*100),
			Details: map[string]any{"count": len(revised), "max_shift": maxShift}}
		is.Fingerprint = fingerprint(is)
		p.Findings = append(p.Findings, Finding{Issue: is})
	}
	if f := checkTotals(ind, merged, b.National, touchedYear, sc); f != nil {
		p.Findings = append(p.Findings, *f)
	}

	for _, k := range sortedKeys(incoming) {
		if quarantined[k] {
			p.Counts.Quarantined++
			continue
		}
		p.Write = append(p.Write, Cell{k.Region, k.Year, incoming[k]})
		if !changed[k] {
			continue // qiymat bir xil, faqat manbasi qo'lda kiritilganga o'zgaradi
		}
		if _, exists := current[k]; exists {
			p.Counts.Updated++
		} else {
			p.Counts.Inserted++
		}
	}
	return p
}

// checkTotals — VR-16: sanoq birliklarida hududlar yig'indisi respublika qiymatiga teng bo'lishi kerak.
func checkTotals(ind Indicator, v map[Key]float64, national map[int]float64, touched map[int]bool, sc Scope) *Finding {
	if !ind.isCount() {
		return nil
	}
	var items []map[string]any
	var years []int
	var sig []string
	for _, y := range sortedInts(touched) {
		total, ok := national[y]
		if !ok || total <= 0 {
			continue
		}
		sum, n := 0.0, 0
		for _, r := range sc.Regions {
			if x, ok := v[Key{r, y}]; ok {
				sum += x
				n++
			}
		}
		if n == len(sc.Regions) && math.Abs(sum-total) > math.Max(totalTolerance*total, 5) {
			years = append(years, y)
			items = append(items, map[string]any{"year": y, "sum": sum, "national": total})
			sig = append(sig, fmt.Sprintf("%d:%v:%v", y, sum, total))
		}
	}
	if len(years) == 0 {
		return nil
	}
	is := Issue{Rule: RuleTotal, Severity: Warning, Indicator: ind.Code,
		Message: fmt.Sprintf("%s: hududlar yig'indisi respublika qiymatiga mos emas", joinYears(years)),
		Details: map[string]any{"years": items}}
	is.Fingerprint = fingerprint(is, sig...)
	return &Finding{Issue: is}
}

// ParseNumber sonni o'qiydi: o'nlik vergul va minglik bo'shliqlarga ruxsat beriladi.
func ParseNumber(s string) (float64, bool) {
	s = strings.NewReplacer(" ", "", "\u00a0", "", "\u202f", "").Replace(strings.TrimSpace(s))
	if strings.Count(s, ",") == 1 && !strings.Contains(s, ".") {
		s = strings.Replace(s, ",", ".", 1)
	}
	v, err := strconv.ParseFloat(s, 64)
	if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
		return 0, false
	}
	return v, true
}

// Shift — qiymatning nisbiy o'zgarishi; noldan o'zgarish 100% deb olinadi.
func Shift(old, v float64) float64 {
	if old == 0 {
		if v == 0 {
			return 0
		}
		return 1
	}
	return math.Abs(v-old) / math.Abs(old)
}

func equal(a, b float64) bool {
	return math.Abs(a-b) <= 1e-9*math.Max(1, math.Abs(a))
}

func clip(s string) string {
	if r := []rune(s); len(r) > 60 {
		return string(r[:60]) + "…"
	}
	return s
}

func sortedKeys[V any](m map[Key]V) []Key {
	out := make([]Key, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Year != out[j].Year {
			return out[i].Year < out[j].Year
		}
		return out[i].Region < out[j].Region
	})
	return out
}

func sortedInts(m map[int]bool) []int {
	out := make([]int, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Ints(out)
	return out
}
