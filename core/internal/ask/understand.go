package ask

import (
	"slices"
	"strconv"
	"strings"
)

// Topic — savol turi.
type Topic string

const (
	TopicNone       Topic = "none"       // tizimda bunday ma'lumot yo'q
	TopicRegion     Topic = "region"     // bitta hududning balli va o'rni
	TopicRanking    Topic = "ranking"    // hududlar ro'yxati
	TopicValue      Topic = "value"      // ko'rsatkichning asl qiymati
	TopicCompare    Topic = "compare"    // hududlarni solishtirish
	TopicInequality Topic = "inequality" // ITI va yaqinlashuv
	TopicWeak       Topic = "weak"
	TopicStrong     Topic = "strong"
	TopicChange     Topic = "change" // yillar bo'yicha o'zgarish
	TopicDistrict   Topic = "district"
	TopicForecast   Topic = "forecast" // yopiq qism
	TopicRisk       Topic = "risk"     // yopiq qism
	TopicDocuments  Topic = "documents"
	TopicAbout      Topic = "about"    // atama va metodologiya
	TopicNational   Topic = "national" // respublika bo'yicha qiymat
)

// Topics — model tanlashi mumkin bo'lgan turlar.
var Topics = []Topic{TopicRegion, TopicRanking, TopicValue, TopicCompare, TopicInequality, TopicWeak, TopicStrong, TopicChange,
	TopicNational, TopicDistrict, TopicForecast, TopicRisk, TopicDocuments, TopicAbout, TopicNone}

// Query — savolning tizim tushunadigan ko'rinishi. Javob faqat shu so'rov bo'yicha bazadan tuziladi.
type Query struct {
	Topic     Topic  `json:"topic"`
	Regions   []int  `json:"regions,omitempty"`
	Direction string `json:"direction,omitempty"`
	Indicator string `json:"indicator,omitempty"`
	District  int    `json:"district,omitempty"`
	Metric    string `json:"metric,omitempty"`
	Year      int    `json:"year,omitempty"`
	From      int    `json:"from,omitempty"`
	Order     string `json:"order,omitempty"` // high | low
	Term      string `json:"term,omitempty"`
	Words     string `json:"words,omitempty"` // hujjat qidirish so'zlari
	Why       bool   `json:"why,omitempty"`
	Advice    bool   `json:"advice,omitempty"` // «nima qilish kerak?»
	Recent    bool   `json:"recent,omitempty"` // hujjatlar: «oxirgi oyda»
	Change    bool   `json:"change,omitempty"` // hujjatlar bilan birga ko'rsatkich o'zgarishi ham so'ralgan
}

// Understanding — qoidalar natijasi. Final bo'lsa (salomlashish, davomiy savol, har bir so'zi tushunilgan
// bir qismli savol), model chaqirilmaydi: uning so'rovlar limiti murakkab savollarga qoladi.
type Understanding struct {
	Query Query
	Sure  bool
	Final bool
	clear bool // savolning har bir so'zi tushunildi
}

// Catalog — bazadagi nomlar: tumanlar va ko'rsatkichlar.
type Catalog struct {
	Districts  []Place
	Indicators []Indicator
}

type Place struct {
	Code, Region int
	City         bool
	Names        []string
}

type Indicator struct {
	Code, Direction string
	Orientation     string
	Names           []string
	words           []string
}

// Reader qoidalar bo'yicha savolni tushunadi.
type Reader struct {
	catalog Catalog
	lastOf  int // rasmiy natijaning oxirgi yili
}

func NewReader(c Catalog, lastYear int) *Reader {
	for i := range c.Indicators {
		seen := map[string]bool{}
		for _, n := range c.Indicators[i].Names {
			for _, w := range split(n) {
				if s := stem(w.latin); len(s) > 3 && !seen[s] {
					seen[s] = true
					c.Indicators[i].words = append(c.Indicators[i].words, s)
				}
			}
		}
	}
	return &Reader{catalog: c, lastOf: lastYear}
}

