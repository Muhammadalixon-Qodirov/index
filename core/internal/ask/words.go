package ask

import (
	"strings"
	"unicode"
)

// word — savoldagi bitta so'z. Kirill yozuvidagi so'z ham o'zicha (ruscha), ham lotinga o'girilgan
// holda (o'zbek kirilli) saqlanadi.
type word struct {
	raw   string
	latin string
	used  bool
}

var cyrillic = map[rune]string{
	'а': "a", 'б': "b", 'в': "v", 'г': "g", 'д': "d", 'е': "e", 'ж': "j", 'з': "z", 'и': "i", 'й': "y", 'к': "k", 'л': "l",
	'м': "m", 'н': "n", 'о': "o", 'п': "p", 'р': "r", 'с': "s", 'т': "t", 'у': "u", 'ф': "f", 'х': "x", 'ц': "s", 'ч': "ch",
	'ш': "sh", 'щ': "sh", 'ъ': "", 'ь': "", 'ы': "i", 'э': "e", 'ю': "yu", 'я': "ya", 'ў': "o", 'қ': "q", 'ғ': "g", 'ҳ': "h",
}

// fold kichik harfga o'tkazadi, tutuq belgilarini olib tashlaydi: «O‘rtacha» → «ortacha».
func fold(s string) string {
	return strings.Map(func(r rune) rune {
		switch r {
		case '\'', '‘', '’', 'ʻ', 'ʼ', '`', '´':
			return -1
		case 'ё':
			return 'е'
		}
		return r
	}, strings.ToLower(s))
}

func translit(s string) string {
	var b strings.Builder
	for _, r := range s {
		if l, ok := cyrillic[r]; ok {
			b.WriteString(l)
		} else {
			b.WriteRune(r)
		}
	}
	return b.String()
}

func split(s string) []word {
	var out []word
	for _, f := range strings.FieldsFunc(fold(s), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) }) {
		out = append(out, word{raw: f, latin: translit(f)})
	}
	return out
}

// has so'z berilgan o'zakdan boshlanishini tekshiradi; «=» bilan boshlangan o'zak to'liq mos kelishi kerak.
func (w word) has(stem string) bool {
	if exact, ok := strings.CutPrefix(stem, "="); ok {
		return w.raw == exact || w.latin == exact
	}
	return strings.HasPrefix(w.raw, stem) || strings.HasPrefix(w.latin, stem)
}

// find iborani (bo'sh joy bilan ajratilgan o'zaklar) qidiradi va boshlangan joyini qaytaradi.
func find(ws []word, phrase string) (at, n int) {
	stems := strings.Fields(phrase)
next:
	for i := 0; i+len(stems) <= len(ws); i++ {
		for j, s := range stems {
			if !ws[i+j].has(s) {
				continue next
			}
		}
		return i, len(stems)
	}
	return -1, 0
}

// take iboralardan birortasi uchrasa, uning so'zlarini «tushunildi» deb belgilaydi.
func take(ws []word, phrases string) bool {
	hit := false
	for p := range strings.SplitSeq(phrases, "|") {
		if at, n := find(ws, p); at >= 0 {
			hit = true
			for i := at; i < at+n; i++ {
				ws[i].used = true
			}
		}
	}
	return hit
}
