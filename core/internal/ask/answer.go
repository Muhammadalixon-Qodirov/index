package ask

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// writer bitta savolga javob tuzadi.
type writer struct {
	voice
	f      *facts
	db     *pgxpool.Pool
	who    Asker
	today  time.Time
	reader *Reader
}

const topRows = 5

func (w *writer) answer(ctx context.Context, q Query) (*Answer, error) {
	last := w.f.run.LastYear
	if q.Topic == TopicForecast || q.Topic == TopicRisk {
		return w.closed(ctx, q)
	}
	usesRun := q.Indicator == "" && q.Topic != TopicDocuments && q.Topic != TopicAbout && q.Topic != TopicDistrict && q.Topic != TopicNone
	if usesRun && q.Year != 0 && (q.Year < w.f.run.FirstYear || q.Year > last) {
		return w.none(w.say(
			fmt.Sprintf("%d-yil uchun rasmiy natija yo‘q. Hisob %d–%d yillarni qamraydi.", q.Year, w.f.run.FirstYear, last),
			fmt.Sprintf("За %d год официального результата нет. Расчёт охватывает %d–%d годы.", q.Year, w.f.run.FirstYear, last),
			fmt.Sprintf("There is no official result for %d. The calculation covers %d–%d.", q.Year, w.f.run.FirstYear, last))), nil
	}
	year := q.Year
	if year == 0 {
		year = last
	}
	switch q.Topic {
	case TopicRegion:
		return w.region(q, year), nil
	case TopicWeak, TopicStrong:
		return w.sides(ctx, q, year)
	case TopicValue:
		return w.value(ctx, q)
	case TopicRanking:
		if q.Indicator != "" {
			return w.value(ctx, q)
		}
		return w.ranking(q, year), nil
	case TopicCompare:
		if q.Indicator != "" {
			return w.value(ctx, q)
		}
		return w.compare(q, year), nil
	case TopicInequality:
		return w.inequality(q, year), nil
	case TopicChange:
		return w.change(ctx, q, year)
	case TopicNational:
		return w.national(ctx, q)
	case TopicDistrict:
		return w.district(ctx, q)
	case TopicDocuments:
		return w.documentsWithValue(ctx, q)
	case TopicAbout:
		return w.about(q), nil
	}
	return w.none(w.say("Bu savol bo‘yicha tizimda rasmiy ma’lumot topilmadi.",
		"По этому вопросу в системе нет официальных данных.", "The system has no official data on this question.")), nil
}

func (w *writer) none(text string) *Answer {
	return &Answer{Status: NoData, Text: []string{text}, Sources: []Source{}}
}

func (w *writer) reply(text ...string) *Answer {
	return &Answer{Status: Answered, Text: text, Sources: []Source{}}
}

func (w *writer) examples() []string {
	return [3][]string{
		{"Qaysi hudud eng past o‘rinda?", "Xorazmning zaif tomonlari nima?", "Samarqandda o‘rtacha ish haqi qancha?", "Hududlar orasidagi farq qisqaryaptimi?"},
		{"Какой регион на последнем месте?", "Слабые стороны Хорезма", "Какая средняя зарплата в Самарканде?", "Сокращается ли разрыв между регионами?"},
		{"Which region ranks last?", "What are the weak points of Khorezm?", "What is the average wage in Samarkand?", "Is the gap between regions shrinking?"},
	}[w.voice]
}

func (w *writer) runSource(page string, year int) Source {
	if year != w.f.run.LastYear && year != 0 {
		page += "?year=" + itoa(year)
	}
	return Source{"run", w.say(
		fmt.Sprintf("Rasmiy hisob sikli №%d, metodologiya %s", w.f.run.ID, w.f.run.Methodology),
		fmt.Sprintf("Официальный цикл расчёта №%d, методология %s", w.f.run.ID, w.f.run.Methodology),
		fmt.Sprintf("Official calculation run No. %d, methodology %s", w.f.run.ID, w.f.run.Methodology)), page}
}

func (w *writer) regionName(code int) string { return w.name(w.f.region(code).name) }

func (w *writer) rankOf(rank, of int) string {
	return w.say(fmt.Sprintf("%d hudud ichida %d-o‘rin", of, rank), fmt.Sprintf("%d-е место из %d регионов", rank, of),
		fmt.Sprintf("rank %d of %d regions", rank, of))
}

func (w *writer) direction(code string) string {
	n, _ := w.f.direction(code)
	return w.name(n)
}

