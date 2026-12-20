package ask

import (
	"context"
	"fmt"
	"math"
	"slices"

	"github.com/Muhammadalixon-Qodirov/index/core/internal/headline"
)

const country = 1700

// unequal — faqat respublika bo'yicha e'lon qilinadigan tengsizlik ko'rsatkichlari.
var unequal = map[string]struct {
	name, note names
	digits     int
	dataset    int
}{
	"GINI": {names{"Jini koeffitsiyenti", "Коэффициент Джини", "Gini coefficient"},
		names{"0 daromadlar hammada teng ekanini, 1 hamma daromad bitta odamda ekanini bildiradi.",
			"0 означает равные доходы у всех, 1 означает, что весь доход у одного человека.",
			"0 means everyone has equal income, 1 means one person has all the income."}, 3, 624},
	"DECILE": {names{"Detsil koeffitsiyenti", "Децильный коэффициент", "Decile ratio"},
		names{"Eng boy 10% aholi daromadi eng kambag‘al 10% aholinikidan necha barobar ko‘pligini bildiradi.",
			"Показывает, во сколько раз доходы 10% самых богатых выше доходов 10% самых бедных.",
			"It shows how many times the income of the richest 10% exceeds that of the poorest 10%."}, 1, 0},
}

// national — ko'rsatkichning respublika bo'yicha qiymati.
func (w *writer) national(ctx context.Context, q Query) (*Answer, error) {
	values := map[int]map[int]float64{}
	if err := scanSeries(ctx, w.db, values, `
		SELECT year, region, value FROM obs.observation WHERE indicator = $1 AND region = $2 AND value IS NOT NULL
		UNION ALL SELECT year, region, value FROM obs.headline_value WHERE series = $1 AND region = $2`, q.Indicator, country); err != nil {
		return nil, err
	}
	var label, note string
	var src Source
	var show func(float64) string
	if x, ok := unequal[q.Indicator]; ok {
		label, note = w.name(x.name), w.name(x.note)
		show = func(v float64) string { return w.num(v, x.digits) }
		src = Source{"indicator", label + w.say(". SIAT", ". SIAT", ". SIAT"), "/inequality"}
		if x.dataset != 0 {
			src.Label += w.say(fmt.Sprintf(", %d-to‘plam", x.dataset), fmt.Sprintf(", набор %d", x.dataset), fmt.Sprintf(", dataset %d", x.dataset))
		}
	} else {
		if len(values) == 0 { // respublika qiymati yo'q: hududlar ro'yxati ko'rsatiladi
			q.Topic, q.Order = TopicRanking, "high"
			return w.value(ctx, q)
		}
		s, err := loadSeries(ctx, w.db, q.Indicator)
		if err != nil {
			return nil, err
		}
		label, src = w.name(s.name), w.indicatorSource(s)
		show = func(v float64) string { return w.with(v, s.unit) }
	}
	years := make([]int, 0, len(values))
	for y := range values {
		years = append(years, y)
	}
	slices.Sort(years)
	year := q.Year
	if year == 0 && len(years) > 0 {
		year = years[len(years)-1]
	}
	now, ok := values[year][country]
	if !ok {
		a := w.none(w.say(fmt.Sprintf("%s: O‘zbekiston, %d-yil uchun ma’lumot yo‘q.", label, year),
			fmt.Sprintf("%s: Узбекистан, за %d год данных нет.", label, year), fmt.Sprintf("%s: Uzbekistan, no data for %d.", label, year)))
		a.Sources = append(a.Sources, src)
		return a, nil
	}
	a := w.reply(w.say(fmt.Sprintf("O‘zbekiston, %d-yil. %s: %s.", year, label, show(now)),
		fmt.Sprintf("Узбекистан, %d год. %s: %s.", year, label, show(now)), fmt.Sprintf("Uzbekistan, %d. %s: %s.", year, label, show(now))))
	if b, ok := values[year-1][country]; ok {
		a.Text = append(a.Text, w.say(fmt.Sprintf("%d-yilda %s edi.", year-1, show(b)), fmt.Sprintf("В %d году было %s.", year-1, show(b)), fmt.Sprintf("In %d it was %s.", year-1, show(b))))
	}
	if note != "" {
		a.Text = append(a.Text, note)
	}
	t := &Table{Columns: []string{w.say("Yil", "Год", "Year"), w.say("Qiymat", "Значение", "Value")}}
	for _, y := range slices.Backward(years) {
		if y <= year && len(t.Rows) < topRows {
			t.Rows = append(t.Rows, []string{itoa(y), show(values[y][country])})
		}
	}
	a.Table, a.Sources = t, append(a.Sources, src)
	return a, nil
}

// people ko'rsatkich hududda necha kishiga taalluqli ekanini aytadi. Faqat odamlar soni to'g'ridan-to'g'ri
// chiqadigan usullar: «qiymati respublikadan yomon — butun aholi» qoidasi bu yerda yozilmaydi.
func (w *writer) people(ctx context.Context, indicator string, region, year int) (string, error) {
	set, err := headline.Load(ctx, w.db)
	if err != nil {
		return "", err
	}
	r, y := slices.Index(set.Regions, region), slices.Index(set.Years, year)
	if r < 0 || y < 0 {
		return "", nil
	}
	for _, x := range set.Items {
		if x.Code != indicator || x.People[r][y] == nil {
			continue
		}
		exact, about := w.num(*x.People[r][y], 0), w.num(math.Round(*x.People[r][y]/100)*100, 0)
		switch x.Rule {
		case headline.Count:
			return w.say("Rasmiy son: "+exact+" kishi.", "Официальное число: "+exact+" чел.", "Official count: "+exact+" people."), nil
		case headline.Share:
			return w.say("Bu taxminan "+about+" kishi: foiz doimiy aholi soniga ko‘paytirilgan.", "Это примерно "+about+" чел.: процент умножен на численность постоянного населения.",
				"That is about "+about+" people: the percentage times the resident population."), nil
		case headline.Rest:
			return w.say("Qolgan qismi taxminan "+about+" kishi.", "Остальные, примерно "+about+" чел.", "The rest is about "+about+" people."), nil
		case headline.Children:
			return w.say("Qamrovdan tashqarida taxminan "+about+" bola.", "Не охвачено примерно "+about+" детей.", "About "+about+" children are not covered."), nil
		}
	}
	return "", nil
}
