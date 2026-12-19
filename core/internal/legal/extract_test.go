package legal

import (
	"encoding/csv"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
)

const dataDir = "../../../data"

func extractor(t testing.TB) *Extractor {
	t.Helper()
	r, err := ReadRegistry(dataDir)
	if err != nil {
		t.Fatal(err)
	}
	return NewExtractor(r)
}

// due oltin to'plamdagi «+2m», «+14d» yozuvini sanaga aylantiradi.
func due(s, adopted string) string {
	if !strings.HasPrefix(s, "+") {
		return s
	}
	t, _ := time.Parse(time.DateOnly, adopted)
	n, _ := strconv.Atoi(s[1 : len(s)-1])
	if s[len(s)-1] == 'm' {
		return t.AddDate(0, n, 0).Format(time.DateOnly)
	}
	return t.AddDate(0, 0, n).Format(time.DateOnly)
}

func codes(es []Executor, lead bool) string {
	var out []string
	for _, e := range es {
		if e.Lead == lead {
			c := e.Code
			if c == "" {
				c = "?"
			}
			if !slices.Contains(out, c) {
				out = append(out, c)
			}
		}
	}
	slices.Sort(out)
	return strings.Join(out, " ")
}

func sorted(s string) string {
	f := strings.Fields(s)
	slices.Sort(f)
	return strings.Join(f, " ")
}

// TestGold ajratgichni qo'lda belgilangan topshiriqlar bilan solishtiradi. Belgilash ajratgich
// natijasi ko'rilmasdan bajarilgan (testdata/gold.csv).
func TestGold(t *testing.T) {
	f, err := os.Open("testdata/gold.csv")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	rows, err := csv.NewReader(f).ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	gold := map[string]map[int64][]string{}
	for _, r := range rows[1:] {
		if gold[r[0]] == nil {
			gold[r[0]] = map[int64][]string{}
		}
		id, _ := strconv.ParseInt(r[1], 10, 64)
		gold[r[0]][-id] = r[2:]
	}
	x := extractor(t)
	var want, found, hit, lead, co, date int
	for doc, marks := range gold {
		d, err := ReadDocument(filepath.Join(dataDir, "legal", "documents", doc+".json"))
		if err != nil {
			t.Fatal(err)
		}
		want += len(marks)
		seen := map[int64]bool{}
		for _, task := range x.Extract(d) {
			found++
			p := d.Paragraphs[task.Paragraph]
			m, ok := marks[p.LexID]
			if !ok {
				t.Logf("ORTIQCHA %s %s: %.160s", doc, task.Clause, p.Text)
				continue
			}
			hit++
			seen[p.LexID] = true
			if got := codes(task.Executors, true); got == sorted(m[0]) {
				lead++
			} else {
				t.Logf("IJROCHI %s %s: %q, kutilgan %q", doc, task.Clause, got, m[0])
			}
			if got := codes(task.Executors, false); got == sorted(m[1]) {
				co++
			} else {
				t.Logf("HAMKOR %s %s: %q, kutilgan %q", doc, task.Clause, got, m[1])
			}
			got := ""
			if task.Deadline != nil {
				if got = task.Deadline.Date; got == "" {
					got = task.Deadline.Kind
				}
			}
			if got == due(m[2], d.Adopted) {
				date++
			} else {
				t.Logf("MUDDAT %s %s: %q, kutilgan %q", doc, task.Clause, got, due(m[2], d.Adopted))
			}
		}
		for _, p := range d.Paragraphs {
			if _, ok := marks[p.LexID]; ok && !seen[p.LexID] {
				t.Logf("TOPILMADI %s: %.160s", doc, p.Text)
			}
		}
	}
	pct := func(a, b int) string { return fmt.Sprintf("%d/%d (%.0f%%)", a, b, 100*float64(a)/float64(b)) }
	// Chegaralar hozirgi natijadan biroz past: qoida o'zgarganda sezilarli yomonlashuv testni yiqitadi.
	for _, c := range []struct {
		name  string
		a, b  int
		least float64
	}{{"aniqlik", hit, found, 0.95}, {"to'liqlik", hit, want, 0.90}, {"ijrochi", lead, hit, 0.95}, {"muddat", date, hit, 0.97}} {
		if float64(c.a) < c.least*float64(c.b) {
			t.Errorf("%s %d/%d, kamida %.0f%% kutilgan", c.name, c.a, c.b, 100*c.least)
		}
	}
	t.Logf("aniqlik %s, to'liqlik %s, ijrochi %s, hamkor %s, muddat %s",
		pct(hit, found), pct(hit, want), pct(lead, hit), pct(co, hit), pct(date, hit))
}