// region — bitta hududning holati, yo'nalish ko'rsatilgan bo'lsa shu yo'nalish bo'yicha.
func (w *writer) region(q Query, year int) *Answer {
	code := q.Regions[0]
	name := w.regionName(code)
	page := "/regions/" + w.f.region(code).slug
	if q.Direction != "" {
		values := w.f.scoresAt(q.Direction, year)
		v, ok := values[code]
		dir := w.direction(q.Direction)
		if !ok {
			return w.none(w.say(
				fmt.Sprintf("%s, %d-yil: «%s» yo‘nalishi bo‘yicha rasmiy hisobda ma’lumot yo‘q.", name, year, dir),
				fmt.Sprintf("%s, %d год: по направлению «%s» в официальном расчёте данных нет.", name, year, dir),
				fmt.Sprintf("%s, %d: the official calculation has no data for “%s”.", name, year, dir)))
		}
		if flat(values) {
			a := w.flat(q.Direction, year)
			return a
		}
		list := order(values)
		a := w.reply(w.say(
			fmt.Sprintf("%s, %d-yil. %s: %s ball, %s. Hududlar o‘rtachasi %s ball.", name, year, dir, w.num(v, 1), w.rankOf(position(list, code), len(list)), w.num(mean(values), 1)),
			fmt.Sprintf("%s, %d год. %s: %s балла, %s. Среднее по регионам %s.", name, year, dir, w.num(v, 1), w.rankOf(position(list, code), len(list)), w.num(mean(values), 1)),
			fmt.Sprintf("%s, %d. %s: %s points, %s. The regional mean is %s.", name, year, dir, w.num(v, 1), w.rankOf(position(list, code), len(list)), w.num(mean(values), 1))))
		a.Sources = append(a.Sources, w.runSource("/directions/"+q.Direction, year))
		return a
	}
	p := w.f.hithi[code][year]
	values := w.f.hithiAt(year)
	a := w.reply(w.say(
		fmt.Sprintf("%s, %d-yil: HITHI %s ball, %s. Hududlar o‘rtachasi %s ball. Toifasi %s (%s).", name, year, w.num(p.value, 1), w.rankOf(p.rank, len(values)), w.num(mean(values), 1), p.cluster, w.name(w.f.tiers[p.cluster])),
		fmt.Sprintf("%s, %d год: HITHI %s балла, %s. Среднее по регионам %s. Группа %s (%s).", name, year, w.num(p.value, 1), w.rankOf(p.rank, len(values)), w.num(mean(values), 1), p.cluster, w.name(w.f.tiers[p.cluster])),
		fmt.Sprintf("%s, %d: HITHI %s points, %s. The regional mean is %s. Tier %s (%s).", name, year, w.num(p.value, 1), w.rankOf(p.rank, len(values)), w.num(mean(values), 1), p.cluster, w.name(w.f.tiers[p.cluster]))))
	if before, ok := w.f.hithi[code][year-1]; ok {
		d := p.value - before.value
		a.Text = append(a.Text, w.say(
			fmt.Sprintf("O‘tgan yilga nisbatan %s ball.", w.signed(d, 1)), fmt.Sprintf("К прошлому году: %s балла.", w.signed(d, 1)), fmt.Sprintf("Change on the previous year: %s points.", w.signed(d, 1))))
	}
	strong, weak := w.gaps(code, year)
	if len(strong) > 0 {
		a.Text = append(a.Text, w.say("Eng kuchli tomoni: ", "Сильная сторона: ", "Strongest side: ")+w.gap(strong[0])+".")
	}
	if len(weak) > 0 {
		a.Text = append(a.Text, w.say("Eng zaif tomoni: ", "Слабая сторона: ", "Weakest side: ")+w.gap(weak[0])+".")
	}
	a.Sources = append(a.Sources, w.runSource(page, year))
	return a
}

// flat hududlarni farqlamaydigan yo'nalish haqida ochiq aytadi.
func (w *writer) flat(dir string, year int) *Answer {
	name := w.direction(dir)
	a := w.none(w.say(
		fmt.Sprintf("«%s» yo‘nalishi rasmiy hisobda hududlarni deyarli farqlamaydi: boshlang‘ich ma’lumotda ko‘p hududning qiymati yo‘q. Shuning uchun bu yo‘nalish bo‘yicha o‘rin aytib bo‘lmaydi.", name),
		fmt.Sprintf("Направление «%s» в официальном расчёте почти не различает регионы: в исходных данных нет значений по многим регионам. Поэтому место по нему назвать нельзя.", name),
		fmt.Sprintf("In the official calculation, “%s” hardly distinguishes the regions: the source data lacks values for many of them. A rank would therefore be meaningless.", name)))
	a.Sources = append(a.Sources, w.runSource("/directions/"+dir, year))
	return a
}

type gapTo struct {
	dir         string
	score, diff float64
}

// gaps hudud ballining har bir yo'nalishda o'rtachadan farqi: kuchli tomonlar va zaif tomonlar.
func (w *writer) gaps(code, year int) (strong, weak []gapTo) {
	for _, d := range w.f.directions {
		values := w.f.scoresAt(d.code, year)
		v, ok := values[code]
		if !ok || flat(values) {
			continue
		}
		g := gapTo{d.code, v, v - mean(values)}
		if g.diff > 0 {
			strong = append(strong, g)
		} else {
			weak = append(weak, g)
		}
	}
	bySize := func(a, b gapTo) int {
		if x, y := a.diff*a.diff, b.diff*b.diff; x != y {
			if x > y {
				return -1
			}
			return 1
		}
		return strings.Compare(a.dir, b.dir)
	}
	slices.SortFunc(strong, bySize)
	slices.SortFunc(weak, bySize)
	return strong, weak
}

func (w *writer) gap(g gapTo) string {
	return w.say(
		fmt.Sprintf("%s, %s ball (o‘rtachadan %s)", w.direction(g.dir), w.num(g.score, 1), w.signed(g.diff, 1)),
		fmt.Sprintf("%s, %s балла (%s к среднему)", w.direction(g.dir), w.num(g.score, 1), w.signed(g.diff, 1)),
		fmt.Sprintf("%s, %s points (%s vs the mean)", w.direction(g.dir), w.num(g.score, 1), w.signed(g.diff, 1)))
}

