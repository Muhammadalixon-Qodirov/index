package httpapi

import (
	"net/http/httptest"
	"testing"
)

func TestClientIP(t *testing.T) {
	for _, c := range []struct {
		name  string
		trust bool
		xff   []string
		want  string
	}{
		{"proksisiz sarlavha e'tiborsiz", false, []string{"10.0.0.1"}, "192.0.2.1"},
		{"proksi qo'shgan manzil", true, []string{"198.51.100.7"}, "198.51.100.7"},
		{"mijoz soxta manzil qo'shgan", true, []string{"1.2.3.4, 198.51.100.7"}, "198.51.100.7"},
		{"takroriy sarlavha", true, []string{"1.2.3.4", "198.51.100.7"}, "198.51.100.7"},
		{"yaroqsiz qiymat", true, []string{"abc"}, "192.0.2.1"},
	} {
		r := httptest.NewRequest("GET", "/", nil) // RemoteAddr: 192.0.2.1:1234
		for _, v := range c.xff {
			r.Header.Add("X-Forwarded-For", v)
		}
		if got := (&Server{trustProxy: c.trust}).clientIP(r); got != c.want {
			t.Errorf("%s: %s, kutilgan %s", c.name, got, c.want)
		}
	}
}

func TestFromOwnWeb(t *testing.T) {
	for _, c := range []struct {
		name, remote, xff string
		trust, want       bool
	}{
		{"shu serverdagi sayt", "127.0.0.1:5000", "", true, true},
		{"nginx orqali kelgan mijoz", "127.0.0.1:5000", "198.51.100.7", true, false},
		{"soxta loopback manzil", "127.0.0.1:5000", "127.0.0.1", true, false},
		{"tashqi manzil", "198.51.100.7:5000", "", true, false},
		{"proksi rejimi o'chiq", "127.0.0.1:5000", "", false, false},
	} {
		r := httptest.NewRequest("GET", "/", nil)
		r.RemoteAddr = c.remote
		if c.xff != "" {
			r.Header.Set("X-Forwarded-For", c.xff)
		}
		if got := (&Server{trustProxy: c.trust}).fromOwnWeb(r); got != c.want {
			t.Errorf("%s: %v, kutilgan %v", c.name, got, c.want)
		}
	}
}
