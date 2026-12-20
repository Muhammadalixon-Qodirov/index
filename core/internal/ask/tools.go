package ask

import (
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// maxSteps — bitta savolga ko'pi bilan shuncha vosita birga ishlatiladi.
const maxSteps = 5

// args — barcha vositalarning argumentlari. Har bir vosita o'ziga keragini ishlatadi.
type args struct {
	Region    string   `json:"region"`
	Regions   []string `json:"regions"`
	Direction string   `json:"direction"`
	Indicator string   `json:"indicator"`
	District  string   `json:"district"`
	Metric    string   `json:"metric"`
	Order     string   `json:"order"`
	Side      string   `json:"side"`
	Term      string   `json:"term"`
	Words     string   `json:"words"`
	Year      int      `json:"year"`
	From      int      `json:"from_year"`
	Recent    bool     `json:"recent"`
}

type object = map[string]any

func oneOf(values []string, about string) object {
	return object{"type": "string", "enum": values, "description": about}
}

// planTool modelga beriladigan yagona funksiya: qadamlar ro'yxati. Ko'rsatkichlar reyestri yuborilmaydi:
// model nomini o'zbekcha yozadi, kodini tizim o'zi topadi.
func planTool(f *facts) json.RawMessage {
	places, dirs, metrics, words := []string{}, []string{}, []string{}, []string{}
	for _, r := range f.regions {
		places = append(places, r.slug)
	}
	places = append(places, "$1", "$1.2", "$1.3", "$1.last", "$2", "$2.2", "$2.3", "$3")
	for _, d := range f.directions {
		dirs = append(dirs, d.code)
	}
	for _, m := range metricStems {
		metrics = append(metrics, strings.ToLower(m.code))
	}
	for t := range about {
		words = append(words, t)
	}
	slices.Sort(words)
	b, _ := json.Marshal([]object{{"type": "function", "function": object{"name": "run", "description": "Run the plan",
		"parameters": object{"type": "object", "required": []string{"steps"}, "properties": object{"steps": object{"type": "array",
			"items": object{"type": "object", "required": []string{"tool"}, "properties": object{
				"tool": oneOf(tools, "Tool"), "region": oneOf(places, "Region or reference"),
				"regions":   object{"type": "array", "items": object{"type": "string"}, "description": "2-5 regions or references"},
				"direction": oneOf(dirs, "Direction code"), "indicator": object{"type": "string", "description": "Statistic name in Uzbek Latin"},
				"district": object{"type": "string"}, "metric": oneOf(metrics, "District statistic"),
				"order": oneOf([]string{"high", "low"}, "high: largest number first"), "side": oneOf([]string{"weak", "strong"}, "Side"),
				"year": object{"type": "integer"}, "from_year": object{"type": "integer"}, "words": object{"type": "string"},
				"recent": object{"type": "boolean"}, "term": oneOf(words, "Term")}}}}}}}})
	return b
}

var tools = []string{"region_profile", "ranking", "indicator_value", "national_value", "compare_regions", "trend", "strengths_weaknesses",
	"inequality", "district", "district_ranking", "documents", "forecast", "risk_zones", "explain", "not_available"}

// instructions modelning vazifasi: reja tuzish. Javob matni va raqamlar undan so'ralmaydi.
func instructions(f *facts) string {
	var b strings.Builder
	fmt.Fprintf(&b, `You plan answers for INDEX, a statistics system on social conditions in the 14 regions of Uzbekistan, %d-%d. Questions are in Uzbek (Latin or Cyrillic, colloquial, with typos), Russian or English.
Call run with 1 to %d steps that together answer EVERY part of the question, and nothing that was not asked. One simple question is one step.
TOOLS (arguments; ? optional)
region_profile(region, direction?, year?): overall score and rank of one region, or its score in a direction
ranking(order, indicator? or direction?, regions?, year?): which regions are highest or lowest, in the country or among the named regions
indicator_value(region, indicator, year?): one statistic in one region, also how many people it affects
national_value(indicator, year?): one statistic for the whole country; also "Jini", "Detsil"
compare_regions(regions, indicator? or direction?, year?): regions side by side, difference, ratio
trend(region?, indicator? or direction?, from_year?, year?, order?): change over the years; without region, which rose or fell most
strengths_weaknesses(region, side, year?): strong or weak sides, problems, why the score is low, what to do
inequality(from_year?, year?): gap between regions, ITI index
district(district, metric?): one district or town
district_ranking(metric, order, region?): highest or lowest districts
documents(words, region?, recent?): laws, decrees, government assignments; words: 1-4 subject keywords in Uzbek Latin, may be empty if only the region matters
forecast(region?, direction?, year?): future values
risk_zones(region?, direction?)
explain(term): hithi, iti, clusters (K1-K4), goalposts (P5/P95), method, sources, compass, directions, affected (people affected), assistant (who you are)
not_available(): weather, politics, exchange rates, other countries, personal requests, anything else
RULES
- "$1" as region means the first region in the result of step 1, "$1.2" the second, "$1.last" the last. As district, "$1" is the first district. Use it when a later part is about a region that an earlier step finds. Never guess the region.
- If the question names a region (also "I am the governor of X"), use that region everywhere; use "$" only for a region described by a statistic ("the poorest region").
- If regions are described by one statistic and the question asks about another, the first step ranks by the describing one («qashshoq», «kambag'al» = poverty), later steps use "$".
- The overall score (HITHI, general development, "how is the region doing") is not an indicator: leave indicator empty.
- A named statistic (unemployment, wages, poverty, doctors, internet) is an indicator; a broad area (education, health) is a direction. Two statistics need two steps.
- People's income («daromad») is the indicator «aholi jon boshiga umumiy daromad». "Poorest" is the indicator «kambag'allik darajasi» with order high. Worst unemployment, mortality or crime also means order high. Best or worst region overall: ranking without indicator.
- «Farg'ona vodiysi» is three regions: regions=[fargona,andijon,namangan] in ranking or compare_regions, then "$1".
- «Toshkent» without «shahri» or «viloyati» can be either: compare_regions(regions=[toshkent-shahri,toshkent-viloyati]).
- If only one part of the question is outside the system, answer the other parts with their tools and add one not_available step.
- For "last N years" from_year = %d - N. Set year only if the user names one.
EXAMPLES
Eng kambag'al viloyatning zaif tomonlari nima va unga qanday topshiriqlar berilgan? -> ranking(order=high, indicator=kambag'allik darajasi); strengths_weaknesses(region=$1, side=weak); documents(region=$1, words=)
Ishsizlik yuqori uchta hududda ish haqini solishtir -> ranking(order=high, indicator=ishsizlik darajasi); compare_regions(regions=[$1,$1.2,$1.3], indicator=o'rtacha ish haqi)
Xorazm va Navoiyni solishtir, zaif tomonlarini ayt -> compare_regions(regions=[xorazm,navoiy]); strengths_weaknesses(region=xorazm, side=weak); strengths_weaknesses(region=navoiy, side=weak)
Jinoyat eng ko'p hududda ish haqi va bog'cha qamrovi qanday, Samarqand bilan solishtir -> ranking(order=high, indicator=jinoyatlar soni); compare_regions(regions=[$1,samarqand], indicator=o'rtacha ish haqi); compare_regions(regions=[$1,samarqand], indicator=bog'cha qamrovi)
Eng yaxshi va eng yomon hududni solishtir -> ranking(order=high); compare_regions(regions=[$1,$1.last])
Andijonda avval nimaga e'tibor berish kerak va qanday qarorlar bor? -> strengths_weaknesses(region=andijon, side=weak); documents(region=andijon, words=)
DIRECTIONS`, f.run.FirstYear, f.run.LastYear, maxSteps, f.run.LastYear)
	for _, d := range f.directions {
		fmt.Fprintf(&b, " %s %s;", d.code, d.name[0])
	}
	b.WriteString("\nREGIONS")
	for _, r := range f.regions {
		b.WriteString(" " + r.slug)
	}
	return b.String()
}

var personal = regexp.MustCompile(`[^\s@]+@[^\s@]+|\+?\d[\d\s()\-]{5,}\d`)

// mask tashqi xizmatga ketadigan savoldan pochta manzili, telefon va hujjat raqamini olib tashlaydi.
func mask(s string) string {
	return personal.ReplaceAllStringFunc(s, func(x string) string {
		digits := 0
		for _, r := range x {
			if r >= '0' && r <= '9' {
				digits++
			}
		}
		// «2015 2024» — ikki yil, shaxsiy raqam emas.
		if strings.Contains(x, "@") || digits > 8 || digits == 7 || digits == 8 && !strings.ContainsAny(x, " -") {
			return "***"
		}
		return x
	})
}

// previous oldingi savolni qisqa yozadi: «U yerda maktablar-chi?» kabi davomiy savol uchun.
func previous(prev *Query, f *facts, r *Reader) string {
	if prev == nil || prev.Topic == TopicNone || prev.Topic == TopicAbout {
		return ""
	}
	out := []string{string(prev.Topic)}
	for _, p := range f.regions {
		if slices.Contains(prev.Regions, p.code) {
			out = append(out, p.slug)
		}
	}
	for _, i := range r.catalog.Indicators {
		if i.Code == prev.Indicator {
			out = append(out, i.Names[0])
		}
	}
	if _, ok := f.direction(prev.Direction); ok {
		out = append(out, "direction "+prev.Direction)
	}
	if prev.Year >= 1990 && prev.Year <= 2100 {
		out = append(out, itoa(prev.Year))
	}
	return "Previous question was about: " + strings.Join(out, ", ") + ". Use it only if this question refers back to it.\nQuestion: "
}

const overall = "=hithi|umumiy ball|umumiy indeks|hudud indeks|overall|общий балл"

// named ko'rsatkich nomidan reyestr kodini topadi.
func (r *Reader) named(text string) string {
	ws := split(text)
	if code := first(ws, nationalStems); code != "" {
		return code
	}
	if code := first(ws, indicatorStems); code != "" {
		return code
	}
	return r.indicator(ws, false)
}

// faithful reja savolda aytilgan hududlar haqida ekanini tekshiradi: model boshqa hududni tanlab qo'ymasin.
func faithful(steps []step, named []int, f *facts) error {
	used, any := map[string]bool{}, false
	for _, x := range steps {
		one := x.Region
		if x.Tool == "ranking" {
			one = "" // ro'yxatda bitta hudud hisobga olinmaydi
		}
		for _, s := range append([]string{one}, x.Regions...) {
			if s != "" {
				used[s], any = true, true
			}
		}
	}
	for _, code := range named {
		// «Toshkent»ning o'zi shahar ham, viloyat ham bo'lishi mumkin: bittasi yetadi.
		other := map[int]int{cityCode: provinceCode, provinceCode: cityCode}[code]
		if any && !used[f.region(code).slug] && (!slices.Contains(named, other) || !used[f.region(other).slug]) {
			return errors.New("rejada savoldagi hudud yo'q")
		}
	}
	return nil
}

// refer «$1.2» ko'rinishidagi havolani ochadi: 1-qadam natijasidagi 2-hudud yoki tuman.
func refer(s string, done []*Answer, pick func(*Answer) []int) (code int, isRef bool) {
	rest, ok := strings.CutPrefix(s, "$")
	if !ok {
		return 0, false
	}
	at, nth, _ := strings.Cut(rest, ".")
	i, _ := strconv.Atoi(at)
	n, err := strconv.Atoi(nth)
	if err != nil {
		n = 1
	}
	if nth == "last" && i >= 1 && i <= len(done) && done[i-1] != nil {
		n = len(pick(done[i-1]))
	}
	if i > len(done) {
		return 0, false // o'ziga yoki keyingi qadamga havola: hudud ko'rsatilmagan hisoblanadi
	}
	if i < 1 || done[i-1] == nil || n < 1 || n > len(pick(done[i-1])) {
		return 0, true
	}
	return pick(done[i-1])[n-1], true
}

// query vosita chaqiruvini tekshirilgan so'rovga o'giradi. hint — shu savol bo'yicha qoidalar topgani:
// model tashlab ketgan yil va hudud undan olinadi.
func (r *Reader) query(c step, hint Query, question string, f *facts, done []*Answer) (Query, bool) {
	a := c.args
	q := Query{Direction: a.Direction, Year: a.Year, From: a.From, Order: a.Order}
	for _, s := range append([]string{a.Region}, a.Regions...) {
		if code, isRef := refer(s, done, func(x *Answer) []int { return x.regions }); isRef {
			if code == 0 {
				return Query{}, false // oldingi qadam hudud topmadi: hududsiz hisoblanmaydi
			}
			if !slices.Contains(q.Regions, code) {
				q.Regions = append(q.Regions, code)
			}
		}
		for _, p := range f.regions {
			if p.slug == s && !slices.Contains(q.Regions, p.code) {
				q.Regions = append(q.Regions, p.code)
			}
		}
	}
	if q.Year == 0 && q.From == 0 {
		q.Year, q.From = hint.Year, hint.From
	}
	// Model ba'zan umumiy ballni ham ko'rsatkich deb yozadi.
	if a.Indicator != "" && !take(split(a.Indicator), overall) {
		if q.Indicator = r.named(a.Indicator); q.Indicator == "" {
			return Query{}, false // noma'lum ko'rsatkich o'rniga boshqa narsa ko'rsatilmaydi
		}
	}
	switch c.Tool {
	case "region_profile":
		q.Topic = TopicRegion
	case "ranking":
		if q.Topic = TopicRanking; len(q.Regions) > 1 {
			q.Topic = TopicCompare // «vodiyda qayerda eng baland?»: faqat aytilgan hududlar orasida
			break
		}
		q.Regions = nil
	case "indicator_value":
		q.Topic = TopicValue
	case "national_value":
		q.Topic, q.Regions = TopicNational, nil
	case "compare_regions":
		q.Topic = TopicCompare
	case "trend":
		q.Topic = TopicChange
		if len(q.Regions) == 0 && q.Order == "" {
			q.Order = "high"
		}
	case "strengths_weaknesses":
		q.Topic, q.Why, q.Advice = TopicWeak, hint.Why, hint.Advice
		if a.Side == "strong" {
			q.Topic = TopicStrong
		}
	case "inequality":
		q.Topic, q.Direction = TopicInequality, ""
	case "district", "district_ranking":
		q.Topic, q.Metric = TopicDistrict, strings.ToUpper(a.Metric)
		if !slices.ContainsFunc(metricStems, func(e entry) bool { return e.code == q.Metric }) {
			q.Metric = ""
		}
		if c.Tool == "district_ranking" {
			break
		}
		q.District, _ = refer(a.District, done, func(x *Answer) []int { return x.districts })
		for _, suffix := range []string{"", " tumani", " shahri"} {
			if q.District != 0 || strings.HasPrefix(a.District, "$") {
				break
			}
			if q.District = r.district(split(a.District + suffix)); q.District != 0 {
				break
			}
		}
		if q.District == 0 {
			return Query{}, false
		}
		q.Regions = nil
	case "documents":
		q.Topic, q.Recent, q.Words, q.Year = TopicDocuments, a.Recent, searchWords(split(a.Words)), hint.Year
		if q.Words == "" && len(q.Regions) == 0 {
			q.Words = searchWords(split(question))
		}
	case "forecast":
		q.Topic = TopicForecast
	case "risk_zones":
		q.Topic = TopicRisk
	case "explain":
		q = Query{Topic: TopicAbout, Term: a.Term}
	case "not_available":
		q = Query{Topic: TopicNone}
	default:
		return Query{}, false
	}
	if len(q.Regions) == 0 && len(hint.Regions) > 0 && (q.Topic == TopicRegion || q.Topic == TopicWeak || q.Topic == TopicStrong || q.Topic == TopicValue) {
		q.Regions = hint.Regions
	}
	return r.check(q, f.run)
}

// merge bir necha qadam natijasini bitta javobga yig'adi; har bir qism Parts da alohida turadi.
func merge(list []*Answer) *Answer {
	if len(list) == 1 {
		return list[0]
	}
	out := &Answer{Status: list[0].Status, Sources: []Source{}}
	for _, a := range list {
		if a.Status == Answered {
			out.Status = Answered
		}
		out.Parts = append(out.Parts, Part{a.Text, a.Table, a.Quotes, a.Status})
		out.Text = append(out.Text, a.Text...)
		if out.Table == nil {
			out.Table = a.Table
		}
		out.Quotes = append(out.Quotes, a.Quotes...)
		for _, s := range a.Sources {
			if !slices.Contains(out.Sources, s) {
				out.Sources = append(out.Sources, s)
			}
		}
	}
	return out
}
