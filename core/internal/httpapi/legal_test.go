package httpapi_test

import (
	"context"
	"fmt"
	"net/http"
	"strconv"
	"testing"

	"github.com/Muhammadalixon-Qodirov/index/core/internal/auth"
	"github.com/Muhammadalixon-Qodirov/index/core/internal/calc"
)

func (e *env) addUser(t *testing.T, u auth.NewUser) {
	t.Helper()
	u.Password = testPassword
	if _, err := e.auth.CreateUser(context.Background(), u, nil, ""); err != nil {
		t.Fatal(err)
	}
}

func (e *env) documentID(t *testing.T, number string) string {
	t.Helper()
	var id int64
	if err := e.pool.QueryRow(context.Background(), `SELECT id FROM legal.document WHERE number = $1`, number).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return strconv.FormatInt(id, 10)
}

type item = map[string]any

// TestAssignmentLifecycle hujjatning to'liq yo'li: tekshiruv → yuborish → tanishish → nazorat.
func TestAssignmentLifecycle(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	region := 1710
	executor := "togkon"
	org, err := e.auth.EnsureOrg(ctx, auth.NewOrg{Name: "Sinov vazirligi", Kind: "ministry", Executor: &executor})
	if err != nil {
		t.Fatal(err)
	}
	e.addUser(t, auth.NewUser{Login: "qashqa", FullName: "Hududiy", Role: auth.Regional, Region: &region})
	other := 1733
	e.addUser(t, auth.NewUser{Login: "boshqa", FullName: "Boshqa hudud", Role: auth.Regional, Region: &other})
	e.addUser(t, auth.NewUser{Login: "vazirlik", FullName: "Vazirlik", Role: auth.Agency, OrgID: &org})

	operator, regional, stranger, agency := e.client(t), e.client(t), e.client(t), e.client(t)
	operator.login("operator")
	regional.login("qashqa")
	stranger.login("boshqa")
	agency.login("vazirlik")
	doc := e.documentID(t, "PQ-96") // Qashqadaryo
	path := "/api/v1/documents/" + doc

	var before []item
	regional.do("GET", "/api/v1/assignments", nil, &before)
	if len(before) != 0 {
		t.Fatalf("yuborilmagan hujjat ko'rinib qoldi: %d topshiriq", len(before))
	}
	if res := regional.do("GET", "/api/v1/assignments/"+doc, nil, nil); res.StatusCode != 404 {
		t.Errorf("yuborilmagan hujjat: %d", res.StatusCode)
	}
	if res := regional.do("GET", path, nil, nil); res.StatusCode != 403 {
		t.Errorf("hududiy foydalanuvchi operator sahifasiga kirdi: %d", res.StatusCode)
	}
	if res := operator.do("GET", "/api/v1/assignments", nil, nil); res.StatusCode != 403 {
		t.Errorf("operator oluvchi sahifasiga kirdi: %d", res.StatusCode)
	}

	// Operator bitta topshiriqni o'chiradi, birini tuzatadi.
	var full struct {
		Tasks []struct {
			ID        int64  `json:"id"`
			Clause    string `json:"clause"`
			Direction string `json:"direction"`
			Active    bool   `json:"active"`
			Edited    bool   `json:"edited"`
			Deadline  string `json:"deadline"`
			Regions   []int  `json:"regions"`
		} `json:"tasks"`
		Control []item `json:"control"`
	}
	operator.do("GET", path, nil, &full)
	if len(full.Tasks) < 20 {
		t.Fatalf("%d topshiriq ajratildi", len(full.Tasks))
	}
	edit := func(i int, body item) int {
		return operator.do("PATCH", fmt.Sprintf("/api/v1/tasks/%d", full.Tasks[i].ID), body, nil).StatusCode
	}
	if got := edit(0, item{"active": false, "lead": []string{"h-1710"}, "regions": []int{1710}}); got != 204 {
		t.Fatalf("o'chirish: %d", got)
	}
	if got := edit(1, item{"active": true, "lead": []string{"togkon"}, "co": []string{"h-1710"}, "deadline": "2027-03-01",
		"direction": "RI", "regions": []int{1710}}); got != 204 {
		t.Fatalf("tuzatish: %d", got)
	}
	for name, body := range map[string]item{
		"ijrochi":   {"active": true, "lead": []string{"yoq"}},
		"hudud":     {"active": true, "regions": []int{9999}},
		"yo'nalish": {"active": true, "direction": "ZZ"},
		"muddat":    {"active": true, "deadline": "ertaga"},
	} {
		if got := edit(2, body); got != 422 {
			t.Errorf("noto'g'ri %s qabul qilindi: %d", name, got)
		}
	}
	operator.do("GET", path, nil, &full)
	if x := full.Tasks[1]; !x.Edited || x.Direction != "RI" || x.Deadline != "2027-03-01" || full.Tasks[0].Active {
		t.Errorf("tuzatish saqlanmadi: %+v", x)
	}

	var sent map[string]int
	if res := operator.do("POST", path+"/send", nil, &sent); res.StatusCode != 200 || sent["recipients"] != 2 {
		t.Fatalf("yuborish: %d %v", res.StatusCode, sent)
	}
	if res := operator.do("POST", path+"/send", nil, nil); res.StatusCode != 409 {
		t.Errorf("ikkinchi marta yuborildi: %d", res.StatusCode)
	}
	if got := edit(2, item{"active": true}); got != 409 {
		t.Errorf("yuborilgan hujjat tuzatildi: %d", got)
	}

	// Hududiy nazoratchi faqat o'z hududidagi faol topshiriqlarni, vazirlik faqat o'zinikini ko'radi.
	var mine, theirs, none []item
	regional.do("GET", "/api/v1/assignments", nil, &mine)
	agency.do("GET", "/api/v1/assignments", nil, &theirs)
	stranger.do("GET", "/api/v1/assignments", nil, &none)
	if len(mine) != len(full.Tasks)-1 || len(none) != 0 {
		t.Errorf("hududiy: %d (kutilgan %d), boshqa hudud: %d", len(mine), len(full.Tasks)-1, len(none))
	}
	if len(theirs) != 2 {
		t.Errorf("vazirlik topshiriqlari: %d, kutilgan 2 (7-band va tuzatilgan band)", len(theirs))
	}
	for _, x := range theirs {
		if x["own"] != true {
			t.Errorf("vazirlik ijrochi deb belgilanmadi: %v", x["clause"])
		}
	}
	if res := stranger.do("POST", "/api/v1/assignments/"+doc+"/ack", item{"password": testPassword}, nil); res.StatusCode != 404 {
		t.Errorf("begona foydalanuvchi tanishdi: %d", res.StatusCode)
	}

	var notices struct {
		Unread int    `json:"unread"`
		Items  []item `json:"items"`
	}
	regional.do("GET", "/api/v1/notices", nil, &notices)
	if notices.Unread != 1 || notices.Items[0]["kind"] != "new" {
		t.Fatalf("xabarnoma: %+v", notices)
	}

	// Ochish tanishish emas; hududiy nazoratchi imzosiz tanisha olmaydi.
	ack := "/api/v1/assignments/" + doc
	if res := regional.do("POST", ack+"/open", nil, nil); res.StatusCode != 204 {
		t.Fatalf("ochish: %d", res.StatusCode)
	}
	if res := regional.do("POST", ack+"/ack", item{"password": "noto'g'ri"}, nil); res.StatusCode != 422 {
		t.Errorf("noto'g'ri imzo qabul qilindi: %d", res.StatusCode)
	}
	var one item
	regional.do("GET", ack, nil, &one)
	if one["opened_at"] == nil || one["acked_at"] != nil {
		t.Errorf("ochilgan holat: %v %v", one["opened_at"], one["acked_at"])
	}
	for range 2 { // takroriy bosish ikkinchi imzo hosil qilmaydi
		if res := regional.do("POST", ack+"/ack", item{"password": testPassword}, nil); res.StatusCode != 204 {
			t.Fatalf("tanishish: %d", res.StatusCode)
		}
	}
	if res := agency.do("POST", ack+"/ack", nil, nil); res.StatusCode != 204 {
		t.Errorf("idoraviy tanishish: %d", res.StatusCode)
	}
	var signatures int
	_ = e.pool.QueryRow(ctx, `SELECT count(*) FROM audit.signature WHERE object_type = 'legal_document'`).Scan(&signatures)
	if signatures != 1 {
		t.Errorf("%d imzo, kutilgan 1", signatures)
	}
	regional.do("GET", "/api/v1/notices", nil, &notices)
	if notices.Unread != 0 {
		t.Errorf("tanishgandan keyin %d o'qilmagan xabar", notices.Unread)
	}
	operator.do("GET", path, nil, &full)
	if len(full.Control) != 2 {
		t.Fatalf("nazorat jadvali: %v", full.Control)
	}
	for _, c := range full.Control {
		if c["acked_at"] == nil || c["signed"] != (c["role"] == "regional") {
			t.Errorf("nazorat qatori: %v", c)
		}
	}

	// Matn manbada o'zgarsa, hujjat tekshiruvga qaytadi va qayta tanishish kerak bo'ladi.
	if _, err := e.pool.Exec(ctx, `UPDATE legal.document SET revision = revision + 1, status = 'new' WHERE id = $1`, doc); err != nil {
		t.Fatal(err)
	}
	operator.do("POST", path+"/send", nil, nil)
	one = nil
	regional.do("GET", ack, nil, &one)
	if one["acked_at"] != nil {
		t.Error("eski tahrirdagi tanishish yangi tahrirga o'tib qoldi")
	}
	regional.do("GET", "/api/v1/notices", nil, &notices)
	if notices.Unread != 1 || notices.Items[0]["kind"] != "changed" {
		t.Errorf("o'zgarish xabari: %+v", notices)
	}
}