func (w *writer) sides(ctx context.Context, q Query, year int) (*Answer, error) {
	code := q.Regions[0]
	name := w.regionName(code)
	strong, weak := w.gaps(code, year)
	list := weak
	if q.Topic == TopicStrong {
		list = strong
	}
	src := w.runSource("/regions/"+w.f.region(code).slug, year)
	if len(list) == 0 {
		a := w.reply(w.say(fmt.Sprintf("%s, %d-yil: bunday yo‘nalish yo‘q.", name, year), fmt.Sprintf("%s, %d год: таких направлений нет.", name, year), fmt.Sprintf("%s, %d: there are no such directions.", name, year)))
		a.Sources = append(a.Sources, src)
		return a, nil
	}
	head := w.say("%s, %d-yil. O‘rtachadan eng orqada qolgan yo‘nalishlar:", "%s, %d год. Сильнее всего отстают от среднего:", "%s, %d. Directions furthest below the mean:")
	if q.Topic == TopicStrong {
		head = w.say("%s, %d-yil. O‘rtachadan yuqori yo‘nalishlar:", "%s, %d год. Направления выше среднего:", "%s, %d. Directions above the mean:")
	}
	a := w.reply(fmt.Sprintf(head, name, year))
	t := &Table{Columns: []string{w.say("Yo‘nalish", "Направление", "Direction"), w.say("Ball", "Балл", "Score"), w.say("O‘rtachadan farq", "Отличие от среднего", "Difference from mean")}}
	for _, g := range list[:min(len(list), topRows)] {
		t.Rows = append(t.Rows, []string{w.direction(g.dir), w.num(g.score, 1), w.signed(g.diff, 1)})
	}
	a.Table = t
	a.Sources = append(a.Sources, src)
	if q.Topic == TopicWeak {
		low, err := w.lowest(ctx, code, year, list[0].dir)
		if err != nil {
			return nil, err
		}
		if low != "" {
			a.Text = append(a.Text, w.say(
				fmt.Sprintf("«%s» ballini eng ko‘p pasaytirgan ko‘rsatkichlar: %s.", w.direction(list[0].dir), low),
				fmt.Sprintf("Балл «%s» сильнее всего снижают показатели: %s.", w.direction(list[0].dir), low),
				fmt.Sprintf("Indicators that lower “%s” the most: %s.", w.direction(list[0].dir), low)))
		}
	}
	if q.Advice {
		a.Text = append(a.Text, w.say(
			"Avval shu yo‘nalishlarga e’tibor berish kerak. Qaysi chora muhimroq ekanini kabinetdagi strategik kompas ko‘rsatadi, qaror esa mas’ul organda.",
			"В первую очередь внимание нужно этим направлениям. Какие меры важнее, показывает стратегический компас в кабинете, а решение принимает ответственный орган.",
			"These directions need attention first. The strategic compass in the closed section shows which measures matter most; the decision rests with the responsible body."))
	}
	if q.Why {
		a.Text = append(a.Text, w.say(
			"Tizim qaysi ko‘rsatkich ballni pasaytirganini ko‘rsatadi, lekin uning hayotdagi sababini isbotlamaydi.",
			"Система показывает, какие показатели снизили балл, но не доказывает причину в жизни.",
			"The system shows which indicators lowered the score; it does not prove the real-world cause."))
	}
	return a, nil
}

// lowest yo'nalishdagi eng past balli uchta ko'rsatkich.
func (w *writer) lowest(ctx context.Context, region, year int, dir string) (string, error) {
	rows, err := w.db.Query(ctx, `
		SELECT i.name_uz, coalesce(i.name_ru, i.name_uz), coalesce(i.name_en, i.name_uz), s.score
		FROM calc.indicator_score s JOIN ref.indicator i ON i.code = s.indicator
		WHERE s.run_id = $1 AND s.region = $2 AND s.year = $3 AND i.direction = $4 AND s.score IS NOT NULL AND s.score < 50
		ORDER BY s.score, i.ordinal LIMIT 3`, w.f.run.ID, region, year, dir)
	if err != nil {
		return "", err
	}
	var out []string
	var n names
	var score float64
	_, err = pgx.ForEachRow(rows, []any{&n[0], &n[1], &n[2], &score}, func() error {
		out = append(out, fmt.Sprintf("%s (%s)", w.name(n), w.num(score, 0)))
		return nil
	})
	return strings.Join(out, "; "), err
}

func (w *writer) ranking(q Query, year int) *Answer {
	values, label, page := w.f.hithiAt(year), "HITHI", "/"
	if q.Direction != "" {
		values, label, page = w.f.scoresAt(q.Direction, year), w.direction(q.Direction), "/directions/"+q.Direction
		if flat(values) {
			return w.flat(q.Direction, year)
		}
	}
	list := order(values)
	a := w.reply(w.headline(label, year, list, q.Order, func(v float64) string {
		return w.num(v, 1) + " " + w.say("ball", "балла", "points")
	}))
	a.regions = picks(list, q.Order)
	a.Table = w.rows(list, q.Order, w.say("Ball", "Балл", "Score"), func(v float64) string { return w.num(v, 1) })
	a.Sources = append(a.Sources, w.runSource(page, year))
	return a
}

func (w *writer) headline(label string, year int, list []ranked, dir string, show func(float64) string) string {
	x, far := list[0], list[len(list)-1]
	if dir == "low" {
		x, far = far, x
		return w.say(
			fmt.Sprintf("%s, %d-yil: eng past — %s, %s. Eng yuqori — %s, %s.", label, year, w.regionName(x.code), show(x.value), w.regionName(far.code), show(far.value)),
			fmt.Sprintf("%s, %d год: ниже всех %s, %s. Выше всех %s, %s.", label, year, w.regionName(x.code), show(x.value), w.regionName(far.code), show(far.value)),
			fmt.Sprintf("%s, %d: lowest is %s, %s. Highest is %s, %s.", label, year, w.regionName(x.code), show(x.value), w.regionName(far.code), show(far.value)))
	}
	return w.say(
		fmt.Sprintf("%s, %d-yil: eng yuqori — %s, %s. Eng past — %s, %s.", label, year, w.regionName(x.code), show(x.value), w.regionName(far.code), show(far.value)),
		fmt.Sprintf("%s, %d год: выше всех %s, %s. Ниже всех %s, %s.", label, year, w.regionName(x.code), show(x.value), w.regionName(far.code), show(far.value)),
		fmt.Sprintf("%s, %d: highest is %s, %s. Lowest is %s, %s.", label, year, w.regionName(x.code), show(x.value), w.regionName(far.code), show(far.value)))
}

// picks jadvaldagi tartibda hudud kodlari.
func picks(list []ranked, dir string) []int {
	out := make([]int, 0, len(list))
	for _, x := range list {
		out = append(out, x.code)
	}
	if dir == "low" {
		slices.Reverse(out)
	}
	return out
}

func (w *writer) rows(list []ranked, dir, column string, show func(float64) string) *Table {
	t := &Table{Columns: []string{w.say("O‘rin", "Место", "Rank"), w.say("Hudud", "Регион", "Region"), column}}
	for i := range min(len(list), topRows) {
		at := i
		if dir == "low" {
			at = len(list) - 1 - i
		}
		t.Rows = append(t.Rows, []string{itoa(at + 1), w.regionName(list[at].code), show(list[at].value)})
	}
	return t
}

