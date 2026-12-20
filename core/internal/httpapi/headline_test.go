package httpapi_test

import (
	"math"
	"net/http"
	"testing"

	"github.com/Muhammadalixon-Qodirov/index/core/internal/headline"
)

func TestHeadlineIndicators(t *testing.T) {
	srv := newServer(t)
	var set headline.Set
	if res := get(t, srv, "/api/v1/headline", &set); res.StatusCode != http.StatusOK {
		t.Fatalf("holat %d", res.StatusCode)
	}
	if len(set.Items) != 10 || len(set.Regions) != 14 || set.Years[0] != 2010 || set.Years[len(set.Years)-1] != 2025 {
		t.Fatalf("ko'rsatkichlar %d, hududlar %d, yillar %v", len(set.Items), len(set.Regions), set.Years)
	}
	last := len(set.Years) - 1
	for _, x := range set.Items {
		if len(x.Values) != 14 || len(x.People) != 14 || len(x.National) != len(set.Years) || len(x.Datasets) == 0 {
			t.Errorf("%s: qatorlar to'liq emas", x.Code)
			continue
		}
		known := 0
		for i := range x.Values {
			if v, p := x.Values[i][last], x.People[i][last]; v != nil && p != nil && *p >= 0 {
				known++
			}
		}
		if known == 0 || x.National[last] == nil {
			t.Errorf("%s: 2025-yil qiymati yoki ta'sirlangan aholi yo'q", x.Code)
		}
	}
	if g := set.Gini[last]; g == nil || math.Abs(*g-0.279) > 1e-9 {
		t.Errorf("2025-yil Jini koeffitsiyenti %v", g)
	}
}
