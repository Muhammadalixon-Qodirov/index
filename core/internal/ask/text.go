package ask

import (
	"math"
	"strconv"
	"strings"
)

var langs = map[string]int{"uz": 0, "ru": 1, "en": 2}

// voice matnni tanlangan tilda yozadi.
type voice int

func (v voice) say(uz, ru, en string) string { return [3]string{uz, ru, en}[v] }

func (v voice) name(n names) string {
	if s := n[v]; s != "" && s != n[0] {
		return s
	}
	return quote(n[0])
}

// quote o'zbek tutuq belgilarini to'g'ri ko'rinishga keltiradi.
func quote(s string) string {
	s = strings.NewReplacer("o'", "o‘", "O'", "O‘", "g'", "g‘", "G'", "G‘", "oʻ", "o‘", "Oʻ", "O‘", "gʻ", "g‘", "Gʻ", "G‘").Replace(s)
	return strings.NewReplacer("'", "’", "ʼ", "’", "`", "’").Replace(s)
}

// num sonni tilga mos yozadi: 1 234,5 yoki 1,234.5.
func (v voice) num(x float64, digits int) string {
	s := strconv.FormatFloat(math.Abs(x), 'f', digits, 64)
	whole, frac, _ := strings.Cut(s, ".")
	sep, point := "\u00a0", ","
	if v == 2 {
		sep, point = ",", "."
	}
	if len(whole) > 4 || v == 2 && len(whole) > 3 {
		for i := len(whole) - 3; i > 0; i -= 3 {
			whole = whole[:i] + sep + whole[i:]
		}
	}
	if frac != "" {
		whole += point + frac
	}
	if x < 0 && strings.Trim(s, "0.") != "" {
		whole = "−" + whole
	}
	return whole
}

func (v voice) signed(x float64, digits int) string {
	s := v.num(x, digits)
	if x > 0 && strings.ContainsAny(s, "123456789") {
		return "+" + s
	}
	return s
}

// raw — ko'rsatkich qiymati: katta sonda kasr kerak emas.
func (v voice) raw(x float64) string {
	a := math.Abs(x)
	switch {
	case a == math.Trunc(a), a >= 1000:
		return v.num(x, 0)
	case a >= 1:
		return strings.TrimRight(strings.TrimRight(v.num(x, 1), "0"), ",.")
	}
	return v.num(x, 2)
}

var units = map[string][2]string{
	"kishi": {"чел.", "people"}, "ming kishi": {"тыс. чел.", "thousand people"}, "birlik": {"ед.", "units"},
	"ming birlik": {"тыс. ед.", "thousand units"}, "promille": {"промилле", "per mille"}, "yil": {"лет", "years"},
	"foiz": {"%", "%"}, "%": {"%", "%"}, "foizda": {"%", "%"}, "yil oxiriga, foizda": {"%", "%"}, "yil oxiriga, foiz": {"%", "%"}, "soni": {"ед.", "units"}, "yil oxiriga, birlik": {"ед. на конец года", "units at year end"},
	"yil oxiriga, jami kvartira (uy)larga nisbatan, % da": {"% квартир (домов) на конец года", "% of dwellings at year end"},
	"o'tgan yilga nisbatan, %":                            {"% к прошлому году", "% of previous year"}, "ming so'm": {"тыс. сумов", "thousand soums"},
	"so'm": {"сумов", "soums"}, "joriy narxlarda, ming so'm": {"тыс. сумов в текущих ценах", "thousand soums, current prices"},
	"10k aholiga": {"на 10 000 населения", "per 10,000 people"}, "10000 aholiga": {"на 10 000 населения", "per 10,000 people"},
	"10 000 aholiga": {"на 10 000 населения", "per 10,000 people"}, "100 000 aholiga": {"на 100 000 населения", "per 100,000 people"},
	"1 000 aholiga": {"на 1 000 населения", "per 1,000 people"}, "1 000 tug'ilganga": {"на 1 000 рождённых", "per 1,000 births"},
	"100k tirik tug'ilganga": {"на 100 000 живорождённых", "per 100,000 live births"},
	"1 000 aholiga kv. m":    {"кв. м на 1 000 населения", "sq. m per 1,000 people"},
	"yotoq":                  {"коек", "beds"}, "km": {"км", "km"}, "metr kvadrat": {"кв. м", "sq. m"}, "ming metr kvadrat": {"тыс. кв. м", "thousand sq. m"},
	"ming tonna": {"тыс. тонн", "thousand tonnes"}, "ming gektar": {"тыс. га", "thousand hectares"},
	"milliy valyuta, mlrd so'm": {"млрд сумов", "billion soums"}, "milliy valyutada, mlrd so'm": {"млрд сумов", "billion soums"},
	"1 kv. km ga to'g'ri keladigan aholi soni (kishi)": {"чел. на 1 кв. км", "people per sq. km"},
	"tarkibi foizda": {"% в структуре", "% of total"}, "smenada qatnov": {"посещений в смену", "visits per shift"},
	"bir nafar aholiga to'g'ri keladigan uy-joy maydoni, kv.m.": {"кв. м на человека", "sq. m per person"},
	"yalpi qo'shilgan qiymatga nisbatan foizda":                 {"% к валовой добавленной стоимости", "% of gross value added"},
	"yil oxiriga, kv.m": {"кв. м на конец года", "sq. m at year end"},
}

// unit birlikni qavs yoki qiymat yonida ko'rsatish uchun tayyorlaydi.
func (v voice) unit(u string) string {
	plain := strings.ToLower(strings.NewReplacer("‘", "'", "’", "'", "ʻ", "'", "`", "'").Replace(strings.TrimSpace(u)))
	if plain == "yillik" || strings.Contains(plain, "nuqtali") {
		return ""
	}
	if v != 0 {
		return units[plain][v-1]
	}
	switch plain {
	case "foiz", "foizda", "yil oxiriga, foizda", "yil oxiriga, foiz", "yil oxiriga, jami kvartira (uy)larga nisbatan, % da":
		return "%"
	case "soni":
		return "ta"
	case "birlik":
		return "ta"
	}
	return quote(strings.NewReplacer("10k ", "10 000 ", "100k ", "100 000 ", "10000 ", "10 000 ", " aholiga nisbatan", " aholiga").Replace(plain))
}

// with qiymatni birligi bilan yozadi.
func (v voice) with(x float64, unit string) string {
	u := v.unit(unit)
	switch {
	case u == "":
		return v.raw(x)
	case v == 0 && u[0] >= '0' && u[0] <= '9':
		return v.raw(x) + " (" + u + ")" // «18,4 (10 000 aholiga)»: ikki son yopishib qolmasin
	case strings.HasPrefix(u, "%"):
		return v.raw(x) + u
	}
	return v.raw(x) + " " + u
}

// delta — o'zgarish: foizli ko'rsatkichda farq foizda emas, foiz bandida o'lchanadi.
func (v voice) delta(x float64, unit string) string {
	s := v.with(x, unit)
	if strings.HasPrefix(v.unit(unit), "%") {
		s = v.raw(x) + " " + v.say("foiz band", "п. п.", "pp")
	}
	if x > 0 {
		return "+" + s
	}
	return s
}
