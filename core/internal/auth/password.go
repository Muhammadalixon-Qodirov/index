package auth

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"
	"unicode"

	"golang.org/x/crypto/argon2"
)

// argon2id parametrlari (OWASP tavsiyasi: m = 19 MiB, t = 2, p = 1).
const (
	argonTime    = 2
	argonMemory  = 19 * 1024
	argonThreads = 1
	argonKeyLen  = 32
	saltLen      = 16
)

// MinPasswordLength — TT talabi.
const MinPasswordLength = 12

// ErrWeakPassword — parol siyosatiga mos emas.
var ErrWeakPassword = errors.New("parol talablarga javob bermaydi")

// CheckPolicy parol siyosatini tekshiradi: kamida 12 belgi, to'rtta belgi turidan
// (kichik harf, bosh harf, raqam, maxsus belgi) kamida uchtasi, login ni o'z ichiga olmaydi.
func CheckPolicy(password, login string) error {
	if len([]rune(password)) < MinPasswordLength {
		return fmt.Errorf("%w: kamida %d belgi bo'lishi kerak", ErrWeakPassword, MinPasswordLength)
	}
	var lower, upper, digit, other bool
	for _, r := range password {
		switch {
		case unicode.IsLower(r):
			lower = true
		case unicode.IsUpper(r):
			upper = true
		case unicode.IsDigit(r):
			digit = true
		default:
			other = true
		}
	}
	classes := 0
	for _, ok := range []bool{lower, upper, digit, other} {
		if ok {
			classes++
		}
	}
	if classes < 3 {
		return fmt.Errorf("%w: kichik harf, bosh harf, raqam va maxsus belgidan kamida uchtasi kerak", ErrWeakPassword)
	}
	if login != "" && strings.Contains(strings.ToLower(password), strings.ToLower(login)) {
		return fmt.Errorf("%w: parolda login bo'lmasligi kerak", ErrWeakPassword)
	}
	return nil
}

// HashPassword parolni PHC formatidagi argon2id xeshiga aylantiradi.
func HashPassword(password string) (string, error) {
	salt := make([]byte, saltLen)
	if _, err := rand.Read(salt); err != nil {
		return "", err
	}
	key := argon2.IDKey([]byte(password), salt, argonTime, argonMemory, argonThreads, argonKeyLen)
	b64 := base64.RawStdEncoding
	return fmt.Sprintf("$argon2id$v=%d$m=%d,t=%d,p=%d$%s$%s",
		argon2.Version, argonMemory, argonTime, argonThreads, b64.EncodeToString(salt), b64.EncodeToString(key)), nil
}

// VerifyPassword parolni xesh bilan doimiy vaqtda solishtiradi.
func VerifyPassword(password, encoded string) bool {
	parts := strings.Split(encoded, "$")
	if len(parts) != 6 || parts[1] != "argon2id" {
		return false
	}
	var m uint32
	var t uint32
	var p uint8
	if _, err := fmt.Sscanf(parts[3], "m=%d,t=%d,p=%d", &m, &t, &p); err != nil {
		return false
	}
	b64 := base64.RawStdEncoding
	salt, err := b64.DecodeString(parts[4])
	if err != nil {
		return false
	}
	want, err := b64.DecodeString(parts[5])
	if err != nil {
		return false
	}
	got := argon2.IDKey([]byte(password), salt, t, m, p, uint32(len(want)))
	return subtle.ConstantTimeCompare(got, want) == 1
}

// dummyHash — mavjud bo'lmagan login uchun ham bir xil vaqt sarflash (login sanab chiqishga qarshi).
var dummyHash, _ = HashPassword("index-dummy-password-for-timing")
