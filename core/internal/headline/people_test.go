package headline

import "testing"

func TestPeople(t *testing.T) {
	n := func(v float64) *float64 { return &v }
	cases := []struct {
		name string
		rule Rule
		cell Cell
		less bool
		want *float64
	}{
		{"foiz", Share, Cell{Value: n(5), Population: n(2000)}, true, n(100)},
		{"qolgan foiz", Rest, Cell{Value: n(80), Population: n(2000)}, false, n(400)},
		{"100 dan katta qamrov", Rest, Cell{Value: n(101), Population: n(2000)}, false, n(0)},
		{"bolalar", Children, Cell{Value: n(75), Population: n(2000), Children: n(200)}, false, n(50)},
		{"rasmiy son", Count, Cell{Value: n(5), Counted: n(77)}, true, n(77)},
		{"o'rtachadan past daromad", Worse, Cell{Value: n(9), National: n(10), Population: n(2000)}, false, n(2000)},
		{"o'rtachadan yuqori daromad", Worse, Cell{Value: n(11), National: n(10), Population: n(2000)}, false, n(0)},
		{"narx tezroq o'sgan", Worse, Cell{Value: n(11), National: n(10), Population: n(2000)}, true, n(2000)},
		{"respublikaga teng", Worse, Cell{Value: n(10), National: n(10), Population: n(2000)}, true, n(0)},
		{"respublikaga teng, ko'pi yaxshi", Worse, Cell{Value: n(10), National: n(10), Population: n(2000)}, false, n(0)},
		{"qiymat yo'q", Share, Cell{Population: n(2000)}, true, nil},
		{"aholi soni yo'q", Share, Cell{Value: n(5)}, true, nil},
	}
	for _, c := range cases {
		got := c.rule.People(c.cell, c.less)
		if (got == nil) != (c.want == nil) || got != nil && *got != *c.want {
			t.Errorf("%s: %v, kutilgan %v", c.name, got, c.want)
		}
	}
}