// value — ko'rsatkichning asl qiymati: hududda, hududlar orasida yoki ro'yxatda.
func (w *writer) value(ctx context.Context, q Query) (*Answer, error) {
	s, err := loadSeries(ctx, w.db, q.Indicator)
	if err != nil {
		return nil, err
	}
	name := w.name(s.name)
	year := q.Year
	if year == 0 {
		year = s.lastYear(0)
	}
	src := w.indicatorSource(s)
	values := s.values[year]
	missing := func(where string) *Answer {
		a := w.none(w.say(fmt.Sprintf("%s: %s, %d-yil uchun ma’lumot yo‘q. Tizimdagi ma’lumot: %s.", name, where, year, s.period()),
			fmt.Sprintf("%s: %s, за %d год данных нет. Данные в системе: %s.", name, where, year, s.period()),
			fmt.Sprintf("%s: %s, no data for %d. Data in the system: %s.", name, where, year, s.period())))
		a.Sources = append(a.Sources, src)
		return a
	}
	if len(values) == 0 {
		return missing(w.say("hududlar", "регионы", "regions")), nil
	}
	list := order(values)
	show := func(v float64) string { return w.with(v, s.unit) }
	var a *Answer
	if len(q.Regions) == 0 {
		if list[0].value == list[len(list)-1].value {
			return missing(w.say("hududlar", "регионы", "regions")), nil
		}
		dir := q.Order
		if dir == "" {
			dir = "high"
		}
		a = w.reply(w.headline(name, year, list, dir, show))
		a.regions = picks(list, dir)
		a.Table = w.rows(list, dir, w.say("Qiymat", "Значение", "Value"), show)
	} else {
		a = w.reply()
		a.regions = picks(slices.DeleteFunc(slices.Clone(list), func(x ranked) bool { return !slices.Contains(q.Regions, x.code) }), q.Order)
		for _, code := range q.Regions {
			v, ok := values[code]
			if !ok {
				return missing(w.regionName(code)), nil
			}
			a.Text = append(a.Text, w.say(
				fmt.Sprintf("%s, %d-yil. %s: %s. Qiymat kattaligi bo‘yicha %s.", w.regionName(code), year, name, show(v), w.rankOf(position(list, code), len(list))),
				fmt.Sprintf("%s, %d год. %s: %s. По величине значения %s.", w.regionName(code), year, name, show(v), w.rankOf(position(list, code), len(list))),
				fmt.Sprintf("%s, %d. %s: %s. By size of the value, %s.", w.regionName(code), year, name, show(v), w.rankOf(position(list, code), len(list)))))
		}
		if len(q.Regions) == 1 {
			if b, ok := s.values[year-1][q.Regions[0]]; ok {
				a.Text = append(a.Text, w.say(fmt.Sprintf("%d-yilda %s edi.", year-1, show(b)), fmt.Sprintf("В %d году было %s.", year-1, show(b)), fmt.Sprintf("In %d it was %s.", year-1, show(b))))
			}
			n, err := w.people(ctx, q.Indicator, q.Regions[0], year)
			if err != nil {
				return nil, err
			}
			if n != "" {
				a.Text = append(a.Text, n)
			}
		}
		if len(q.Regions) == 2 {
			hi, lo := q.Regions[0], q.Regions[1]
			if values[hi] < values[lo] {
				hi, lo = lo, hi
			}
			if values[lo] > 0 && values[hi] > values[lo] {
				x := w.num(values[hi]/values[lo], 2)
				a.Text = append(a.Text, w.say(
					fmt.Sprintf("%s qiymati %s qiymatidan %s barobar katta.", w.regionName(hi), w.regionName(lo), x),
					fmt.Sprintf("%s: значение в %s раза больше, чем %s.", w.regionName(hi), x, w.regionName(lo)),
					fmt.Sprintf("The value for %s is %s times that of %s.", w.regionName(hi), x, w.regionName(lo))))
			}
		}
	}
	if s.total {
		a.Text = append(a.Text, w.say(
			"Bu umumiy son: aholisi ko‘p hudud odatda yuqori turadi. Aholi soniga nisbatan o‘rin boshqacha bo‘lishi mumkin.",
			"Это общее количество: регион с большим населением обычно стоит выше. В расчёте на жителя порядок может быть другим.",
			"This is a total: regions with more people usually rank higher. The order per resident may differ."))
	}
	a.Sources = append(a.Sources, src)
	return a, nil
}

func (w *writer) indicatorSource(s *series) Source {
	label := s.code + ", " + w.name(s.name)
	if s.dataset != 0 {
		label += w.say(fmt.Sprintf(". SIAT, %d-to‘plam", s.dataset), fmt.Sprintf(". SIAT, набор %d", s.dataset), fmt.Sprintf(". SIAT, dataset %d", s.dataset))
	}
	return Source{"indicator", label, "/indicators/" + s.code}
}

