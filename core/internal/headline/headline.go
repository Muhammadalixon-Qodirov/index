package headline

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	firstYear  = 2010
	country    = 1700
	population = "UJ-002" // ming kishi
	children   = "CHILDREN"
)

type Text struct {
	UZ string `json:"uz"`
	RU string `json:"ru"`
	EN string `json:"en"`
}

// Item — bitta ko'rsatkich. Ichki ro'yxatlar tartibi Set.Regions va Set.Years bo'yicha.
type Item struct {
	Code        string       `json:"code"`
	Direction   string       `json:"direction"`
	Name        Text         `json:"name"`
	Unit        Text         `json:"unit"`
	Orientation string       `json:"orientation"`
	Digits      int          `json:"digits"`
	Rule        Rule         `json:"people_rule"`
	Datasets    []int        `json:"datasets"`
	National    []*float64   `json:"national"`
	Values      [][]*float64 `json:"values"`
	People      [][]*float64 `json:"people"`

	counted *string
}

type Source struct {
	Dataset int       `json:"dataset"`
	Name    string    `json:"name"`
	Unit    *string   `json:"unit"`
	URL     string    `json:"url"`
	Fetched time.Time `json:"fetched"`
	SHA256  string    `json:"sha256"`
}

type Set struct {
	Years   []int   `json:"years"`
	Regions []int   `json:"regions"`
	Items   []*Item `json:"items"`
	// Faqat respublika bo'yicha e'lon qilinadigan tengsizlik ko'rsatkichlari.
	Gini    []*float64 `json:"gini"`
	Decile  []*float64 `json:"decile"`
	Sources []Source   `json:"sources"`
}

type key struct {
	series string
	region int
	year   int
}

// Load barcha ko'rsatkichlarni o'qiydi. Qiymatlar manbadagi holicha: bo'sh katak to'ldirilmaydi.
func Load(ctx context.Context, db *pgxpool.Pool) (*Set, error) {
	set := &Set{}
	rows, err := db.Query(ctx, `SELECT soato FROM ref.region ORDER BY sort`)
	if err != nil {
		return nil, err
	}
	if set.Regions, err = pgx.CollectRows(rows, pgx.RowTo[int]); err != nil {
		return nil, err
	}
	rows, err = db.Query(ctx, `
		SELECT h.indicator, i.direction, h.name_uz, h.name_ru, h.name_en, h.unit_uz, h.unit_ru, h.unit_en,
			i.orientation::text, h.digits, h.people, h.counted, h.datasets
		FROM ref.headline h JOIN ref.indicator i ON i.code = h.indicator ORDER BY h.sort`)
	if err != nil {
		return nil, err
	}
	set.Items, err = pgx.CollectRows(rows, func(r pgx.CollectableRow) (*Item, error) {
		var x Item
		return &x, r.Scan(&x.Code, &x.Direction, &x.Name.UZ, &x.Name.RU, &x.Name.EN, &x.Unit.UZ, &x.Unit.RU, &x.Unit.EN,
			&x.Orientation, &x.Digits, &x.Rule, &x.counted, &x.Datasets)
	})
	if err != nil {
		return nil, err
	}

	values, last := map[key]float64{}, firstYear
	rows, err = db.Query(ctx, `
		SELECT o.indicator, o.region, o.year, o.value, h.indicator IS NOT NULL FROM obs.observation o
		LEFT JOIN ref.headline h ON h.indicator = o.indicator
		WHERE o.year >= $1 AND o.value IS NOT NULL AND (h.indicator IS NOT NULL OR o.indicator = $2
			OR o.indicator IN (SELECT counted FROM ref.headline))
		UNION ALL SELECT series, region, year, value, false FROM obs.headline_value WHERE year >= $1`, firstYear, population)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var k key
		var v float64
		var shown bool
		if err := rows.Scan(&k.series, &k.region, &k.year, &v, &shown); err != nil {
			return nil, err
		}
		values[k] = v
		if shown {
			last = max(last, k.year)
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for y := firstYear; y <= last; y++ {
		set.Years = append(set.Years, y)
	}
	at := func(series string, region, year int, times float64) *float64 {
		v, ok := values[key{series, region, year}]
		if !ok {
			return nil
		}
		v *= times
		return &v
	}
	national := func(series string) []*float64 {
		out := make([]*float64, len(set.Years))
		for i, y := range set.Years {
			out[i] = at(series, country, y, 1)
		}
		return out
	}
	set.Gini, set.Decile = national("GINI"), national("DECILE")
	for _, x := range set.Items {
		x.National = national(x.Code)
		for _, region := range set.Regions {
			row, people := make([]*float64, len(set.Years)), make([]*float64, len(set.Years))
			for i, y := range set.Years {
				row[i] = at(x.Code, region, y, 1)
				c := Cell{Value: row[i], National: x.National[i], Population: at(population, region, y, 1000), Children: at(children, region, y, 1)}
				if x.counted != nil {
					c.Counted = at(*x.counted, region, y, countScale[*x.counted])
				}
				people[i] = x.Rule.People(c, x.Orientation == "N")
			}
			x.Values, x.People = append(x.Values, row), append(x.People, people)
		}
	}
	rows, err = db.Query(ctx, `SELECT dataset, name_uz, unit_uz, url, fetched, sha256 FROM ref.siat_source ORDER BY dataset`)
	if err != nil {
		return nil, err
	}
	set.Sources, err = pgx.CollectRows(rows, pgx.RowToStructByPos[Source])
	return set, err
}

// countScale — manbadagi birlikdan kishiga: ishsizlar soni ming kishida beriladi.
var countScale = map[string]float64{"MB-006": 1000, "AS-021": 1}
