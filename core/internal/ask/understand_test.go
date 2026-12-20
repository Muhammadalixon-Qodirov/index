package ask

import (
	"encoding/csv"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/Muhammadalixon-Qodirov/index/core/internal/testdb"
)

func table(t *testing.T, path string) []map[string]string {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	in := csv.NewReader(f)
	if filepath.Base(path) == "questions.csv" {
		in.Comma, in.LazyQuotes = '|', true
	}
	rows, err := in.ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	out := make([]map[string]string, 0, len(rows))
	for _, r := range rows[1:] {
		m := map[string]string{}
		for i, h := range rows[0] {
			m[h] = r[i]
		}
		out = append(out, m)
	}
	return out
}

func testReader(t *testing.T) *Reader {
	t.Helper()
	dir := testdb.DataDir()
	var c Catalog
	for _, r := range table(t, filepath.Join(dir, "districts.csv")) {
		code, _ := strconv.Atoi(r["code"])
		region, _ := strconv.Atoi(r["region"])
		c.Districts = append(c.Districts, Place{Code: code, Region: region, City: r["is_city"] == "1" || r["is_city"] == "true",
			Names: []string{r["name_uz"], r["name_ru"], r["name_en"]}})
	}
	other := map[string]map[string]string{}
	for _, r := range table(t, filepath.Join(dir, "siat_bindings.csv")) {
		other[r["indicator"]] = r
	}
	for _, r := range table(t, filepath.Join(dir, "indicators.csv")) {
		if r["status"] != "active" {
			continue
		}
		c.Indicators = append(c.Indicators, Indicator{Code: r["code"], Direction: r["direction"], Orientation: r["orientation"],
			Names: []string{r["name_uz"], other[r["code"]]["name_ru"], other[r["code"]]["name_en"]}})
	}
	return NewReader(c, 2024)
}

// same javob uchun muhim maydonlarni solishtiradi; indikator ustunida bir nechta to'g'ri variant bo'lishi mumkin.
func same(q Query, r map[string]string) bool {
	var regions []string
	for _, x := range q.Regions {
		regions = append(regions, strconv.Itoa(x))
	}
	want := strings.Split(r["regions"], ",")
	if r["regions"] == "" {
		want = nil
	}
	slices.Sort(regions)
	slices.Sort(want)
	year := ""
	if q.Year != 0 {
		year = strconv.Itoa(q.Year)
	}
	return string(q.Topic) == r["topic"] && slices.Equal(regions, want) && q.Direction == r["direction"] &&
		(q.Indicator == r["indicator"] || q.Indicator != "" && slices.Contains(strings.Split(r["indicator"], ","), q.Indicator)) &&
		year == r["year"] && q.Order == r["order"] && q.Term == r["term"]
}

// TestQuestions qoidalarning o'zi (modelsiz) nechta savolni to'g'ri tushunishini o'lchaydi.
func TestQuestions(t *testing.T) {
	reader := testReader(t)
	least := map[string]int{"dev": 64, "test": 36}
	right, total := map[string]int{}, map[string]int{}
	for _, r := range table(t, "testdata/questions.csv") {
		if only := os.Getenv("ASK_SPLIT"); only != "" && only != r["split"] {
			continue
		}
		total[r["split"]]++
		u := reader.Read(r["question"], nil, 0)
		if u.Final && !same(u.Query, r) {
			t.Logf("modelsiz noto'g'ri: %q", r["question"])
		}
		if same(u.Query, r) {
			right[r["split"]]++
			continue
		}
		t.Logf("%s: %q → %+v (ishonch %v)", r["split"], r["question"], u.Query, u.Sure)
	}
	for split, n := range total {
		t.Logf("%s: %d/%d", split, right[split], n)
		if right[split] < least[split] {
			t.Errorf("%s: kamida %d kutilgan", split, least[split])
		}
	}
}

// TestCompound ko'p qismli savol modelga, sodda savol qoidalarga borishini tekshiradi.
func TestCompound(t *testing.T) {
	reader := testReader(t)
	for q, simple := range map[string]bool{
		"Xorazmning zaif tomonlari nima?":                           true,
		"Samarqand va Buxoroni solishtir":                           true,
		"Ichimlik suvi bo'yicha qanday topshiriqlar bor?":           true,
		"Qaysi tumanda ishsizlik eng yuqori?":                       true,
		"What are the weak points of Khorezm?":                      true,
		"Eng kambag'al viloyatga qanday topshiriqlar berilgan?":     false,
		"Eng kambag'al viloyatning zaif tomonlari nima?":            false,
		"Buxoroda ishsizlik bilan internet qanday?":                 false,
		"Qaysi tumanda ishsizlik yuqori va u yerda ish haqi qancha": false,
		"Xorazm va Navoiyni solishtir, zaif tomonlarini ham ayt":    false,
		"Toshkentda dollar kursi qancha va ishsizlik qanday?":       false,
	} {
		if u := reader.Read(q, nil, 0); u.Final != simple {
			t.Errorf("%q: modelsiz=%v, kutilgan %v (%+v)", q, u.Final, simple, u.Query)
		}
	}
}
