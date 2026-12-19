package legal

import (
	"slices"
	"strings"
)

// Registry — ajratgich uchun ma'lumotnomalar (bazadan yoki data/ paketidan o'qiladi).
type Registry struct {
	Executors  []RegistryExecutor
	Regions    []RegistryRegion
	Districts  []RegistryRegion // Soato — tuman joylashgan hudud
	Directions []RegistryDirection
}

type RegistryExecutor struct {
	Code, Name string
	Aliases    []string
}

type RegistryRegion struct {
	Soato int
	Name  string
}

type RegistryDirection struct {
	Code     string
	Keywords []string
}

// key nomni qidiruv ko'rinishiga keltiradi.
func key(s string) string { return strings.ToLower(clean(s)) }

// NewExtractor ma'lumotnomalardan ajratgich yasaydi.
func NewExtractor(r Registry) *Extractor {
	x := &Extractor{}
	for _, e := range r.Executors {
		for _, a := range append([]string{e.Name}, e.Aliases...) {
			x.names = append(x.names, alias{key(a), e.Code, e.Name})
		}
	}
	for _, g := range r.Regions {
		short := key(g.Name)
		for _, suffix := range []string{" viloyati", " shahri", " respublikasi"} {
			short = strings.TrimSuffix(short, suffix)
		}
		x.regions = append(x.regions, regionName{short, g.Soato, g.Name})
		full := key(g.Name)
		forms := []string{full + " hokimligi"}
		name := g.Name + " hokimligi"
		switch g.Soato {
		case 1726:
			forms = append(forms, "toshkent shahar hokimligi")
		case 1735:
			name = "Qoraqalpog'iston Respublikasi Vazirlar Kengashi"
			forms = []string{key(name)}
		}
		for _, f := range forms {
			x.names = append(x.names, alias{f, khokimiyat(g.Soato), name})
		}
	}
	// Uzunroq nom oldin tekshiriladi.
	slices.SortStableFunc(x.names, func(a, b alias) int { return len(b.key) - len(a.key) })

	// Ikki hududda uchraydigan tuman nomi hududni bildirmaydi.
	seen := map[string]int{}
	for _, d := range r.Districts {
		seen[key(d.Name)]++
	}
	for _, d := range r.Districts {
		if k := key(d.Name); seen[k] == 1 {
			x.districts = append(x.districts, regionName{k, d.Soato, d.Name})
		}
	}
	for _, d := range r.Directions {
		l := lexicon{code: d.Code}
		for _, w := range d.Keywords {
			l.words = append(l.words, strings.ToLower(apos.Replace(w)))
		}
		x.directions = append(x.directions, l)
	}
	return x
}
