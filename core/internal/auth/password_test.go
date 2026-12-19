package auth

import (
	"errors"
	"testing"
)

func TestCheckPolicy(t *testing.T) {
	cases := map[string]bool{
		"qisqa1A!":            false, // 12 dan kam
		"faqatkichikharflar":  false, // bitta tur
		"kichik va bosh Harf": true,  // kichik + bosh harf + bo'sh joy (maxsus belgi) — 3 tur
		"Kuchli-Parol-2026":   true,
		"sinovchi-Parol-2026": false, // loginni o'z ichiga oladi
		"Uzbekiston2030yil":   true,
		"ЎзбекистонПарол2026": true, // kirill harflari ham hisoblanadi
	}
	for pw, ok := range cases {
		err := CheckPolicy(pw, "sinovchi")
		if (err == nil) != ok {
			t.Errorf("%q: err=%v, ruxsat kutilgan=%v", pw, err, ok)
		}
		if err != nil && !errors.Is(err, ErrWeakPassword) {
			t.Errorf("%q: xato turi %v", pw, err)
		}
	}
}

func TestHashAndVerify(t *testing.T) {
	h, err := HashPassword("Kuchli-Parol-2026")
	if err != nil {
		t.Fatal(err)
	}
	h2, _ := HashPassword("Kuchli-Parol-2026")
	if h == h2 {
		t.Error("tuz (salt) ishlatilmagan")
	}
	if !VerifyPassword("Kuchli-Parol-2026", h) || VerifyPassword("Kuchli-Parol-2027", h) || VerifyPassword("x", "buzilgan") {
		t.Error("tekshiruv noto'g'ri")
	}
}

func TestSeparationOfDuties(t *testing.T) {
	if Admin.Can(PermRunsPublish) || Admin.Can(PermGoalpostApprove) {
		t.Error("administrator metodologik qaror qabul qila olmasligi kerak")
	}
	if Methodologist.Can(PermUsersManage) {
		t.Error("metodolog foydalanuvchilarni boshqara olmasligi kerak")
	}
	var anon *Principal
	if anon.Can(PermAPIKeys) {
		t.Error("anonim ruxsat oldi")
	}
}
