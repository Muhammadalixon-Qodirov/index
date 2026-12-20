package ask

import "strings"

// about — atamalar izohi. {…} o'rniga joriy rasmiy sikl qiymatlari qo'yiladi.
var about = map[string]names{
	"hithi": {
		"HITHI hududdagi ijtimoiy sharoitni 0 dan 100 gacha ballda ko‘rsatadi: yuqori ball sharoit yaxshiroq ekanini bildiradi. U 12 yo‘nalish ballining geometrik o‘rtachasi, ma’lumoti yo‘q yo‘nalish hisobga kirmaydi.",
		"HITHI показывает социальные условия региона от 0 до 100: чем выше балл, тем лучше условия. Это среднее геометрическое баллов 12 направлений; направление без данных не учитывается.",
		"HITHI shows social conditions in a region from 0 to 100: a higher score means better conditions. It is the geometric mean of 12 direction scores; a direction without data is left out."},
	"iti": {
		"ITI hududlar orasidagi tenglikni 0 dan 100 gacha ballda ko‘rsatadi: yuqori ball farq kichik ekanini bildiradi. U to‘rtta tengsizlik o‘lchovidan (Jini, Teyl L, CV, Uilyamson) tuziladi.",
		"ITI показывает равенство между регионами от 0 до 100: чем выше балл, тем меньше разрыв. Он строится из четырёх мер неравенства (Джини, Тейл L, CV, Уильямсон).",
		"ITI shows equality between regions from 0 to 100: a higher score means a smaller gap. It combines four inequality measures (Gini, Theil L, CV, Williamson)."},
	"clusters": {
		"Hududlar HITHI bo‘yicha to‘rt toifaga bo‘linadi: K1 eng yuqori, K4 eng past. Toifa nisbiy: hududning boshqalarga nisbatan o‘rnini bildiradi, mutlaq bahoni emas.",
		"Регионы делятся по HITHI на четыре группы: K1 самая высокая, K4 самая низкая. Группа относительна: она показывает место среди других регионов, а не абсолютную оценку.",
		"Regions fall into four tiers by HITHI: K1 is the highest, K4 the lowest. Tiers are relative: they show a region’s position among the others, not an absolute rating."},
	"goalposts": {
		"P5 va P95 ko‘rsatkichning chegaralari: qiymatlarning 5 foizi P5 dan past, 5 foizi P95 dan yuqori. P5 0 ballga, P95 100 ballga to‘g‘ri keladi, kam bo‘lgani yaxshi ko‘rsatkichda esa teskarisi.",
		"P5 и P95 это границы показателя: 5% значений ниже P5 и 5% выше P95. P5 соответствует 0 баллов, P95 соответствует 100; если лучше меньшее значение, наоборот.",
		"P5 and P95 are an indicator’s bounds: 5% of values lie below P5 and 5% above P95. P5 maps to 0 points and P95 to 100, reversed where less is better."},
	"method": {
		"Hisob {first}–{last} yillar va 14 hududni qamraydi, rasmiy siklda {indicators} ta indikator bor. Har bir indikator 0–100 ballga o‘tkaziladi, yo‘nalish bali ularning o‘rtachasi, HITHI esa yo‘nalishlarning geometrik o‘rtachasi. Joriy metodologiya {method}.",
		"Расчёт охватывает {first}–{last} годы и 14 регионов, в официальном цикле {indicators} индикаторов. Каждый индикатор переводится в 0–100 баллов, балл направления это их среднее, а HITHI это среднее геометрическое направлений. Текущая методология {method}.",
		"The calculation covers {first}–{last} and 14 regions; the official run uses {indicators} indicators. Each indicator is converted to 0–100 points, a direction score is their mean, and HITHI is the geometric mean of the directions. The current methodology is {method}."},
	"sources": {
		"Asosiy manba Milliy statistika qo‘mitasining SIAT ochiq ma’lumotlari. Qaror va topshiriqlar lex.uz saytidan olinadi. Har bir indikator sahifasida uning SIAT to‘plami ko‘rsatilgan.",
		"Основной источник: открытые данные SIAT Национального комитета статистики. Решения и поручения берутся с lex.uz. На странице каждого индикатора указан его набор SIAT.",
		"The main source is the SIAT open data of the National Statistics Committee. Decisions and assignments come from lex.uz. Each indicator page names its SIAT dataset."},
	"compass": {
		"Strategik kompas hududning toifasi va tendensiyasiga qarab qaysi choralar muhimroq ekanini hisoblaydi. Bu tavsiya, siyosiy qarorni almashtirmaydi.",
		"Стратегический компас по группе и тенденции региона определяет, какие меры важнее. Это рекомендация, она не заменяет политическое решение.",
		"The strategic compass uses a region’s tier and trend to show which measures matter most. It is guidance and does not replace a policy decision."},
	"affected": {
		"Ta’sirlangan aholi ko‘rsatkich nechta kishiga taalluqli ekanini bildiradi. Masalan, kambag‘allikda foiz aholi soniga ko‘paytiriladi, ishsizlikda rasmiy son olinadi. Yalpi mahsulot, daromad, umr davomiyligi, internet va narxlar indeksida esa hudud qiymati respublikanikidan yomon bo‘lsa, butun aholisi hisoblanadi.",
		"Затронутые люди показывают, скольких касается показатель. Например, для бедности процент умножается на население, для безработицы берётся официальное число. Для ВРП, доходов, продолжительности жизни, интернета и индекса цен считается всё население региона, если его значение хуже республиканского.",
		"People affected shows how many people a measure concerns. For poverty the percentage is multiplied by the population; for unemployment the official count is used. For GRP, income, life expectancy, internet and the price index the whole population of a region is counted if its value is worse than the national one."},
	"assistant": {
		"Men INDEX yordamchisiman. Hududlar reytingi, ko‘rsatkichlar, yillar bo‘yicha o‘zgarish, tumanlar hamda qaror va topshiriqlar haqidagi savolga javob beraman. Raqamlar rasmiy ma’lumotdan olinadi, manbasi javob ostida turadi.",
		"Я помощник INDEX. Отвечаю на вопросы о рейтинге регионов, показателях, изменениях по годам, районах, решениях и поручениях. Числа беру из официальных данных, источник указан под ответом.",
		"I am the INDEX assistant. I answer questions about regional rankings, indicators, changes over the years, districts, decisions and assignments. The numbers come from official data, with the source shown below the answer."},
	"directions": {"12 yo‘nalish bor: {directions}.", "Направлений 12: {directions}.", "There are 12 directions: {directions}."},
}

func (w *writer) about(q Query) *Answer {
	var list []string
	for _, d := range w.f.directions {
		list = append(list, w.name(d.name))
	}
	a := w.reply(strings.NewReplacer("{first}", itoa(w.f.run.FirstYear), "{last}", itoa(w.f.run.LastYear), "{indicators}", itoa(w.f.indicators),
		"{method}", w.f.run.Methodology, "{directions}", strings.Join(list, ", ")).Replace(about[q.Term][w.voice]))
	page := "/methodology"
	switch q.Term {
	case "sources":
		page = "/data"
	case "directions":
		page = "/directions"
	}
	a.Sources = append(a.Sources, Source{"method", w.say("Metodologiya ", "Методология ", "Methodology ") + w.f.run.Methodology, page})
	if q.Term == "assistant" {
		a.Suggest = w.examples()
	}
	return a
}