func (w *writer) compare(q Query, year int) *Answer {
	t := &Table{Columns: []string{w.say("Ko‘rsatkich", "Показатель", "Measure")}}
	slugs := make([]string, 0, len(q.Regions))
	for _, r := range q.Regions {
		t.Columns = append(t.Columns, w.regionName(r))
		slugs = append(slugs, "r="+w.f.region(r).slug)
	}
	main, label := w.f.hithiAt(year), "HITHI"
	row := func(name string, values map[int]float64) {
		cells := []string{name}
		for _, r := range q.Regions {
			if v, ok := values[r]; ok {
				cells = append(cells, w.num(v, 1))
			} else {
				cells = append(cells, "—")
			}
		}
		t.Rows = append(t.Rows, cells)
	}
	page := "/compare"
	if q.Direction != "" {
		main, label, page = w.f.scoresAt(q.Direction, year), w.direction(q.Direction), "/directions/"+q.Direction
		if flat(main) {
			return w.flat(q.Direction, year)
		}
		row(label, main)
	}
	row("HITHI", w.f.hithiAt(year))
	if q.Direction == "" {
		for _, d := range w.f.directions {
			if v := w.f.scoresAt(d.code, year); !flat(v) {
				row(w.name(d.name), v)
			}
		}
	}
	mine := map[int]float64{}
	for _, r := range q.Regions {
		if v, ok := main[r]; ok {
			mine[r] = v
		}
	}
	if len(mine) < 2 {
		return w.none(w.say("Solishtirish uchun ma’lumot yetarli emas.", "Недостаточно данных для сравнения.", "There is not enough data to compare."))
	}
	list := order(mine)
	hi, lo := list[0], list[len(list)-1]
	a := w.reply(w.say(
		fmt.Sprintf("%s, %d-yil: %s %s ball, %s %s ball. Farq %s ball.", label, year, w.regionName(hi.code), w.num(hi.value, 1), w.regionName(lo.code), w.num(lo.value, 1), w.num(hi.value-lo.value, 1)),
		fmt.Sprintf("%s, %d год: %s %s балла, %s %s балла. Разница %s балла.", label, year, w.regionName(hi.code), w.num(hi.value, 1), w.regionName(lo.code), w.num(lo.value, 1), w.num(hi.value-lo.value, 1)),
		fmt.Sprintf("%s, %d: %s %s points, %s %s points. The difference is %s points.", label, year, w.regionName(hi.code), w.num(hi.value, 1), w.regionName(lo.code), w.num(lo.value, 1), w.num(hi.value-lo.value, 1))))
	a.Table, a.regions = t, picks(list, "high")
	a.Sources = append(a.Sources, w.runSource(page, year))
	return a
}

var levels = map[string]names{
	"very_low": {"juda past tengsizlik", "очень низкое неравенство", "very low inequality"}, "low": {"past tengsizlik", "низкое неравенство", "low inequality"},
	"medium": {"o‘rta tengsizlik", "среднее неравенство", "medium inequality"}, "high": {"yuqori tengsizlik", "высокое неравенство", "high inequality"},
	"critical": {"kritik tengsizlik", "критическое неравенство", "critical inequality"},
}

func (w *writer) inequality(q Query, year int) *Answer {
	p := w.f.iti[year]
	from := q.From
	if from < w.f.run.FirstYear || from >= year {
		from = w.f.run.FirstYear
	}
	a := w.reply(w.say(
		fmt.Sprintf("%d-yilda tengsizlik indeksi (ITI) %s ball: %s. Ball qancha yuqori bo‘lsa, hududlar orasidagi farq shuncha kichik.", year, w.num(p.value, 1), w.name(levels[p.level])),
		fmt.Sprintf("Индекс неравенства (ITI) в %d году: %s балла, %s. Чем выше балл, тем меньше разрыв между регионами.", year, w.num(p.value, 1), w.name(levels[p.level])),
		fmt.Sprintf("The inequality index (ITI) in %d is %s points: %s. A higher score means a smaller gap between regions.", year, w.num(p.value, 1), w.name(levels[p.level]))))
	if b, ok := w.f.iti[from]; ok && from < year {
		d := p.value - b.value
		switch {
		case d <= -0.5:
			a.Text = append(a.Text, w.say(fmt.Sprintf("%d-yilda %s ball edi (%s). Demak, bu davrda farq kengaygan.", from, w.num(b.value, 1), w.signed(d, 1)),
				fmt.Sprintf("В %d году было %s балла (%s). Значит, за этот период разрыв вырос.", from, w.num(b.value, 1), w.signed(d, 1)),
				fmt.Sprintf("In %d it was %s points (%s). So the gap widened over this period.", from, w.num(b.value, 1), w.signed(d, 1))))
		case d >= 0.5:
			a.Text = append(a.Text, w.say(fmt.Sprintf("%d-yilda %s ball edi (%s). Demak, bu davrda farq qisqargan.", from, w.num(b.value, 1), w.signed(d, 1)),
				fmt.Sprintf("В %d году было %s балла (%s). Значит, за этот период разрыв сократился.", from, w.num(b.value, 1), w.signed(d, 1)),
				fmt.Sprintf("In %d it was %s points (%s). So the gap narrowed over this period.", from, w.num(b.value, 1), w.signed(d, 1))))
		default:
			a.Text = append(a.Text, w.say(fmt.Sprintf("%d-yilda %s ball edi: farq deyarli o‘zgarmagan.", from, w.num(b.value, 1)),
				fmt.Sprintf("В %d году было %s балла: разрыв почти не изменился.", from, w.num(b.value, 1)),
				fmt.Sprintf("In %d it was %s points: the gap has hardly changed.", from, w.num(b.value, 1))))
		}
	}
	if b, ok := w.f.iti[year-1]; ok {
		a.Text = append(a.Text, w.say(fmt.Sprintf("O‘tgan yilga nisbatan %s ball.", w.signed(p.value-b.value, 1)),
			fmt.Sprintf("К прошлому году: %s балла.", w.signed(p.value-b.value, 1)), fmt.Sprintf("Change on the previous year: %s points.", w.signed(p.value-b.value, 1))))
	}
	if list := order(w.f.hithiAt(year)); len(list) > 1 {
		hi, lo := list[0], list[len(list)-1]
		a.Text = append(a.Text, w.say(
			fmt.Sprintf("Eng yuqori va eng past HITHI orasi %s ball: %s va %s.", w.num(hi.value-lo.value, 1), w.regionName(hi.code), w.regionName(lo.code)),
			fmt.Sprintf("Между самым высоким и самым низким HITHI %s балла: %s и %s.", w.num(hi.value-lo.value, 1), w.regionName(hi.code), w.regionName(lo.code)),
			fmt.Sprintf("The highest and lowest HITHI are %s points apart: %s and %s.", w.num(hi.value-lo.value, 1), w.regionName(hi.code), w.regionName(lo.code))))
	}
	a.Sources = append(a.Sources, w.runSource("/inequality", year))
	return a
}

// change — ikki yil orasidagi o'zgarish.
// known tanlangan hududning (tanlanmagan bo'lsa, birorta hududning) qiymati borligini tekshiradi.
func known(values map[int]float64, regions []int) bool {
	if len(regions) == 0 {
		return len(values) > 0
	}
	_, ok := values[regions[0]]
	return ok
}