// stem qo'shimchalarni taxminan kesadi: nom va savoldagi so'z bir o'zakka keladi.
func stem(s string) string {
	if len(s) > 6 {
		return s[:6]
	}
	return s
}

// Read savolni tahlil qiladi. home — foydalanuvchining o'z hududi (0 — yo'q).
func (r *Reader) Read(question string, prev *Query, home int) Understanding {
	u := r.read(question, prev, home)
	if u.clear && !compound(question, u.Query) {
		u.Final = true
	}
	return u
}

// compound savol bir necha qismdan iborat bo'lishi mumkinligini taxmin qiladi.
func compound(question string, q Query) bool {
	ws, joins := split(question), 0
	for _, w := range ws {
		for s := range strings.SplitSeq(askJoin, "|") {
			if w.has(s) {
				joins++
				break
			}
		}
	}
	joins += strings.Count(question, ",") + max(strings.Count(question, "?")-1, 0)
	return len(ws) > 9 || joins > max(len(q.Regions)-1, 0)
}

func (r *Reader) read(question string, prev *Query, home int) Understanding {
	ws, span := period(conditional(split(question)))
	if hello := take(ws, greetings); take(ws, askSelf) || hello && len(leftover(ws)) == 0 {
		return Understanding{Query: Query{Topic: TopicAbout, Term: "assistant"}, Sure: true, Final: true}
	}
	if len(ws) == 0 || take(ws, outside) {
		return Understanding{Query: Query{Topic: TopicNone}, Sure: true, clear: true}
	}
	q := Query{Why: take(ws, askWhy), Advice: take(ws, askAdvice)}
	years(ws, &q)
	if span > 0 && q.Year == 0 && q.From == 0 {
		q.From = r.lastOf - span
	}
	q.District = r.district(ws)
	if q.District == 0 {
		q.Regions = regions(ws)
		if take(ws, valley) {
			q.Regions = []int{1730, 1703, 1714}
		}
	}
	if take(ws, askMine) && home != 0 && len(q.Regions) == 0 {
		q.Regions = []int{home}
	}
	if prev != nil && follow(ws, &q, *prev) {
		return Understanding{Query: q, Sure: true, Final: true}
	}
	if q.District != 0 {
		q.Topic = TopicDistrict
		q.Metric = first(ws, metricStems)
		return Understanding{Query: q, Sure: true, clear: q.Metric != ""}
	}

	docs := take(ws, askDocs)
	if docs {
		q.Direction = first(ws, directionStems)
		q.Recent = take(ws, askRecent)
		// «qancha va qanday qarorlar bor?», «qaysi hududda eng past?»: javobda ko'rsatkich ham bo'ladi.
		amount, change := take(ws, askAmount), take(ws, askChange)
		low, high := take(ws, askLow+"|"+askWorst), take(ws, askHigh)
		q.Topic, q.Words = TopicDocuments, searchWords(ws)
		if named := len(q.Regions) > 0; named && (amount || change) || !named && (low || high) {
			q.Indicator = first(ws, indicatorStems)
			q.Change = named && change && q.Indicator != ""
			if !named && q.Indicator != "" {
				q.Order = map[bool]string{true: "low", false: "high"}[low]
			}
		}
		// «Eng kambag'al viloyatga qanday topshiriqlar bor?»: avval hududni topish kerak, buni model rejalaydi.
		plain := !amount && !change && !low && !high && !take(ws, "=eng|=самый|=самого|=самом|=самой|=most|poorest|richest")
		return Understanding{Query: q, Sure: true, clear: plain}
	}
	method, sources, meaning := take(ws, askMethod), take(ws, askSources), take(ws, askMeaning)
	term := ""
	for _, t := range terms {
		if take(ws, t.phrases) {
			term = t.code
			break
		}
	}
	if x := first(ws, nationalStems); x != "" {
		return Understanding{Query: Query{Topic: TopicNational, Indicator: x, Year: q.Year}, Sure: true, clear: true}
	}
	times := take(ws, askTimes)
	gap := take(ws, askGap)
	q.Indicator = first(ws, indicatorStems)
	q.Direction = first(ws, directionStems)
	twice := q.Indicator != "" && q.Direction != "" && !strings.HasPrefix(q.Indicator, q.Direction)
	if times && q.Indicator == "" && q.Direction == "DM" {
		q.Indicator = "DM-003"
	}
	if q.Indicator == "" {
		q.Indicator = r.indicator(ws, q.Direction != "")
	}
	best, worst, high, low := take(ws, askBest), take(ws, askWorst), take(ws, askHigh), take(ws, askLow)
	weak, strong, change := take(ws, askWeak), take(ws, askStrong), take(ws, askChange)
	rank, compare, between := take(ws, askRank), take(ws, askCompare), take(ws, askBetween)
	risk, future, which := take(ws, askRisk), take(ws, askForecast), take(ws, askWhich)
	place, whole := take(ws, askPlace), take(ws, askCountry)
	inDistricts := take(ws, askDistrict)

	named := len(q.Regions) > 0
	switch {
	case high || best && !low:
		q.Order = "high"
	case low || worst:
		q.Order = "low"
	}
	superlative := best || worst || high || low || weak || strong || rank
	if q.Indicator != "" {
		q.Direction = ""
		if o := r.orientation(q.Indicator); o == "N" && !high && !low && (best || worst) {
			q.Order = map[bool]string{true: "low", false: "high"}[best] // «eng yaxshi» — kam bo'lgani
		}
	}

	// «Qaysi tumanda ishsizlik yuqori?» — viloyatlar emas, tumanlar ro'yxati kerak.
	if metric := first(ws, metricStems); inDistricts && (superlative || which) {
		q.Topic, q.Metric, q.Indicator, q.Direction = TopicDistrict, metric, "", ""
		if q.Order == "" {
			q.Order = "high"
		}
		return Understanding{Query: q, Sure: true, clear: metric != ""}
	}

	sure := true
	switch {
	case span > 0 && q.From != 0 && !gap && !future:
		q.Topic = TopicChange
		if !named && q.Order == "" {
			q.Order = "high"
		}
	case q.Year > r.lastOf || future && q.Year == 0:
		q.Topic = TopicForecast
	case risk:
		q.Topic = TopicRisk
	case method && !named:
		q.Topic, q.Term = TopicAbout, "method"
		if term == "iti" || term == "compass" || term == "clusters" {
			q.Term = term
		}
	case sources && !named && q.Indicator == "":
		q.Topic, q.Term = TopicAbout, "sources"
	case term != "" && !named && (meaning || len(ws) <= 2 || term == "clusters" || term == "goalposts" || term == "compass" || term == "directions") && q.Year == 0 && !change && !superlative:
		q.Topic, q.Term = TopicAbout, term
	case len(q.Regions) >= 2:
		q.Topic = TopicCompare
	case gap && !named:
		q.Topic = TopicInequality
	case term == "iti" && !named:
		q.Topic = TopicInequality
	case change:
		q.Topic = TopicChange
		if !named && q.Order == "" {
			q.Order = "high"
		}
	case named && q.Indicator != "":
		q.Topic = TopicValue
	case whole && q.Indicator != "" && !superlative && !which && !place:
		q.Topic = TopicNational
	case named && q.Direction == "" && (strong || best):
		q.Topic = TopicStrong
	case named && q.Direction == "" && (weak || worst || low || q.Why || q.Advice):
		q.Topic = TopicWeak
	case named && q.Direction == "" && high:
		q.Topic = TopicStrong
	case named:
		q.Topic = TopicRegion
		sure = rank || term != "" || q.Direction != ""
	case q.Indicator != "" || superlative && (which || place || q.Direction != "" || term != "") || q.Direction != "" || term == "hithi" || place && which:
		q.Topic = TopicRanking
		if q.Order == "" {
			q.Order = "high"
			if weak {
				q.Order = "low"
			}
		}
		sure = q.Indicator != "" || superlative || q.Direction != "" || term != ""
	case between && place:
		q.Topic = TopicInequality
	default:
		return Understanding{Query: Query{Topic: TopicNone}}
	}
	if q.Topic == TopicStrong || q.Topic == TopicWeak || q.Topic == TopicCompare || q.Topic == TopicValue || q.Topic == TopicRegion ||
		q.Topic == TopicInequality || q.Topic == TopicForecast || q.Topic == TopicRisk || q.Topic == TopicAbout || q.Topic == TopicNational || named {
		q.Order = ""
	}
	if compare && len(q.Regions) < 2 && named {
		sure = false
	}
	// «Eng kambag'al viloyatning zaif tomonlari», «ishsizlik va internet»: bitta so'rovga sig'maydi.
	mixed := !named && q.Indicator != "" && (weak || strong || q.Why || q.Advice) || high && low || best && weak || twice
	if weak || strong {
		take(ws, "tomon|сторон|=side|=sides|=point|=points")
	}
	take(ws, fillers)
	clear := false
	if rest := leftover(ws); len(rest) > 0 {
		if !sure {
			// Hudud nomidan boshqa hech narsa tushunilmadi: taxmin qilib javob berilmaydi.
			return Understanding{Query: Query{Topic: TopicNone}}
		}
		sure = len(rest) <= 1 && len(ws) > 3
	} else {
		clear, sure = !mixed, true
	}
	return Understanding{Query: q, Sure: sure, clear: clear}
}

