package httpapi

import (
	"testing"
	"time"
)

func TestLimiterBurstAndRefill(t *testing.T) {
	now := time.Unix(0, 0)
	l := newLimiter()
	l.now = func() time.Time { return now }

	const hourly = 3600 // 1 so'rov/s, to'plam 180
	allowed := 0
	for i := 0; i < 500; i++ {
		if ok, _, _ := l.allow("ip:1", hourly); ok {
			allowed++
		}
	}
	if allowed != 180 {
		t.Fatalf("portlashda %d so'rov o'tdi, 180 kutilgan", allowed)
	}
	ok, _, wait := l.allow("ip:1", hourly)
	if ok || wait <= 0 || wait > time.Second {
		t.Fatalf("chegara: ok=%v wait=%v", ok, wait)
	}
	now = now.Add(10 * time.Second)
	allowed = 0
	for i := 0; i < 20; i++ {
		if ok, _, _ := l.allow("ip:1", hourly); ok {
			allowed++
		}
	}
	if allowed != 10 {
		t.Fatalf("10 soniyadan keyin %d so'rov o'tdi, 10 kutilgan", allowed)
	}
	if ok, _, _ := l.allow("ip:2", hourly); !ok {
		t.Fatal("boshqa mijozga ta'sir qildi")
	}
}