func (w *writer) change(ctx context.Context, q Query, year int) (*Answer, error) {
	get, label := w.f.hithiAt, "HITHI"
	show, diff := func(v float64) string { return w.num(v, 1) }, func(v float64) string { return w.signed(v, 1) }
	first, page := w.f.run.FirstYear, "/"
	src := w.runSource(page, year)
	if q.Direction != "" {
		get, label = func(y int) map[int]float64 { return w.f.scoresAt(q.Direction, y) }, w.direction(q.Direction)
		src = w.runSource("/directions/"+q.Direction, year)
		if flat(get(year)) {
			return w.flat(q.Direction, year), nil
		}
	} else if len(q.Regions) > 0 {
		src = w.runSource("/regions/"+w.f.region(q.Regions[0]).slug, year)
	}
	if q.Indicator != "" {
		s, err := loadSeries(ctx, w.db, q.Indicator)
		if err != nil {
			return nil, err
		}
		get, label, src = func(y int) map[int]float64 { return s.values[y] }, w.name(s.name), w.indicatorSource(s)
		show = func(v float64) string { return w.with(v, s.unit) }
		diff = func(v float64) string { return w.delta(v, s.unit) }
		if q.Year == 0 {
			year = s.lastYear(0)
		}
	}
	from := q.From
	if from == 0 || from >= year {
		from = first
		// Ko'rsatkich keyinroq boshlangan bo'lsa, birinchi ma'lumotli yildan.
		for q.Indicator != "" && q.From == 0 && from < year-1 && !known(get(from), q.Regions) {
			from++
		}
	}
	a0, a1 := get(from), get(year)
	if len(q.Regions) > 0 {
		code := q.Regions[0]
		b, ok0 := a0[code]
		v, ok1 := a1[code]
		if !ok0 || !ok1 {
			a := w.none(w.say(fmt.Sprintf("%s, %s: %d va %d-yillarni solishtirish uchun ma’lumot yetarli emas.", w.regionName(code), label, from, year),
				fmt.Sprintf("%s, %s: недостаточно данных, чтобы сравнить %d и %d годы.", w.regionName(code), label, from, year),
				fmt.Sprintf("%s, %s: not enough data to compare %d and %d.", w.regionName(code), label, from, year)))
			a.Sources = append(a.Sources, src)
			return a, nil
		}
		a := w.reply(w.say(
			fmt.Sprintf("%s, %s: %d-yilda %s, %d-yilda %s. O‘zgarish %s.", w.regionName(code), label, from, show(b), year, show(v), diff(v-b)),
			fmt.Sprintf("%s, %s: в %d году %s, в %d году %s. Изменение %s.", w.regionName(code), label, from, show(b), year, show(v), diff(v-b)),
			fmt.Sprintf("%s, %s: %s in %d, %s in %d. Change %s.", w.regionName(code), label, show(b), from, show(v), year, diff(v-b))))
		p0, p1 := position(order(a0), code), position(order(a1), code)
		a.Text = append(a.Text, w.say(fmt.Sprintf("O‘rni: %d-yilda %d, %d-yilda %d.", from, p0, year, p1), fmt.Sprintf("Место: %d в %d году, %d в %d году.", p0, from, p1, year),
			fmt.Sprintf("Rank: %d in %d, %d in %d.", p0, from, p1, year)))
		t := &Table{Columns: []string{w.say("Yil", "Год", "Year"), label}}
		for y := from; y <= year; y++ {
			if x, ok := get(y)[code]; ok {
				t.Rows = append(t.Rows, []string{itoa(y), show(x)})
			}
		}
		a.Table, a.Sources = t, append(a.Sources, src)
		return a, nil
	}
	moved := map[int]float64{}
	for r, v := range a1 {
		if b, ok := a0[r]; ok {
			moved[r] = v - b
		}
	}
	if len(moved) < 2 {
		a := w.none(w.say("Bu davr uchun ma’lumot yetarli emas.", "Недостаточно данных за этот период.", "There is not enough data for this period."))
		a.Sources = append(a.Sources, src)
		return a, nil
	}
	list := order(moved)
	period := fmt.Sprintf("%s, %d–%d", label, from, year)
	hi, lo := list[0], list[len(list)-1]
	a := w.reply(w.say(
		fmt.Sprintf("%s: eng ko‘p oshgan — %s, %s. Eng kam o‘zgargan yoki pasaygan — %s, %s.", period, w.regionName(hi.code), diff(hi.value), w.regionName(lo.code), diff(lo.value)),
		fmt.Sprintf("%s: сильнее всего вырос показатель: %s, %s. Меньше всего или со снижением: %s, %s.", period, w.regionName(hi.code), diff(hi.value), w.regionName(lo.code), diff(lo.value)),
		fmt.Sprintf("%s: the largest rise is in %s, %s. The smallest rise or a fall is in %s, %s.", period, w.regionName(hi.code), diff(hi.value), w.regionName(lo.code), diff(lo.value))))
	a.regions = picks(list, q.Order)
	a.Table = w.rows(list, q.Order, w.say("O‘zgarish", "Изменение", "Change"), diff)
	a.Sources = append(a.Sources, src)
	return a, nil
}

