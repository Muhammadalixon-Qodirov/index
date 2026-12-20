// Package headline bosh sahifadagi asosiy ko'rsatkichlarni tayyorlaydi: hudud va respublika
// qiymatlari hamda har bir ko'rsatkich bo'yicha ta'sirlangan aholi soni.
package headline

// Rule — ta'sirlangan aholini hisoblash usuli. Barcha formulalar shu faylda.
type Rule string

const (
	Worse    Rule = "worse"    // qiymat respublikanikidan yomon bo'lsa, hududning butun aholisi; aks holda 0
	Share    Rule = "share"    // aholi × qiymat foizi
	Rest     Rule = "rest"     // aholi × (100 − qiymat) foizi
	Children Rule = "children" // 3–5 yoshli bolalar × (100 − qiymat) foizi
	Count    Rule = "count"    // rasmiy e'lon qilingan son: ishsizlar, vafot etgan go'daklar
)

// Cell — bitta hudud va yil uchun hisob kirishi; noma'lum son — nil.
type Cell struct {
	Value, National *float64
	Population      *float64 // kishi
	Children        *float64 // kishi
	Counted         *float64 // kishi
}

// People ta'sirlangan aholi sonini qaytaradi; hisoblash uchun ma'lumot yetmasa — nil.
func (r Rule) People(c Cell, lessIsBetter bool) *float64 {
	if c.Value == nil {
		return nil
	}
	of := func(base *float64, percent float64) *float64 {
		if base == nil {
			return nil
		}
		v := *base * min(max(percent, 0), 100) / 100
		return &v
	}
	switch r {
	case Worse:
		if c.National == nil {
			return nil
		}
		if lessIsBetter == (*c.Value > *c.National) && *c.Value != *c.National {
			return c.Population
		}
		return of(c.Population, 0)
	case Share:
		return of(c.Population, *c.Value)
	case Rest:
		return of(c.Population, 100-*c.Value)
	case Children:
		return of(c.Children, 100-*c.Value)
	case Count:
		return c.Counted
	}
	return nil
}