// conditional «ishonsa bo'ladimi» kabi iborani ajratadi: undagi «bo'ladi» kelajak haqida emas.
func conditional(ws []word) []word {
	for i := len(ws) - 1; i > 0; i-- {
		if ws[i].has("boladi") && strings.HasSuffix(ws[i-1].latin, "sa") {
			ws = slices.Delete(ws, i, i+1)
		}
	}
	return ws
}

// period «oxirgi 5 yilda» iborasini ajratadi va yillar sonini qaytaradi.
func period(ws []word) ([]word, int) {
	for i := 0; i+2 < len(ws); i++ {
		n, err := strconv.Atoi(ws[i+1].raw)
		if err != nil || n < 1 || n > 30 || !take(ws[i:i+1], "oxirgi|songgi|последн|=last|=past") || !take(ws[i+2:i+3], "=yil|yild|=лет|=год|=года|year") {
			continue
		}
		return slices.Delete(ws, i, i+3), n
	}
	return ws, 0
}

// follow qisqa davomiy savolni («Buxoroda-chi?», «2015-yilda-chi?») oldingi savol bilan birlashtiradi.
func follow(ws []word, q *Query, prev Query) bool {
	if q.Why && len(q.Regions) == 0 && q.Year == 0 && q.District == 0 && len(prev.Regions) == 1 && prev.Direction == "" &&
		(prev.Topic == TopicRegion || prev.Topic == TopicWeak) && len(leftover(ws)) == 0 {
		prev.Topic, prev.Why = TopicWeak, true
		*q = prev
		return true
	}
	if len(q.Regions) == 0 && q.Year == 0 || prev.Topic == TopicNone || prev.Topic == TopicAbout || prev.Topic == TopicDistrict {
		return false
	}
	take(ws, "=chi|=va|=a|=а|=и|=and|what about|=а в|=in|=в|=yilda|=yil|yilda|году|=год|viloyat|област|region|=da|=bolsa|=esa|shahr|город|city")
	if len(leftover(ws)) > 0 {
		return false
	}
	merged := prev
	if len(q.Regions) > 0 {
		merged.Regions = q.Regions
		switch {
		case prev.Topic == TopicRanking && prev.Indicator != "":
			merged.Topic = TopicValue
		case prev.Topic == TopicRanking, prev.Topic == TopicInequality, prev.Topic == TopicCompare && len(q.Regions) == 1:
			merged.Topic = TopicRegion
		}
		if len(q.Regions) > 1 {
			merged.Topic = TopicCompare
		}
		merged.Order = ""
	}
	if q.Year != 0 {
		merged.Year, merged.From = q.Year, q.From
	}
	*q = merged
	return true
}