func TestDocumentsPublicAndPositions(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	region := 1710
	e.addUser(t, auth.NewUser{Login: "qashqa", FullName: "Hududiy", Role: auth.Regional, Region: &region})
	operator, regional, anon := e.client(t), e.client(t), e.client(t)
	operator.login("operator")
	regional.login("qashqa")
	doc := e.documentID(t, "PQ-96")

	var public []item
	anon.do("GET", "/api/v1/regions/1710/documents", nil, &public)
	if len(public) != 0 {
		t.Errorf("tekshirilmagan hujjat ochiq qismda: %d", len(public))
	}
	operator.do("POST", "/api/v1/documents/"+doc+"/send", nil, nil)
	anon.do("GET", "/api/v1/regions/1710/documents", nil, &public)
	if len(public) != 1 || public[0]["number"] != "PQ-96" {
		t.Errorf("hudud hujjatlari: %v", public)
	}
	for _, p := range []string{"/api/v1/documents", "/api/v1/assignments", "/api/v1/notices"} {
		if res := anon.do("GET", p, nil, nil); res.StatusCode != http.StatusUnauthorized {
			t.Errorf("%s anonimga ochiq: %d", p, res.StatusCode)
		}
	}

	var one struct {
		Positions []struct {
			Direction string  `json:"direction"`
			Region    int     `json:"region"`
			Score     float64 `json:"score"`
			Rank      int     `json:"rank"`
			Of        int     `json:"of"`
		} `json:"positions"`
	}
	regional.do("GET", "/api/v1/assignments/"+doc, nil, &one)
	if len(one.Positions) != 0 {
		t.Error("e'lon qilinmagan natija ko'rsatildi")
	}
	run, err := e.runner.Run(ctx, calc.Request{Methodology: "1.0"})
	if err != nil {
		t.Fatal(err)
	}
	metodolog := e.client(t)
	metodolog.login("metodolog")
	if res := metodolog.do("POST", fmt.Sprintf("/api/v1/runs/%d/publish", run), item{"password": testPassword}, nil); res.StatusCode >= 300 {
		t.Fatalf("e'lon: %d", res.StatusCode)
	}
	regional.do("GET", "/api/v1/assignments/"+doc, nil, &one)
	if len(one.Positions) == 0 {
		t.Fatal("INDEX dagi o'rin qaytmadi")
	}
	for _, p := range one.Positions {
		if p.Region != 1710 || p.Rank < 1 || p.Rank > p.Of || p.Of != 14 {
			t.Errorf("o'rin: %+v", p)
		}
	}

	// Aloqasi yo'q hujjat sababsiz yopilmaydi; qayta ochish mumkin.
	other := "/api/v1/documents/" + e.documentID(t, "PQ-407")
	if res := operator.do("POST", other+"/dismiss", item{"reason": " "}, nil); res.StatusCode != 422 {
		t.Errorf("sababsiz yopildi: %d", res.StatusCode)
	}
	if res := operator.do("POST", other+"/dismiss", item{"reason": "Hududiy topshiriq yo'q"}, nil); res.StatusCode != 204 {
		t.Errorf("yopish: %d", res.StatusCode)
	}
	if res := operator.do("POST", other+"/send", nil, nil); res.StatusCode != 409 {
		t.Errorf("yopilgan hujjat yuborildi: %d", res.StatusCode)
	}
	if res := operator.do("POST", other+"/reopen", nil, nil); res.StatusCode != 204 {
		t.Errorf("qayta ochish: %d", res.StatusCode)
	}
	if res := operator.do("POST", "/api/v1/documents", item{"url": "https://example.com/docs/-1"}, nil); res.StatusCode != 422 {
		t.Errorf("begona havola qabul qilindi: %d", res.StatusCode)
	}
}
