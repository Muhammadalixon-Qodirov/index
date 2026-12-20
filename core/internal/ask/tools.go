package ask

import (
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"strings"
)

// maxCalls — bitta savolga ko'pi bilan shuncha vosita natijasi birlashtiriladi.
const maxCalls = 3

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

// toolset modelga beriladigan vositalar ro'yxati. Ko'rsatkichlar reyestri yuborilmaydi:
// model nomini o'zbekcha yozadi, kodini tizim o'zi topadi.
func toolset(f *facts) json.RawMessage {
	slugs, dirs, metrics, words := []string{}, []string{}, []string{}, []string{}
	for _, r := range f.regions {
		slugs = append(slugs, r.slug)
	}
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
	number := func(about string) object { return object{"type": "integer", "description": about} }
	region := oneOf(slugs, "Region")
	several := object{"type": "array", "items": oneOf(slugs, "Region"), "description": "Two to five regions"}
	direction := oneOf(dirs, "Direction code")
	indicator := object{"type": "string", "description": "Official statistic name in Uzbek Latin, e.g. «ishsizlik darajasi», «o'rtacha ish haqi», «shifokorlar»"}
	year := number("Only if the user names a year")
	order := oneOf([]string{"high", "low"}, "high: largest number first; low: smallest number first")

	var out []object
	add := func(name, about string, props object, required ...string) {
		if required == nil {
			required = []string{}
		}
		out = append(out, object{"type": "function", "function": object{"name": name, "description": about,
			"parameters": object{"type": "object", "properties": props, "required": required}}})
	}
	add("region_profile", "Overall score, rank and tier of one region, or its score in one direction",
		object{"region": region, "direction": direction, "year": year}, "region")
	add("ranking", "Which regions are highest or lowest: by overall score, by direction, or by one statistic",
		object{"direction": direction, "indicator": indicator, "order": order, "year": year}, "order")
	add("indicator_value", "One statistic in one region, including how many people it affects",
		object{"region": region, "indicator": indicator, "year": year}, "region", "indicator")
	add("national_value", "One statistic for the whole country, also the Gini coefficient («Jini») and decile ratio («Detsil»)",
		object{"indicator": indicator, "year": year}, "indicator")
	add("compare_regions", "Two or more named regions side by side, their difference or ratio",
		object{"regions": several, "direction": direction, "indicator": indicator, "year": year}, "regions")
	add("trend", "Change over the years in one region; without region, which regions rose or fell the most",
		object{"region": region, "direction": direction, "indicator": indicator, "order": order, "from_year": number("First year"), "year": number("Last year")})
	add("strengths_weaknesses", "Strong or weak sides of one region, its problems, why its score is low, what needs attention",
		object{"region": region, "side": oneOf([]string{"weak", "strong"}, "Side"), "year": year}, "region", "side")
	add("inequality", "The gap between regions of the country, ITI index, is the gap shrinking",
		object{"from_year": number("First year"), "year": year})
	add("district", "Statistics of one district or town (tuman, shahar)",
		object{"district": object{"type": "string", "description": "District name in Uzbek Latin"}, "metric": oneOf(metrics, "Statistic")}, "district")
	add("district_ranking", "Which districts are highest or lowest by one statistic",
		object{"metric": oneOf(metrics, "Statistic"), "region": region, "order": order}, "metric", "order")
	add("documents", "Laws, decrees, resolutions and government assignments",
		object{"words": object{"type": "string", "description": "Subject in Uzbek Latin, 1-4 keywords without region names"}, "region": region,
			"recent": object{"type": "boolean", "description": "Only the last month"}}, "words")
	add("forecast", "Future values of the overall score or of a direction", object{"region": region, "direction": direction, "year": year})
	add("risk_zones", "Risk zones", object{"region": region, "direction": direction})
	add("explain", "Meaning of a term: hithi (regional index), iti (equality index), clusters (K1-K4), goalposts (P5, P95), method, sources, compass, directions, "+
		"affected (people affected); assistant: who you are and what you can do, greetings", object{"term": oneOf(words, "Term")}, "term")
	add("not_available", "The question is not about social statistics of Uzbekistan, or no other tool fits", object{})
	b, _ := json.Marshal(out)
	return b
}

// instructions modelning vazifasi. Javob matni va raqamlar undan so'ralmaydi.
func instructions(f *facts) string {
	var b strings.Builder
	fmt.Fprintf(&b, `You route questions for INDEX, a statistics system on social conditions in the 14 regions of Uzbekistan, %d-%d. Questions come in Uzbek (Latin or Cyrillic, often colloquial, with typos), Russian or English.
Pick the tool that answers the question. Call several tools only if the question has several parts. Never answer in text.
- Use indicator when the user names a concrete statistic (unemployment, wages, poverty, doctors, internet); use direction only for a broad area (education, health).
- Income of people («daromad») is the statistic «aholi jon boshiga umumiy daromad».
- "Where is it worst" for unemployment, poverty, mortality or crime means order=high.
- Fill optional arguments only if the question needs them.
- Weather, politics, exchange rates, other countries, personal requests: not_available.
Directions:`, f.run.FirstYear, f.run.LastYear)
	for _, d := range f.directions {
		fmt.Fprintf(&b, " %s %s;", d.code, d.name[0])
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

// query vosita chaqiruvini tekshirilgan so'rovga o'giradi. hint — shu savol bo'yicha qoidalar topgani:
// model tashlab ketgan yil va hudud undan olinadi.
func (r *Reader) query(c call, hint Query, question string, f *facts) (Query, bool) {
	a := c.Args
	q := Query{Direction: a.Direction, Year: a.Year, From: a.From, Order: a.Order}
	for _, s := range append([]string{a.Region}, a.Regions...) {
		for _, p := range f.regions {
			if p.slug == s && !slices.Contains(q.Regions, p.code) {
				q.Regions = append(q.Regions, p.code)
			}
		}
	}
	if q.Year == 0 && q.From == 0 {
		q.Year, q.From = hint.Year, hint.From
	}
	if a.Indicator != "" {
		if q.Indicator = r.named(a.Indicator); q.Indicator == "" {
			return Query{}, false // noma'lum ko'rsatkich o'rniga boshqa narsa ko'rsatilmaydi
		}
	}
	switch c.Tool {
	case "region_profile":
		q.Topic = TopicRegion
	case "ranking":
		q.Topic, q.Regions = TopicRanking, nil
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
		for _, suffix := range []string{"", " tumani", " shahri"} {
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
		if q.Words == "" {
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

// merge bir necha vosita natijasini bitta javobga yig'adi. Topilmagan qism haqidagi gap ham qoladi.
func merge(list []*Answer) *Answer {
	out := list[0]
	for _, a := range list[1:] {
		if out.Status != Answered && a.Status == Answered {
			out.Status = Answered
		}
		for _, t := range a.Text {
			if !slices.Contains(out.Text, t) {
				out.Text = append(out.Text, t)
			}
		}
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