func leftover(ws []word) []string {
	var out []string
	for _, w := range ws {
		if !w.used && len([]rune(w.raw)) > 2 {
			out = append(out, w.raw)
		}
	}
	return out
}

func first(ws []word, list []entry) string {
	for _, e := range list {
		if take(ws, e.phrases) {
			return e.code
		}
	}
	return ""
}

func years(ws []word, q *Query) {
	var found []int
	for i, w := range ws {
		digits := w.raw
		if len(digits) > 4 {
			digits = digits[:4]
		}
		if y, err := strconv.Atoi(digits); err == nil && y >= 1990 && y <= 2100 {
			ws[i].used = true
			found = append(found, y)
		}
	}
	switch len(found) {
	case 0:
	case 1:
		if take(ws, "=beri|yildan|since|=from|=с") {
			q.From = found[0]
		} else {
			q.Year = found[0]
		}
	default:
		q.From, q.Year = slices.Min(found), slices.Max(found)
	}
}

func regions(ws []word) []int {
	type hit struct{ at, code int }
	var hits []hit
	for code, stems := range regionStems {
		for s := range strings.SplitSeq(stems, "|") {
			if at, _ := find(ws, s); at >= 0 {
				ws[at].used = true
				hits = append(hits, hit{at, code})
				break
			}
		}
	}
	for i := range ws {
		is := false
		for s := range strings.SplitSeq(tashkent, "|") {
			is = is || ws[i].has(s)
		}
		if !is {
			continue
		}
		ws[i].used = true
		near := func(j int, stems string) bool {
			if j < 0 || j >= len(ws) {
				return false
			}
			for s := range strings.SplitSeq(stems, "|") {
				if ws[j].has(s) {
					ws[j].used = true
					return true
				}
			}
			return false
		}
		city := near(i+1, "shah|city|shax") || near(i-1, "город|shahar|=г")
		province := near(i+1, "viloyat|област|region|province") || near(i-1, "област")
		if city || !province {
			hits = append(hits, hit{i, cityCode})
		}
		if province || !city {
			hits = append(hits, hit{i, provinceCode})
		}
	}
	slices.SortStableFunc(hits, func(a, b hit) int { return a.at*10000 + a.code - b.at*10000 - b.code })
	var out []int
	for _, h := range hits {
		if !slices.Contains(out, h.code) {
			out = append(out, h.code)
		}
	}
	return out
}

