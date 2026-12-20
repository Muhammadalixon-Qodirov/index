package ask

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

const summarize = `You write the short conclusion of an answer from official statistics of Uzbekistan. You get the question and the results of several queries.
The results are shown to the user below your conclusion, so do not retell them: write 1 or 2 plain sentences in %s, at most 45 words, with the main answer and how the parts connect.
- Copy every number exactly as it is written in the results, with its unit. Never calculate, round or add numbers.
- Never state a cause, forecast, opinion or advice that is not in the results. If a part has no data, say so.
- "Score" values are levels, not changes: say "low score", never "fell" unless a result compares two years.
- For documents say only that the matching clauses are listed below.
- Name the region next to its number. No headings, no lists, no formatting.`

var languages = [3]string{"Uzbek, Latin script", "Russian", "English"}

var digits = regexp.MustCompile(`[+\-−]?\d+(?:[\x{00a0}\x{202f} ,.]\d+)*`)

// figures matndagi sonlarni bir xil ko'rinishda ajratadi: «73 910» → «73910», «4,7» → «4.7».
// Ishora saqlanadi: «−10,4» farqni «10,4» ball deb yozib bo'lmaydi.
func (v voice) figures(s string) []string {
	var out []string
	for _, at := range digits.FindAllStringIndex(s, -1) {
		x := strings.Replace(s[at[0]:at[1]], "−", "-", 1)
		// «2015–2025» va «KM-001»dagi chiziqcha ishora emas.
		if before, _ := utf8.DecodeLastRuneInString(s[:at[0]]); unicode.IsLetter(before) || unicode.IsDigit(before) {
			x = strings.TrimLeft(x, "+-")
		}
		// «2025, 4,7» kabi ketma-ket ikki son bitta son emas.
		for _, y := range strings.Split(x, ", ") {
			y = strings.Map(func(r rune) rune {
				if r == '\u00a0' || r == '\u202f' || r == ' ' || v == 2 && r == ',' {
					return -1
				}
				if r == ',' {
					return '.'
				}
				return r
			}, y)
			if strings.Contains(y, ".") {
				y = strings.TrimRight(strings.TrimRight(y, "0"), ".")
			}
			out = append(out, y)
		}
	}
	return out
}

// fact — natijadagi bitta satr: qaysi hududlar va qaysi sonlar haqida.
type fact struct {
	regions []int
	numbers []string
}

func (w *writer) evidence(list []*Answer) []fact {
	var out []fact
	add := func(s string, own []int) {
		named := regions(split(s))
		if len(named) == 0 {
			named = own
		}
		out = append(out, fact{named, w.figures(s)})
	}
	for _, a := range list {
		var own []int
		for _, t := range a.Text {
			if here := regions(split(t)); len(here) > 0 {
				own = here
			}
			for s := range strings.SplitSeq(t, ". ") {
				add(s, own)
			}
		}
		if a.Table != nil {
			for _, row := range a.Table.Rows {
				across := false
				for i, c := range a.Table.Columns {
					if code := regions(split(c)); len(code) > 0 && i < len(row) {
						add(row[i], code)
						across = true
					}
				}
				if !across {
					add(strings.Join(row, " ; "), own)
				}
			}
		}
		for _, x := range a.Quotes {
			add(x.Document+" ; "+x.Adopted+" ; "+x.Clause+" ; "+x.Text+" ; "+x.Deadline, own)
		}
	}
	return out
}

// verify xulosadagi har bir son natijada borligini va o'sha hududga tegishliligini tekshiradi.
func (w *writer) verify(text, question string, facts []fact) error {
	cyr, letters := 0, 0
	for _, r := range text {
		if unicode.IsLetter(r) {
			letters++
			if unicode.Is(unicode.Cyrillic, r) {
				cyr++
			}
		}
	}
	if (w.voice == 1) != (cyr*2 > letters) {
		return errors.New("xulosa boshqa tilda")
	}
	var known []int
	for _, f := range facts {
		known = append(known, f.regions...)
	}
	asked := w.figures(question)
	for s := range strings.SplitSeq(text, ". ") {
		named := regions(split(s))
		for _, r := range named {
			// «Toshkentda» shahar ham, viloyat ham bo'lishi mumkin.
			other := map[int]int{cityCode: provinceCode, provinceCode: cityCode}[r]
			if !slices.Contains(known, r) && (!slices.Contains(named, other) || !slices.Contains(known, other)) {
				return errors.New("xulosada natijada yo'q hudud")
			}
		}
		for _, n := range w.figures(s) {
			single, right, seen := false, false, false
			for _, f := range facts {
				if !slices.Contains(f.numbers, n) {
					continue
				}
				seen = true
				match := len(named) == 0 || len(f.regions) == 0 || slices.ContainsFunc(named, func(r int) bool { return slices.Contains(f.regions, r) })
				if len(f.regions) == 1 {
					single, right = true, right || match
				} else if !single {
					right = right || match
				}
			}
			if !seen && slices.Contains(asked, n) {
				continue
			}
			if !right {
				return fmt.Errorf("xulosada tasdiqlanmagan son: %s", n)
			}
		}
	}
	return nil
}

// conclude bir necha natijani bog'laydigan xulosa. Yopiq bo'lim natijasi modelga yuborilmaydi.
func (s *Service) conclude(ctx context.Context, w *writer, question string, queries []Query, list []*Answer) string {
	if len(list) < 2 || slices.ContainsFunc(queries, func(q Query) bool { return q.Topic == TopicForecast || q.Topic == TopicRisk }) ||
		!slices.ContainsFunc(list, func(a *Answer) bool { return a.Status == Answered }) {
		return ""
	}
	var b strings.Builder
	b.WriteString("QUESTION: " + mask(question) + "\n")
	for i, a := range list {
		fmt.Fprintf(&b, "RESULT %d: %s\n", i+1, strings.Join(a.Text, " "))
		if a.Table != nil {
			wide := len(a.Table.Columns)
			if t := queries[i].Topic; t == TopicWeak || t == TopicStrong {
				wide = 2 // yo'nalish va ball; o'rtachadan farq ustuni chalkashtiradi
			}
			b.WriteString(strings.Join(a.Table.Columns[:wide], " | ") + "\n")
			for _, r := range a.Table.Rows[:min(len(a.Table.Rows), 6)] {
				b.WriteString(strings.Join(r[:wide], " | ") + "\n")
			}
		}
	}
	facts := w.evidence(list)
	text, err := s.model.Conclude(ctx, fmt.Sprintf(summarize, languages[w.voice]), b.String(), func(t string) error { return w.verify(t, question, facts) })
	if err != nil {
		s.log.Warn("xulosa olinmadi", "err", err)
		return ""
	}
	return text
}