// districtRanking — bitta ko'rsatkich bo'yicha eng yuqori yoki eng past tumanlar.
func (w *writer) districtRanking(ctx context.Context, q Query) (*Answer, error) {
	if q.Metric == "" {
		return w.none(w.say(
			"Bu ko‘rsatkich tumanlar kesimida tizimda yo‘q. Tumanlar bo‘yicha ish haqi, ishsizlik, shifokorlar, investitsiya, ichimlik suvi va boshqa 10 ta ko‘rsatkich bor.",
			"По районам такого показателя в системе нет. Есть зарплата, безработица, врачи, инвестиции, питьевая вода и ещё 10 показателей.",
			"The system has no such measure by district. It has wages, unemployment, doctors, investment, drinking water and 10 more.")), nil
	}
	region := 0
	if len(q.Regions) > 0 {
		region = q.Regions[0]
	}
	rows, err := w.db.Query(ctx, `
		WITH y AS (SELECT max(year) AS year FROM obs.district_observation WHERE metric = $1 AND ($2 = 0 OR year = $2))
		SELECT m.name_uz, m.name_ru, m.name_en, m.unit_uz, y.year, d.code, d.name_uz, d.name_ru, d.name_en, d.region, o.value
		FROM y JOIN obs.district_observation o ON o.metric = $1 AND o.year = y.year
		JOIN ref.district d ON d.code = o.district JOIN ref.district_metric m ON m.code = $1
		WHERE $3 = 0 OR d.region = $3
		ORDER BY CASE WHEN $4 = 'low' THEN o.value ELSE -o.value END, d.code LIMIT 5`, q.Metric, q.Year, region, q.Order)
	if err != nil {
		return nil, err
	}
	t := &Table{Columns: []string{w.say("Tuman", "Район", "District"), w.say("Hudud", "Регион", "Region"), w.say("Qiymat", "Значение", "Value")}}
	var m, n names
	var unit string
	var year, code, in int
	var codes []int
	var v float64
	if _, err := pgx.ForEachRow(rows, []any{&m[0], &m[1], &m[2], &unit, &year, &code, &n[0], &n[1], &n[2], &in, &v}, func() error {
		codes = append(codes, code)
		t.Rows = append(t.Rows, []string{w.name(n), w.regionName(in), w.with(v, unit)})
		return nil
	}); err != nil {
		return nil, err
	}
	if len(t.Rows) == 0 {
		return w.none(w.say("Bu yil uchun tumanlar bo‘yicha ma’lumot yo‘q.", "За этот год данных по районам нет.", "There is no district data for this year.")), nil
	}
	x := t.Rows[0]
	a := w.reply(w.say(
		fmt.Sprintf("%s, %d-yil, tumanlar va shaharlar: %s — %s (%s), %s.", w.name(m), year, map[bool]string{true: "eng past", false: "eng yuqori"}[q.Order == "low"], x[0], x[1], x[2]),
		fmt.Sprintf("%s, %d год, районы и города: %s %s (%s), %s.", w.name(m), year, map[bool]string{true: "ниже всех", false: "выше всех"}[q.Order == "low"], x[0], x[1], x[2]),
		fmt.Sprintf("%s, %d, districts and cities: %s is %s (%s), %s.", w.name(m), year, map[bool]string{true: "lowest", false: "highest"}[q.Order == "low"], x[0], x[1], x[2])))
	a.Table, a.districts = t, codes
	a.Sources = append(a.Sources, Source{"district", w.say("Tumanlar bazasi, SIAT", "База районов, SIAT", "District database, SIAT"), "/districts?metric=" + q.Metric})
	return a, nil
}

func (w *writer) district(ctx context.Context, q Query) (*Answer, error) {
	if q.District == 0 {
		return w.districtRanking(ctx, q)
	}
	var n names
	var region int
	if err := w.db.QueryRow(ctx, `SELECT region, name_uz, name_ru, name_en FROM ref.district WHERE code = $1`, q.District).Scan(&region, &n[0], &n[1], &n[2]); err != nil {
		return nil, err
	}
	rows, err := w.db.Query(ctx, `
		SELECT m.code, m.name_uz, m.name_ru, m.name_en, m.unit_uz, o.year, o.value,
			(SELECT percentile_cont(0.5) WITHIN GROUP (ORDER BY p.value) FROM obs.district_observation p WHERE p.metric = o.metric AND p.year = o.year)
		FROM ref.district_metric m
		JOIN LATERAL (SELECT * FROM obs.district_observation x WHERE x.metric = m.code AND x.district = $1 AND ($3 = 0 OR x.year = $3)
			ORDER BY x.year DESC LIMIT 1) o ON true
		WHERE $2 = '' OR m.code = $2 ORDER BY m.sort`, q.District, q.Metric, q.Year)
	if err != nil {
		return nil, err
	}
	title := w.name(n) + ", " + w.regionName(region)
	t := &Table{Columns: []string{w.say("Ko‘rsatkich", "Показатель", "Measure"), w.say("Yil", "Год", "Year"), w.say("Qiymat", "Значение", "Value"), w.say("Tumanlar medianasi", "Медиана районов", "District median")}}
	var code, unit string
	var m names
	var year int
	var v, median float64
	if _, err := pgx.ForEachRow(rows, []any{&code, &m[0], &m[1], &m[2], &unit, &year, &v, &median}, func() error {
		t.Rows = append(t.Rows, []string{w.name(m), itoa(year), w.with(v, unit), w.raw(median)})
		return nil
	}); err != nil {
		return nil, err
	}
	src := Source{"district", w.say("Tumanlar bazasi, SIAT", "База районов, SIAT", "District database, SIAT"),
		fmt.Sprintf("/districts?region=%s&a=%d", w.f.region(region).slug, q.District)}
	if len(t.Rows) == 0 {
		a := w.none(w.say(title+": so‘ralgan ma’lumot yo‘q.", title+": запрошенных данных нет.", title+": no such data."))
		a.Sources = append(a.Sources, src)
		return a, nil
	}
	if len(t.Rows) == 1 {
		r := t.Rows[0]
		a := w.reply(w.say(fmt.Sprintf("%s, %s-yil. %s: %s. Tumanlar medianasi %s.", title, r[1], r[0], r[2], r[3]),
			fmt.Sprintf("%s, %s год. %s: %s. Медиана районов %s.", title, r[1], r[0], r[2], r[3]),
			fmt.Sprintf("%s, %s. %s: %s. The district median is %s.", title, r[1], r[0], r[2], r[3])))
		a.Sources = append(a.Sources, src)
		return a, nil
	}
	a := w.reply(w.say(title+". Tumanlar indeks hisobiga kirmaydi, ular alohida ko‘rsatkichlar bo‘yicha baholanadi.",
		title+". Районы не входят в расчёт индекса и оцениваются по отдельным показателям.",
		title+". Districts are not part of the index and are assessed on individual measures."))
	a.Table, a.Sources = t, append(a.Sources, src)
	return a, nil
}