// district tuman yoki shahar nomini topadi. Viloyat bilan bir xil nom faqat «tumani» yoki «shahri» bilan olinadi.
func (r *Reader) district(ws []word) int {
	best, bestLen := 0, 0
	for _, d := range r.catalog.Districts {
		for _, name := range d.Names {
			nw := split(name)
			core := make([]string, 0, len(nw))
			for _, w := range nw {
				if !w.has("tuman") && !w.has("shah") && !w.has("район") && !w.has("город") && !w.has("district") && !w.has("city") {
					core = append(core, w.raw)
				}
			}
			if len(core) == 0 {
				continue
			}
			size := len(strings.Join(core, ""))
			if size < 4 || size <= bestLen {
				continue
			}
			at, n := find(ws, strings.Join(clip(core), " "))
			if at < 0 {
				continue
			}
			kind := "tuman|район|district"
			if d.City {
				kind = "shah|город|city"
			}
			marked := marks(ws, at+n, kind) || marks(ws, at-1, kind)
			if !marked && (len(regions(slices.Clone(ws[at:at+n]))) > 0 || size < 5 || common(core[0])) {
				continue
			}
			best, bestLen = d.Code, size
			for i := at; i < at+n; i++ {
				ws[i].used = true
			}
		}
	}
	return best
}

