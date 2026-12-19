package httpapi_test

import (
	"net/http"
	"strings"
	"testing"
)

func TestAskEndpoint(t *testing.T) {
	srv, _ := newServerWithDB(t)
	post := func(body string) int {
		t.Helper()
		res, err := http.Post(srv.URL+"/api/v1/ask", "application/json", strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		return res.StatusCode
	}
	for body, want := range map[string]int{
		`{"question":"  ","lang":"uz"}`:                   400,
		`{"question":"` + strings.Repeat("a", 501) + `"}`: 400,
		`{"savol":"Xorazm"}`:                              400,
		`{"question":"Xorazm qanday?","lang":"uz"}`:       404, // rasmiy natija hali yo'q
	} {
		if got := post(body); got != want {
			t.Errorf("%.40s: %d, kutilgan %d", body, got, want)
		}
	}
}