// closed — prognoz va xavf zonalari: faqat huquqi bor xodimga.
func (w *writer) closed(ctx context.Context, q Query) (*Answer, error) {
	if !w.who.Analytics {
		return &Answer{Status: Forbidden, Sources: []Source{}, Text: []string{w.say(
			"Prognoz va xavf zonalari davlat organlari xodimlari uchun yopiq bo‘limda. Ko‘rish uchun kabinetga kiring.",
			"Прогноз и зоны риска находятся в закрытом разделе для сотрудников госорганов. Чтобы увидеть их, войдите в кабинет.",
			"Forecasts and risk zones are in the closed section for public servants. Sign in to see them.")}}, nil
	}
	var job int64
	err := w.db.QueryRow(ctx, `SELECT id FROM ml.job WHERE run_id = $1 ORDER BY id DESC LIMIT 1`, w.f.run.ID).Scan(&job)
	if errors.Is(err, pgx.ErrNoRows) {
		return w.none(w.say("Rasmiy natija uchun tahlil hali bajarilmagan.", "Анализ официального результата ещё не выполнен.", "The official result has not been analysed yet.")), nil
	}
	if err != nil {
		return nil, err
	}
	src := func(page string) Source {
		return Source{"analysis", w.say(fmt.Sprintf("Tahlil №%d, hisob sikli №%d", job, w.f.run.ID), fmt.Sprintf("Анализ №%d, цикл расчёта №%d", job, w.f.run.ID), fmt.Sprintf("Analysis No. %d, calculation run No. %d", job, w.f.run.ID)), page}
	}
	if q.Topic == TopicRisk {
		region := 0
		if len(q.Regions) > 0 {
			region = q.Regions[0]
		}
		rows, err := w.db.Query(ctx, `
			SELECT region, coalesce(direction, ''), level, score FROM ml.risk_zone
			WHERE job_id = $1 AND ($2 = 0 OR region = $2) AND ($3 = '' OR direction = $3) AND level IN ('high', 'medium')
			ORDER BY level = 'high' DESC, score LIMIT 10`, job, region, q.Direction)
		if err != nil {
			return nil, err
		}
		t := &Table{Columns: []string{w.say("Daraja", "Уровень", "Level"), w.say("Hudud", "Регион", "Region"), w.say("Yo‘nalish", "Направление", "Direction"), w.say("Ball", "Балл", "Score")}}
		var code int
		var dir, level string
		var score float64
		if _, err := pgx.ForEachRow(rows, []any{&code, &dir, &level, &score}, func() error {
			d := w.say("umumiy", "в целом", "overall")
			if dir != "" {
				d = w.direction(dir)
			}
			l := w.say("o‘rta", "средний", "medium")
			if level == "high" {
				l = w.say("yuqori", "высокий", "high")
			}
			t.Rows = append(t.Rows, []string{l, w.regionName(code), d, w.num(score, 1)})
			return nil
		}); err != nil {
			return nil, err
		}
		if len(t.Rows) == 0 {
			a := w.reply(w.say("Yuqori yoki o‘rta xavf zonasi topilmadi.", "Зон высокого или среднего риска не найдено.", "No high or medium risk zones were found."))
			a.Sources = append(a.Sources, src("/cabinet/risks"))
			return a, nil
		}
		a := w.reply(w.say("Eng jiddiy xavf zonalari. Bu diagnostik natija, siyosiy qarorni almashtirmaydi.", "Самые серьёзные зоны риска. Это диагностический результат, он не заменяет политическое решение.", "The most serious risk zones. This is a diagnostic result and does not replace a policy decision."))
		a.Table, a.Sources = t, append(a.Sources, src("/cabinet/risks"))
		return a, nil
	}
	target, label, region := "ITI", "ITI", 0
	if len(q.Regions) > 0 {
		region, target, label = q.Regions[0], "HITHI", w.regionName(q.Regions[0])+", HITHI"
		if q.Direction != "" {
			target, label = q.Direction, w.regionName(q.Regions[0])+", "+w.direction(q.Direction)
		}
	}
	rows, err := w.db.Query(ctx, `SELECT year, value, lo80, hi80 FROM ml.forecast WHERE job_id = $1 AND target = $2 AND coalesce(region, 0) = $3 ORDER BY year`, job, target, region)
	if err != nil {
		return nil, err
	}
	t := &Table{Columns: []string{w.say("Yil", "Год", "Year"), w.say("Prognoz", "Прогноз", "Forecast"), w.say("80% oraliq", "Интервал 80%", "80% interval")}}
	var year int
	var v, lo, hi float64
	text, asked := "", false
	if _, err := pgx.ForEachRow(rows, []any{&year, &v, &lo, &hi}, func() error {
		span := w.num(lo, 1) + "–" + w.num(hi, 1)
		t.Rows = append(t.Rows, []string{itoa(year), w.num(v, 1), span})
		if q.Year == 0 || q.Year == year {
			asked = true
			text = fmt.Sprintf("%s, %d: %s (%s).", label, year, w.num(v, 1), span)
		}
		return nil
	}); err != nil {
		return nil, err
	}
	if !asked {
		return w.none(w.say("Bu yil yoki ko‘rsatkich uchun prognoz yo‘q: tizim rasmiy natijadan keyingi 3 yilni baholaydi.",
			"Прогноза на этот год или показатель нет: система оценивает 3 года после официального результата.",
			"There is no forecast for this year or measure: the system covers the 3 years after the official result.")), nil
	}
	a := w.reply(text, w.say("Prognoz rasmiy statistika emas va indeks hisobiga kirmaydi.", "Прогноз не является официальной статистикой и не входит в расчёт индекса.", "The forecast is not official statistics and is not part of the index."))
	a.Table, a.Sources = t, append(a.Sources, src("/cabinet/forecast?target="+target))
	return a, nil
}