// common — tuman nomi bo'lishi ham, oddiy so'z bo'lishi ham mumkin bo'lgan so'zlar.
func common(s string) bool {
	if take([]word{{raw: s, latin: translit(s)}}, askCountry) { // Farg'onada «O'zbekiston» tumani bor
		return true
	}
	for _, e := range [][]entry{directionStems, indicatorStems, metricStems} {
		for _, x := range e {
			if take([]word{{raw: s, latin: translit(s)}}, x.phrases) {
				return true
			}
		}
	}
	return len([]rune(s)) < 5
}

func marks(ws []word, at int, kinds string) bool {
	if at < 0 || at >= len(ws) {
		return false
	}
	for k := range strings.SplitSeq(kinds, "|") {
		if ws[at].has(k) {
			return true
		}
	}
	return false
}

// clip ruscha nomlarning kelishik qo'shimchasini kesadi: «Андижанский» → «андижанск».
func clip(core []string) []string {
	out := make([]string, len(core))
	for i, w := range core {
		out[i] = w
		for _, end := range []string{"ский", "ской", "ская", "ий", "ый"} {
			if s, ok := strings.CutSuffix(w, end); ok && len([]rune(s)) > 3 {
				out[i] = s
				break
			}
		}
	}
	return out
}

func (r *Reader) orientation(code string) string {
	for _, i := range r.catalog.Indicators {
		if i.Code == code {
			return i.Orientation
		}
	}
	return ""
}

// indicator rasmiy nomi bo'yicha qidiradi: savolda ko'rsatkich nomining kamida ikki so'zi uchrashi kerak.
func (r *Reader) indicator(ws []word, strict bool) string {
	code, top := "", 0.0
	for _, x := range r.catalog.Indicators {
		hits := 0
		for _, w := range ws {
			if s := stem(w.latin); !w.used && len(s) > 3 && slices.Contains(x.words, s) {
				hits++
			}
		}
		need := 2
		if strict {
			need = 3
		}
		if hits < need {
			continue
		}
		if score := float64(hits) - float64(len(x.words))*0.01; score > top {
			code, top = x.Code, score
		}
	}
	if code == "" {
		return ""
	}
	for _, x := range r.catalog.Indicators {
		if x.Code != code {
			continue
		}
		for i := range ws {
			if slices.Contains(x.words, stem(ws[i].latin)) {
				ws[i].used = true
			}
		}
	}
	return code
}

// searchWords hujjat matnida qidiriladigan so'zlar: savol shakli va hudud nomi tashlab yuboriladi.
func searchWords(ws []word) string {
	probe := slices.Clone(ws)
	for i := range probe {
		if probe[i].used {
			// Yo'nalish nomi ham qidiruvda kerak: «suv ta'minoti», «ta'lim».
			probe[i].used = !isDirection(probe[i])
		}
	}
	take(probe, fillers+"|"+askWhich+"|"+askMeaning+"|=muddat|berilgan|=kim|chiqdi|chiqqan|qabul|принят|нов|new|latest|=any|=эти|hokimlig|hokimiyat|yuklat|yuklan|=deyilgan|aytilgan|=oxirgi|songgi|последн|=last|recent")
	return strings.Join(leftover(probe), " ")
}

func isDirection(w word) bool {
	for _, d := range directionStems {
		for p := range strings.SplitSeq(d.phrases, "|") {
			if w.has(strings.Fields(p)[0]) {
				return true
			}
		}
	}
	return false
}
