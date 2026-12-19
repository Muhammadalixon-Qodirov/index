package legal

import (
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

// AllKhokimiyats — «viloyatlar va Toshkent shahri hokimliklari» kabi umumiy ijrochi kodi.
const AllKhokimiyats = "h-all"

// Executor — topshiriq ijrochisi. Code bo'sh bo'lsa, tashkilot reyestrda yo'q va nomi matndan olingan.
type Executor struct {
	Code string
	Name string
	Lead bool // false — «bilan birgalikda» ko'rsatilgan hamkor
}

// Deadline — ijro muddati. Date bo'sh bo'lsa, muddat davriy (har oy, har chorak).
type Deadline struct {
	Text string
	Date string
	Kind string // date | period | year | recurring
}

// Task — hujjatdan ajratilgan topshiriq.
type Task struct {
	Paragraph int    // Document.Paragraphs dagi o'rni
	Clause    string // band raqami, masalan 11(d)(ii)
	Context   string // yuqori banddagi kirish jumlasi
	Text      string
	Details   []string
	Executors []Executor
	Deadline  *Deadline
	Funding   string
	Direction string
	Regions   []int
	// AllRegions — topshiriq barcha hududlarga berilgan («viloyatlar hokimliklari»).
	AllRegions bool
}

// Extractor — reyestrlar asosida ishlaydigan ajratgich.
type Extractor struct {
	names      []alias
	regions    []regionName
	districts  []regionName
	directions []lexicon
}

type alias struct{ key, code, name string }

type regionName struct {
	key   string // kichik harfda, «viloyati» so'zisiz
	soato int
	name  string
}

type lexicon struct {
	code  string
	words []string
}

// --- band raqamlari ---

var (
	numberRe = regexp.MustCompile(`^(\d{1,3})(?: (\d{1,2}))?\s?\.\s*`)
	letterRe = regexp.MustCompile(`^\(?([a-z]'?|sh|ch)\)\s*`)
	romanRe  = regexp.MustCompile(`^\(?(i{1,3}|iv|vi{0,3}|ix|xi{0,3}|x)\)\s*`)
)

type node struct {
	index    int
	clause   string
	text     string // raqamsiz matn
	children []*node
}

// tree abzaslarni band → kichik band daraxtiga yig'adi. Raqamsiz abzas «:» bilan tugagan bandning
// davomi hisoblanadi (Vazirlar Mahkamasi qarorlarida kichik bandlar ko'pincha raqamlanmaydi).
func tree(ps []Paragraph) []*node {
	var roots []*node
	var top, letter *node
	roman := false // rim raqamli ro'yxat ichidamiz
	for i, p := range ps {
		if p.Heading {
			top, letter, roman = nil, nil, false
			continue
		}
		if m := numberRe.FindStringSubmatch(p.Text); m != nil {
			clause := m[1]
			if m[2] != "" {
				clause += "-" + m[2]
			}
			top = &node{index: i, clause: clause, text: p.Text[len(m[0]):]}
			letter, roman = nil, false
			roots = append(roots, top)
			continue
		}
		if top == nil {
			continue // kirish qismi
		}
		rm, lm := romanRe.FindStringSubmatch(p.Text), letterRe.FindStringSubmatch(p.Text)
		// (v), (i) va (x) ham harf, ham rim raqami: ro'yxatning boshlanganiga qarab ajratiladi.
		isRoman := rm != nil && letter != nil && (lm == nil || roman ||
			(rm[1] == "i" && strings.HasSuffix(letter.text, ":")))
		switch {
		case isRoman:
			letter.children = append(letter.children, &node{index: i, clause: letter.clause + "(" + rm[1] + ")", text: p.Text[len(rm[0]):]})
			roman = true
		case lm != nil:
			letter = &node{index: i, clause: top.clause + "(" + lm[1] + ")", text: p.Text[len(lm[0]):]}
			top.children = append(top.children, letter)
			roman = false
		case letter != nil && strings.HasSuffix(letter.text, ":"):
			letter.children = append(letter.children, &node{index: i, clause: letter.clause, text: p.Text})
		case strings.HasSuffix(top.text, ":"):
			clause := top.clause
			if letter != nil {
				clause = letter.clause
			}
			top.children = append(top.children, &node{index: i, clause: clause, text: p.Text})
		default:
			roots = append(roots, &node{index: i, clause: top.clause, text: p.Text})
		}
	}
	return roots
}

// --- fe'l shakllari ---

var (
	imperativeRe = regexp.MustCompile(`([a-z']+sin)(?:lar)?(?:[^a-z']|$)`)
	finiteRe     = regexp.MustCompile(`([a-z']+(?:adi|ydi))(?:[.;:]|$)`)
	passiveRe    = regexp.MustCompile(`(?:il|in|an|yil|ul|un)(?:sin|adi)$`)
)

// orders buyruq maylidagi faol fe'l bormi: «kiritsin», «ta'minlasin». «Tasdiqlansin» kabi majhul
// shakl hujjatning o'zi bilan bajariladi va ijrochiga topshiriq bermaydi.
func orders(low string) bool {
	for _, m := range imperativeRe.FindAllStringSubmatch(low, -1) {
		if m[1] == "qilsin" || !passiveRe.MatchString(m[1]) {
			return true
		}
	}
	return false
}

func passiveOrder(low string) bool {
	return imperativeRe.MatchString(low) && !orders(low)
}

// duty hozirgi-kelasi zamondagi majburiyat: «muvofiqlashtiradi», «choralarini ko'radi».
func duty(low string) bool {
	for _, m := range finiteRe.FindAllStringSubmatch(low, -1) {
		if m[1] == "qiladi" || !passiveRe.MatchString(m[1]) {
			return true
		}
	}
	return false
}

// --- muddatlar ---

const months = `(yanvar|fevral|mart|aprel|may|iyun|iyul|avgust|sentabr|oktabr|noyabr|dekabr)`

var monthNo = map[string]time.Month{"yanvar": 1, "fevral": 2, "mart": 3, "aprel": 4, "may": 5, "iyun": 6,
	"iyul": 7, "avgust": 8, "sentabr": 9, "oktabr": 10, "noyabr": 11, "dekabr": 12}

var numerals = map[string]int{"bir": 1, "ikki": 2, "uch": 3, "to'rt": 4, "besh": 5, "olti": 6, "yetti": 7,
	"sakkiz": 8, "to'qqiz": 9, "o'n": 10, "o'n ikki": 12, "yigirma": 20, "o'ttiz": 30}

var quarterEnd = map[string][2]int{"i": {3, 31}, "ii": {6, 30}, "iii": {9, 30}, "iv": {12, 31}}

type deadlineRule struct {
	re   *regexp.Regexp
	kind string
	date func(m []string, adopted time.Time) time.Time
}

func year(s string) int { n, _ := strconv.Atoi(s); return n }

func monthEnd(y int, m time.Month) time.Time {
	return time.Date(y, m+1, 0, 0, 0, 0, 0, time.UTC)
}

// deadlineRules aniqrog'idan umumiyrog'iga qarab tekshiriladi.
var deadlineRules = []deadlineRule{
	{regexp.MustCompile(`(20\d\d)[- ]yil (\d{1,2})[- ]` + months + `(?:ga)? qadar`), "date", func(m []string, _ time.Time) time.Time {
		return time.Date(year(m[1]), monthNo[m[3]], year(m[2]), 0, 0, 0, 0, time.UTC)
	}},
	{regexp.MustCompile(`(20\d\d)[- ]yil(?:ning)? ` + months + `(?: oyi)?(?: oxiri| yakuni)?ga qadar`), "date", func(m []string, _ time.Time) time.Time {
		return monthEnd(year(m[1]), monthNo[m[2]])
	}},
	{regexp.MustCompile(`(20\d\d)[- ]yil(?:ning)? (iv|i{1,3})[- ]chorag?k?i?(?:da| yakuniga qadar| oxiriga qadar|ga qadar)?`), "date", func(m []string, _ time.Time) time.Time {
		q := quarterEnd[m[2]]
		return time.Date(year(m[1]), time.Month(q[0]), q[1], 0, 0, 0, 0, time.UTC)
	}},
	{regexp.MustCompile(`(20\d\d)[- ]yil(?:ning)? (?:yakuni|oxiri|yakun)(?:ga qadar| bilan|gacha)`), "date", func(m []string, _ time.Time) time.Time {
		return time.Date(year(m[1]), 12, 31, 0, 0, 0, 0, time.UTC)
	}},
	{regexp.MustCompile(`\b(o'n ikki|bir|ikki|uch|to'rt|besh|olti|yetti|sakkiz|to'qqiz|o'n|yigirma|o'ttiz|\d{1,3}) (ish kuni|kun|hafta|oy|yil)(?:lik)? (?:muddatda|muddat ichida|ichida)`), "period", func(m []string, a time.Time) time.Time {
		n, ok := numerals[m[1]]
		if !ok {
			n = year(m[1])
		}
		switch m[2] {
		case "ish kuni":
			for n > 0 {
				if a = a.AddDate(0, 0, 1); a.Weekday() != time.Saturday && a.Weekday() != time.Sunday {
					n--
				}
			}
			return a
		case "kun":
			return a.AddDate(0, 0, n)
		case "hafta":
			return a.AddDate(0, 0, 7*n)
		case "yil":
			return a.AddDate(n, 0, 0)
		}
		// 30-yanvardan bir oy — 28-fevral, 2-mart emas.
		day := a.Day()
		first := time.Date(a.Year(), a.Month()+time.Month(n), 1, 0, 0, 0, 0, time.UTC)
		return first.AddDate(0, 0, min(day, monthEnd(first.Year(), first.Month()).Day())-1)
	}},
	{regexp.MustCompile(`(20\d\d)[- ]yilga qadar`), "date", func(m []string, _ time.Time) time.Time {
		return time.Date(year(m[1]), 1, 1, 0, 0, 0, 0, time.UTC)
	}},
	{regexp.MustCompile(`har (?:bir )?(?:hafta|oy|chorak|yarim yil|yil)(?:da|ning|lik|i)?\b`), "recurring", nil},
	{regexp.MustCompile(`20\d\d ?[-—–] ?(20\d\d)[- ]yillar(?:da| davomida)`), "year", func(m []string, _ time.Time) time.Time {
		return time.Date(year(m[1]), 12, 31, 0, 0, 0, 0, time.UTC)
	}},
	{regexp.MustCompile(`(20\d\d)[- ]yil(?:da\b| davomida)`), "year", func(m []string, _ time.Time) time.Time {
		return time.Date(year(m[1]), 12, 31, 0, 0, 0, 0, time.UTC)
	}},
}

// findDeadline muddatni topadi. Aniq sana va «… muddatda» davr yoki yildan ustun; bir nechta
// bo'lsa, matnda birinchi kelgani (ijrochilardan keyin turadigani) olinadi.
func findDeadline(text, low string, adopted time.Time) *Deadline {
	var best *Deadline
	at, strong := 0, false
	for _, r := range deadlineRules {
		pos := r.re.FindStringSubmatchIndex(low)
		if pos == nil {
			continue
		}
		exact := r.kind == "date" || r.kind == "period"
		if best != nil && (strong && !exact || strong == exact && pos[0] >= at) {
			continue
		}
		d := &Deadline{Text: text[pos[0]:pos[1]], Kind: r.kind}
		if r.date != nil {
			day := r.date(r.re.FindStringSubmatch(low[pos[0]:]), adopted)
			if day.Before(adopted) {
				continue // boshqa hujjat yoki o'tgan davr haqida
			}
			d.Date = day.Format(time.DateOnly)
		}
		best, at, strong = d, pos[0], exact
	}
	return best
}

// --- ijrochilar ---

var (
	connectorRe = regexp.MustCompile(`^(?:,|va\b|hamda\b|shuningdek,?|shu jumladan,?)\s*`)
	parenRe     = regexp.MustCompile(`^\([^)]*\)\s*`)
	shortRe     = regexp.MustCompile(`^\(keyingi o'rinlarda ?[—–-] ?([^)]+)\)`)
	togetherRe  = regexp.MustCompile(`^(?:bilan birgalikda|bilan birga|bilan hamkorlikda|ishtirokida)\b,?\s*`)
	agreedRe    = regexp.MustCompile(`^bilan kelish(?:il|g)(?:gan|an) holda,?\s*`)
	byRe        = regexp.MustCompile(`^tomonidan\b`)
	withinRe    = regexp.MustCompile(`^(?:huzuridagi|qoshidagi|tizimidagi|tarkibidagi)\s*`)
	introRe     = regexp.MustCompile(`^(?:bunda,?|bosh vazir(?:ning)? (?:birinchi )?o'rinbosari [a-z]{1,2}\. ?(?:[a-z]{1,2}\. ?)?[a-z']+,?|belgilansinki,?(?: unga ko'ra,?)?|shunday tartib o'rnatilsinki,?(?: unga (?:ko'ra|muvofiq),?)?|tajriba(?:-sinov)? tariqasida,?|\d+[- ]ilovaga (?:muvofiq|asosan),?|manfaatdor vazirlik va idoralar|boshqa manfaatdor (?:vazirlik va idoralar|tashkilotlar)|tegishli (?:vazirlik va idoralar|tashkilotlar)|o'zbekiston respublikasi)\s*`)
	purposeRe   = regexp.MustCompile(`^[^:;.]{3,320}?\b(?:maqsadida|munosabati bilan|doirasida|asosida|hisobidan|uchun),?\s+`)
	fromRe      = regexp.MustCompile(`^20\d\d[- ]yil \d{1,2}[- ]` + months + `dan(?: boshlab)?,?\s*|^20\d\d[- ]yildan(?: boshlab)?,?\s*|^20\d\d/20\d\d o'quv yilidan(?: boshlab)?,?\s*|^20\d\d ?[-—–] ?20\d\d[- ]yillarda,?\s*`)
	// Reyestrda yo'q tashkilot: katta harf yoki qo'shtirnoq bilan boshlanib, tashkilot turi bilan tugaydi.
	genericRe = regexp.MustCompile(`^((?:“[^”]{2,80}”\s)?(?:[A-Z][\w'.-]*(?:,? [\w'“”.-]+){0,9}? )?(?:vazirligi|agentligi|qo'mitasi|jamg'armasi|inspeksiyasi|palatasi|uyushmasi|[a-z]*kompaniyasi|markazi|universiteti|instituti|prokuratura(?:si)?|direksiyasi|kengashi|hokimligi|AJ|ATB|DM|MCHJ|DUK)|(?:AT|ATB|AJ) “[^”]{2,80}”)(?:[ ,:(]|$)`)
	// Tashkilotning o'zi emas, unga tegishli narsa: «hokimligi zaxirasidagi yer», «Direksiya faoliyati».
	ownedRe       = regexp.MustCompile(`^(?:tasarruf|ixtiyori|zaxirasi|balansi|hisobi|faoliyati|mablag'lari|ishtirokidagi|kreditlari|dasturlari|loyihalari|vakillari|rahbarlari|mutaxassislari|xodimlari|huzurida\b|negizida)`)
	jointRe       = regexp.MustCompile(`^[^.;:]{0,220}? bilan (?:birgalikda|birga|hamkorlikda)\b`)
	khokimsRe     = regexp.MustCompile(`^(?:qoraqalpog'iston respublikasi vazirlar kengashi(?:,| va| hamda) )?(?:viloyat(?:lar)?(?: va| hamda|,)? ?)?(?:toshkent (?:shahri|shahar) )?hokimliklari`)
	someKhokimsRe = regexp.MustCompile(`^((?:[a-z']+(?:, | va | hamda ))+[a-z']+) viloyatlari? hokimliklari`)
	localRe       = regexp.MustCompile(`^(?:hududiy|mahalliy|tegishli|tuman(?:lar)?(?: va shahar(?:lar)?| \(shahar(?:lar)?\))?) hokimlik(?:lar)?(?:i)?`)
)

type mention struct {
	code, name string
	size       int
	many       []mention // «Andijon, Jizzax va Xorazm viloyatlari hokimliklari»
}

// match matn boshidagi tashkilot nomini o'qiydi.
func (x *Extractor) match(text, low string, short map[string]Executor) (mention, bool) {
	if m := khokimsRe.FindString(low); m != "" {
		return mention{code: AllKhokimiyats, name: text[:len(m)], size: len(m)}, true
	}
	if m := someKhokimsRe.FindStringSubmatch(low); m != nil {
		out := mention{size: len(m[0])}
		for _, part := range regexp.MustCompile(`, | va | hamda `).Split(m[1], -1) {
			for _, r := range x.regions {
				if r.key == part && r.soato != 1726 {
					out.many = append(out.many, mention{code: khokimiyat(r.soato), name: r.name + " hokimligi"})
				}
			}
		}
		if len(out.many) > 0 {
			return out, true
		}
	}
	if m := localRe.FindString(low); m != "" {
		return mention{code: AllKhokimiyats, name: text[:len(m)], size: len(m)}, true
	}
	for _, a := range x.names {
		if strings.HasPrefix(low, a.key) {
			return mention{code: a.code, name: a.name, size: len(a.key)}, true
		}
	}
	for key, e := range short {
		if strings.HasPrefix(text, key) && !wordAfter(low, len(key)) {
			return mention{code: e.Code, name: e.Name, size: len(key)}, true
		}
	}
	if m := genericRe.FindStringSubmatch(text); m != nil && nameLike(m[1]) {
		return mention{name: m[1], size: len(m[1])}, true
	}
	return mention{}, false
}

// nameLike tashkilot nomi ichida kelishikli so'z yoki sifatdosh bo'lmasligini tekshiradi:
// «Olmazor tumanida joylashgan Yoshlar markazi» — nom emas, joy tavsifi.
func nameLike(s string) bool {
	words := strings.Fields(strings.ToLower(s))
	for _, w := range words[:len(words)-1] {
		if strings.HasPrefix(w, "“") || strings.HasSuffix(w, "”") {
			continue
		}
		for _, end := range []string{"da", "dan", "ning", "dagi", "gan", "lari", "bilan", "uchun", "tumani", "vazir", "o'rinbosari"} {
			if strings.HasSuffix(w, end) {
				return false
			}
		}
	}
	return true
}

func wordAfter(s string, at int) bool {
	return at < len(s) && (s[at] == '\'' || s[at] >= 'a' && s[at] <= 'z')
}

type subjects struct {
	lead, co []Executor
	deadline bool // ijrochilar yonida muddat o'qildi
}

func execs(ms []mention, lead bool) []Executor {
	var out []Executor
	for _, m := range ms {
		if len(m.many) > 0 {
			out = append(out, execs(m.many, lead)...)
			continue
		}
		out = append(out, Executor{Code: m.code, Name: m.name, Lead: lead})
	}
	return out
}

// subjects gap boshidagi ijrochilarni o'qiydi: «A, B hamda C D bilan birgalikda ikki oy muddatda …».
// Bog'lovchisiz yonma-yon kelgan ikki tashkilotning ikkinchisi «bilan birgalikda» guruhini boshlaydi.
func (x *Extractor) subjects(text string, short map[string]Executor) subjects {
	low := strings.ToLower(text)
	var groups [][]mention
	joined, purpose := false, false
	pos := 0
	done := func() subjects {
		var s subjects
		for _, g := range groups {
			s.lead = append(s.lead, execs(g, true)...)
		}
		return s
	}
	var co []Executor
	for {
		for pos < len(text) && text[pos] == ' ' {
			pos++
		}
		rest, rlow := text[pos:], low[pos:]
		if rest == "" {
			break
		}
		if m := connectorRe.FindString(rlow); m != "" {
			pos, joined = pos+len(m), true
			continue
		}
		if m := parenRe.FindString(rest); m != "" {
			pos += len(m)
			continue
		}
		if m := togetherRe.FindString(rlow); m != "" {
			if n := len(groups); n > 0 {
				co = append(co, execs(groups[n-1], false)...)
				groups = groups[:n-1]
			}
			pos, joined = pos+len(m), false
			continue
		}
		if m := agreedRe.FindString(rlow); m != "" {
			if n := len(groups); n > 0 {
				groups = groups[:n-1]
			}
			pos, joined = pos+len(m), false
			continue
		}
		if n := skipTime(rlow); n > 0 {
			pos, joined = pos+n, false
			continue
		}
		if m := introRe.FindString(rlow); m != "" {
			pos += len(m)
			continue
		}
		if m, ok := x.match(rest, rlow, short); ok {
			after := pos + m.size
			if wordAfter(low, after) {
				break // qo'shimchali shakl ega emas: «hokimligining taklifi», «vazirligiga»
			}
			tail := strings.TrimLeft(low[after:], " ")
			skip := len(low[after:]) - len(tail)
			if ownedRe.MatchString(tail) {
				break
			}
			if w := withinRe.FindString(tail); w != "" {
				pos = after + skip + len(w)
				continue
			}
			if !joined || len(groups) == 0 {
				groups = append(groups, nil)
			}
			groups[len(groups)-1] = append(groups[len(groups)-1], m)
			joined, pos = false, after
			if byRe.MatchString(tail) {
				break
			}
			continue
		}
		if len(groups) == 0 && !purpose {
			if m := purposeRe.FindString(rlow); m != "" {
				purpose, pos = true, pos+len(m)
				continue
			}
		}
		break
	}
	// Ro'yxat o'qilmagan nomda uzildi, lekin undan keyin «bilan birgalikda» kelsa, oxirgi guruh — hamkorlar.
	if n := len(groups); n > 1 && pos < len(low) && jointRe.MatchString(low[pos:]) {
		co = append(co, execs(groups[n-1], false)...)
		groups = groups[:n-1]
	}
	s := done()
	s.co = co
	return s
}

// skipTime matn boshidagi muddat iborasining uzunligi.
func skipTime(low string) int {
	if m := fromRe.FindString(low); m != "" {
		return len(m)
	}
	for _, r := range deadlineRules {
		if at := r.re.FindStringIndex(low); at != nil && at[0] == 0 {
			return at[1]
		}
	}
	return 0
}

var byAnyRe = regexp.MustCompile(` tomonidan\b`)

// performers ijrochilarni jumla boshidan, topilmasa keyingi jumlalar va «… tomonidan» dan qidiradi.
// «tomonidan» faqat majhul jumlada izlanadi: faol fe'lning egasi u emas.
func (x *Extractor) performers(text string, short map[string]Executor) subjects {
	s := x.subjects(text, short)
	if len(s.lead) > 0 || len(s.co) > 0 {
		return s
	}
	for i := 0; i+2 < len(text); i++ {
		if text[i] == '.' && text[i+1] == ' ' && i > 2 && text[i-2] != ' ' && text[i-2] != '.' {
			if s = x.subjects(text[i+2:], short); len(s.lead) > 0 {
				return s
			}
		}
	}
	low := strings.ToLower(text)
	if at := byAnyRe.FindStringIndex(low); at != nil && assigned(low) {
		// «tomonidan» ga eng uzoqdan yaqinlashib, unga tutashgan nomlar ro'yxatini topamiz.
		for i := max(0, at[0]-260); i < at[0]; i++ {
			if i > 0 && text[i-1] != ' ' {
				continue
			}
			m, ok := x.match(text[i:], low[i:], short)
			if !ok || i+m.size > at[0] {
				continue
			}
			if s = x.subjects(text[i:at[1]], short); len(s.lead) > 0 {
				return s
			}
		}
	}
	return subjects{}
}

// assigned majhul majburiyat: «Kompaniya tomonidan … shakllantiriladi», «… moliyalashtirilsin».
func assigned(low string) bool {
	return byAnyRe.MatchString(low) && (passiveOrder(low) || finiteRe.MatchString(low)) && !allowRe.MatchString(low) &&
		!byPhraseRe.MatchString(low)
}

// «vazirlik tomonidan tasdiqlanadigan ro'yxat» — topshiriq emas, aniqlovchi.
var byPhraseRe = regexp.MustCompile(` tomonidan (?:[^ ,.;:]+ ){0,3}?[^ ,.;:]+(?:digan|gan|lishi|nishi|etilishi)\b`)

var allowRe = regexp.MustCompile(`ruxsat |mumkin|rozilik |taqiqlan|hisoblanadi|hisoblansin`)

// --- hudud va yo'nalish ---

var provinceRe = regexp.MustCompile(`((?:[a-z']+(?:, | va | hamda ))*[a-z']+) viloyat`)
var listSepRe = regexp.MustCompile(`, | va | hamda `)

// RegionsIn matnda nomi keltirilgan hududlar.
func (x *Extractor) RegionsIn(text string) []int {
	low := strings.ToLower(text)
	var out []int
	add := func(id int) {
		if !slices.Contains(out, id) {
			out = append(out, id)
		}
	}
	for _, m := range provinceRe.FindAllStringSubmatch(low, -1) {
		for _, part := range listSepRe.Split(m[1], -1) {
			for _, r := range x.regions {
				if r.key == part && r.soato != 1726 && r.soato != 1735 {
					add(r.soato)
				}
			}
		}
	}
	if strings.Contains(low, "toshkent shahri") || strings.Contains(low, "toshkent shahar") {
		add(1726)
	}
	if strings.Contains(low, "qoraqalpog'iston respublikasi") {
		add(1735)
	}
	for _, d := range x.districts {
		if strings.Contains(low, d.key) {
			add(d.soato)
		}
	}
	slices.Sort(out)
	return out
}

// Classify matnni INDEX yo'nalishiga bog'laydi: kalit so'zlar soni eng ko'p yo'nalish.
func (x *Extractor) Classify(text string) string {
	low := " " + strings.ToLower(text) + " "
	best, code := 0, ""
	for _, l := range x.directions {
		n := 0
		for _, w := range l.words {
			n += strings.Count(low, w)
		}
		if n > best {
			best, code = n, l.code
		}
	}
	return code
}

// --- mablag' ---

var sourceRe = regexp.MustCompile(`(?:hisobidan|budjetidan|jamg'armasidan)(?:[ ,.;:]|$)`)

// breakers — moliyalashtirish manbasi nomidan oldin turadigan so'zlarning qo'shimchalari.
var breakers = []string{"da", "dan", "ga", "ni", "uchun", "qadar", "boshlab", "holda", "maqsadida", ",", ";", ":", ".", ")"}

// fundRe — ibora haqiqatan mablag' manbasini bildirishi («xarajatlarni qoplash hisobidan» emas).
var fundRe = regexp.MustCompile(`(?i)budjet|jamg'arma|mablag'|manba|grant|kredit|subsidiya|agentlig|tashabbuskor|bank`)

// findFunding «respublika budjeti mablag'lari hisobidan» kabi iborani ajratadi.
func findFunding(text string) string {
	for _, at := range sourceRe.FindAllStringIndex(text, -1) {
		if f := fundingBefore(text[:at[1]]); f != "" {
			return f
		}
	}
	return ""
}

// fundingBefore manbadan orqaga qarab, nomga tegishli bo'lmagan birinchi so'zgacha oladi.
func fundingBefore(text string) string {
	words := strings.Fields(strings.TrimRight(text, " ,.;:"))
	from := len(words) - 1
	for from > 0 && len(words)-from < 12 {
		w := strings.ToLower(words[from-1])
		if w == "orqali" || w == "—" || w == "xarajatlar" {
			break
		}
		if !strings.HasPrefix(w, "budjetdan") && slices.ContainsFunc(breakers, func(e string) bool { return strings.HasSuffix(w, e) }) {
			// «Savdoga ko'maklashish jamg'armasi», «foiz xarajatlarini kompensatsiya qilish jamg'armasi»:
			// harakat nomining to'ldiruvchisi ham jamg'arma nomiga kiradi.
			object := strings.HasSuffix(w, "ga") || strings.HasSuffix(w, "ni")
			verbal := strings.HasSuffix(words[from], "ish") || strings.HasSuffix(words[from], "lash") ||
				from+1 < len(words) && words[from+1] == "qilish"
			if !object || !verbal || !strings.Contains(strings.Join(words[from:], " "), "jamg'arma") {
				break
			}
		}
		from--
	}
	for from < len(words)-1 && (words[from] == "va" || words[from] == "hamda") {
		from++
	}
	out := strings.Join(words[from:], " ")
	if from == len(words)-1 || !fundRe.MatchString(out) || strings.HasPrefix(out, "mablag'") {
		return ""
	}
	return out
}

// --- topshiriqlar ---

type scope struct {
	lead, co []Executor
	deadline *Deadline
	context  string
	ordered  bool // ro'yxatning umumiy fe'li oxirgi bandda: «(a) …ni; (b) …ni ta'minlasin»
}

// Extract hujjatning asosiy qismidan topshiriqlarni ajratadi.
func (x *Extractor) Extract(d *Document) []Task {
	adopted, err := time.Parse(time.DateOnly, d.Adopted)
	if err != nil {
		return nil
	}
	titled := x.RegionsIn(d.Title)
	short := map[string]Executor{}
	var out []Task

	emit := func(n *node, sc scope, who subjects, details []string) {
		lead, co := who.lead, append(slices.Clone(who.co), sc.co...)
		if len(lead) == 0 {
			lead = sc.lead
		}
		if len(lead) == 0 {
			return
		}
		full := n.text + " " + strings.Join(details, " ")
		t := Task{Paragraph: n.index, Clause: n.clause, Context: sc.context, Text: n.text, Details: details,
			Deadline: findDeadline(n.text, strings.ToLower(n.text), adopted), Funding: findFunding(full)}
		if t.Deadline == nil || (t.Deadline.Kind == "year" && sc.deadline != nil) {
			if sc.deadline != nil {
				t.Deadline = sc.deadline
			}
		}
		for _, e := range append(slices.Clone(lead), co...) {
			if !slices.ContainsFunc(t.Executors, func(o Executor) bool { return o.Code == e.Code && (e.Code != "" || o.Name == e.Name) }) {
				t.Executors = append(t.Executors, e)
			}
		}
		t.Direction = x.Classify(full)
		if t.Direction == "" {
			t.Direction = x.Classify(sc.context)
		}
		t.Regions = x.RegionsIn(sc.context + " " + full)
		if len(t.Regions) == 0 {
			t.Regions = slices.Clone(titled)
		}
		for _, e := range t.Executors {
			if r, ok := khokimiyatRegion(e.Code); ok && !slices.Contains(t.Regions, r) {
				t.Regions = append(t.Regions, r)
			}
		}
		if slices.ContainsFunc(t.Executors, func(e Executor) bool { return e.Code == AllKhokimiyats }) {
			t.Regions, t.AllRegions = slices.Clone(titled), len(titled) == 0
		}
		slices.Sort(t.Regions)
		out = append(out, t)
	}

	var walk func(n *node, sc scope)
	walk = func(n *node, sc scope) {
		low := strings.ToLower(n.text)
		who := x.performers(n.text, short)
		x.learnShort(n.text, short)
		if len(n.children) > 0 && strings.HasSuffix(n.text, ":") {
			own := orders(low)
			if own && (len(who.lead) > 0 || len(sc.lead) > 0) {
				var details []string
				var separate []*node
				for _, c := range n.children {
					if x.independent(c, short) {
						separate = append(separate, c)
						continue
					}
					details = append(details, d.Paragraphs[c.index].Text)
					for _, g := range c.children {
						details = append(details, d.Paragraphs[g.index].Text)
					}
				}
				emit(n, sc, who, details)
				for _, c := range separate {
					walk(c, scope{context: n.text})
				}
				return
			}
			next := scope{lead: who.lead, co: who.co, deadline: findDeadline(n.text, low, adopted), context: n.text}
			if len(next.lead) == 0 {
				next.lead = sc.lead
				next.co = append(next.co, sc.co...)
			}
			if next.deadline == nil {
				next.deadline = sc.deadline
			}
			if sc.context != "" {
				next.context = sc.context + " " + n.text
			}
			for _, c := range n.children {
				next.ordered = next.ordered || orders(strings.ToLower(lastText(c)))
			}
			for _, c := range n.children {
				walk(c, next)
			}
			return
		}
		switch {
		case orders(low):
			emit(n, sc, who, nil)
		case len(who.lead) > 0 && (duty(low) && registered(who.lead) || assigned(low)):
			emit(n, sc, who, nil)
		case sc.ordered && len(sc.lead) > 0 && !passiveOrder(low) && !finiteRe.MatchString(low):
			emit(n, sc, who, nil)
		}
	}
	for _, n := range tree(d.Paragraphs) {
		walk(n, scope{})
	}
	return out
}

// registered ijrochilardan hech bo'lmasa bittasi reyestrda bormi. «Loyiha kompaniyasi … sotadi»
// kabi bitim shartlari davlat idorasiga berilgan topshiriq emas.
func registered(es []Executor) bool {
	return slices.ContainsFunc(es, func(e Executor) bool { return e.Code != "" })
}

// independent kichik bandning o'z ijrochisi va o'z topshirig'i borligini tekshiradi.
func (x *Extractor) independent(n *node, short map[string]Executor) bool {
	who := x.performers(n.text, short)
	if len(who.lead) == 0 {
		return false
	}
	low := strings.ToLower(lastText(n))
	return orders(low) || duty(low) && registered(who.lead) || assigned(strings.ToLower(n.text))
}

func lastText(n *node) string {
	if k := len(n.children); k > 0 {
		return n.text + " " + n.children[k-1].text
	}
	return n.text
}

// learnShort «(keyingi o'rinlarda — Direksiya)» qisqartmasini eslab qoladi.
func (x *Extractor) learnShort(text string, short map[string]Executor) {
	for i := 0; i < len(text); i++ {
		if text[i] != '(' {
			continue
		}
		m := shortRe.FindStringSubmatch(text[i:])
		if m == nil {
			continue
		}
		key := strings.Trim(m[1], " “”")
		if key == "" || key[0] < 'A' || key[0] > 'Z' {
			continue
		}
		before := strings.TrimSpace(text[:i])
		e := Executor{Name: key}
		for _, a := range x.names {
			if strings.HasSuffix(strings.ToLower(before), a.key) {
				e.Code, e.Name = a.code, a.name
				break
			}
		}
		if e.Code == "" && !orgLike(before) {
			continue
		}
		if e.Code == "" {
			if at := strings.LastIndex(before, "“"); at >= 0 && strings.Count(before[at:], "”") == 1 {
				e.Name = strings.NewReplacer("“", "", "”", "").Replace(before[at:])
			}
		}
		short[key] = e
	}
}

var orgEndRe = regexp.MustCompile(`(?:agentligi|markazi|jamg'armasi|direksiyasi|direksiyasi” davlat muassasasi|muassasasi|qo'mitasi|instituti|universiteti|kompaniyasi|AJ|DM|MCHJ)$`)

func orgLike(s string) bool { return orgEndRe.MatchString(strings.TrimRight(s, " ”")) }

func khokimiyat(soato int) string { return "h-" + strconv.Itoa(soato) }

func khokimiyatRegion(code string) (int, bool) {
	rest, ok := strings.CutPrefix(code, "h-")
	if !ok {
		return 0, false
	}
	n, err := strconv.Atoi(rest)
	return n, err == nil
}