func single(t *testing.T, adopted string, ps ...string) []Task {
	t.Helper()
	d := &Document{Title: "Xorazm viloyatini rivojlantirish to'g'risida", Adopted: adopted}
	for i, p := range ps {
		d.Paragraphs = append(d.Paragraphs, Paragraph{LexID: int64(-i - 1), Text: p})
	}
	return extractor(t).Extract(d)
}

func TestDeadlines(t *testing.T) {
	for text, want := range map[string]string{
		"ikki oy muddatda 2027-yil yakuniga qadar mo'ljallangan dasturni": "2027-02-28",
		"2027-yil 1-martga qadar rejani":                                  "2027-03-01",
		"2027-yil yakuniga qadar rejani":                                  "2027-12-31",
		"bir hafta muddatda rejani":                                       "2027-01-07",
		"2026 — 2028-yillarda rejani":                                     "2028-12-31",
		"2027-yil II chorakda rejani":                                     "2027-06-30",
		"2025-yil 1-martga qadar bajarilgan ishlar yuzasidan rejani":      "",
		"2028-yil 1-yanvardan boshlab rejani":                             "",
		"o'n kun muddatda rejani":                                         "2027-01-10",
	} {
		got := single(t, "2026-12-31", "1. Moliya. Iqtisodiyot va moliya vazirligi "+text+" tasdiqlasin.")
		if len(got) != 1 {
			t.Errorf("%q: %d topshiriq", text, len(got))
			continue
		}
		date := ""
		if got[0].Deadline != nil {
			date = got[0].Deadline.Date
		}
		if date != want {
			t.Errorf("%q: %q, kutilgan %q", text, date, want)
		}
	}
}

func TestStructure(t *testing.T) {
	got := single(t, "2026-12-01",
		"1. Maqsadlar 1-ilovaga muvofiq tasdiqlansin.",
		"2. Xorazm viloyati hokimligi Bandlik vazirligi bilan birgalikda:",
		"(a) bir oy muddatda mahalliy budjet mablag'lari hisobidan maktablarni ta'mirlasin;",
		"(b) har chorakda natijani e'lon qilib borsin.",
		"3. Iqtisodiyot va moliya vazirligining taklifi ma'qullansin.",
		"4. Sog'liqni saqlash vazirligi va viloyatlar hokimliklari shifoxonalarni jihozlasin.")
	if len(got) != 3 {
		t.Fatalf("%d topshiriq: %+v", len(got), got)
	}
	a := got[0]
	if a.Clause != "2(a)" || codes(a.Executors, true) != "h-1733" || len(a.Executors) != 2 || a.Direction != "TI" ||
		a.Funding != "mahalliy budjet mablag'lari hisobidan" || !slices.Equal(a.Regions, []int{1733}) {
		t.Errorf("2(a): %+v", a)
	}
	if b := got[1]; b.Deadline == nil || b.Deadline.Kind != "recurring" || b.Deadline.Date != "" {
		t.Errorf("2(b): %+v", b.Deadline)
	}
	if c := got[2]; codes(c.Executors, true) != "h-all sogliq" || c.AllRegions {
		t.Errorf("4: %+v", c)
	}
}

func TestFunding(t *testing.T) {
	for text, want := range map[string]string{
		"xarajatlar Agentlik faoliyatiga ko'maklashish jamg'armasi mablag'lari hisobidan amalga oshirilsin.":               "Agentlik faoliyatiga ko'maklashish jamg'armasi mablag'lari hisobidan",
		"loyihasini Kambag'allikni qisqartirish davlat maqsadli jamg'armasi mablag'lari hisobidan moliyalashtirsin":        "Kambag'allikni qisqartirish davlat maqsadli jamg'armasi mablag'lari hisobidan",
		"konsullik yig'imlarini qoplash hisobidan, shuningdek, 2027-yilda Davlat budjeti mablag'lari hisobidan ajratilsin": "Davlat budjeti mablag'lari hisobidan",
		"xarajatlarning o'rnini qoplash hisobidan": "",
		"chora ko'rsin": "",
	} {
		if got := findFunding(text); got != want {
			t.Errorf("%q\n  olindi:  %q\n  kutildi: %q", text, got, want)
		}
	}
}
