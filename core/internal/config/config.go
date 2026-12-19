// Package config xizmat sozlamalarini muhit o'zgaruvchilaridan o'qiydi.
package config

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
)

type Config struct {
	DatabaseURL     string
	HTTPAddr        string
	DataDir         string
	AllowedOrigins  []string
	ShutdownTimeout time.Duration
	LogLevel        string

	// CookieSecure — sessiya cookie si faqat HTTPS orqali yuboriladi (production da true).
	CookieSecure bool
	// TrustProxy — mijoz IP manzili X-Forwarded-For dan olinadi (faqat ishonchli proksi ortida).
	TrustProxy bool
	SessionTTL time.Duration
	// AnonymousHourlyLimit — autentifikatsiyasiz mijoz (IP) uchun soatlik so'rovlar chegarasi.
	AnonymousHourlyLimit int

	SIATBaseURL string
	// SIATSyncEvery — avtomatik yuklash oralig'i (0 — o'chirilgan).
	SIATSyncEvery time.Duration

	LexBaseURL string
	// LexSyncEvery — lex.uz yangi hujjatlarini avtomatik tekshirish oralig'i (0 — o'chirilgan).
	LexSyncEvery time.Duration
	// SMTPAddr bo'sh bo'lsa, xabarnomalar faqat tizim ichida ko'rinadi.
	SMTPAddr, SMTPFrom, SMTPUser, SMTPPassword string

	// LLMURL — o'z serverimizdagi til modeli manzili (OpenAI formati, masalan http://127.0.0.1:8081/v1).
	// Bo'sh bo'lsa yordamchi savolni faqat qoidalar bilan tushunadi.
	LLMURL, LLMModel, LLMKey string
	LLMTimeout               time.Duration
}

func Load() (Config, error) {
	c := Config{
		DatabaseURL:     env("INDEX_DATABASE_URL", "postgres://index@localhost:5433/index?sslmode=disable"),
		HTTPAddr:        env("INDEX_HTTP_ADDR", ":8080"),
		DataDir:         env("INDEX_DATA_DIR", "data"),
		AllowedOrigins:  splitList(env("INDEX_ALLOWED_ORIGINS", "http://localhost:3000")),
		ShutdownTimeout: 15 * time.Second,
		LogLevel:        env("INDEX_LOG_LEVEL", "info"),
		CookieSecure:    env("INDEX_COOKIE_SECURE", "false") == "true",
		TrustProxy:      env("INDEX_TRUST_PROXY", "false") == "true",
		SessionTTL:      12 * time.Hour,
		SIATBaseURL:     env("INDEX_SIAT_BASE_URL", "https://api.siat.stat.uz"),
		LexBaseURL:      env("INDEX_LEX_BASE_URL", "https://lex.uz"),
		SMTPAddr:        env("INDEX_SMTP_ADDR", ""),
		SMTPFrom:        env("INDEX_SMTP_FROM", ""),
		SMTPUser:        env("INDEX_SMTP_USER", ""),
		SMTPPassword:    env("INDEX_SMTP_PASSWORD", ""),
		LLMURL:          env("INDEX_LLM_URL", ""),
		LLMModel:        env("INDEX_LLM_MODEL", ""),
		LLMKey:          env("INDEX_LLM_KEY", ""),
	}
	var err error
	if c.AnonymousHourlyLimit, err = positiveInt("INDEX_ANON_HOURLY_LIMIT", 3600); err != nil {
		return c, err
	}
	hours, err := positiveInt("INDEX_SESSION_TTL_HOURS", 12)
	if err != nil {
		return c, err
	}
	c.SessionTTL = time.Duration(hours) * time.Hour
	if os.Getenv("INDEX_SIAT_SYNC_HOURS") != "" {
		h, err := positiveInt("INDEX_SIAT_SYNC_HOURS", 24)
		if err != nil {
			return c, err
		}
		c.SIATSyncEvery = time.Duration(h) * time.Hour
	}
	if os.Getenv("INDEX_LEX_SYNC_HOURS") != "" {
		h, err := positiveInt("INDEX_LEX_SYNC_HOURS", 24)
		if err != nil {
			return c, err
		}
		c.LexSyncEvery = time.Duration(h) * time.Hour
	}
	seconds, err := positiveInt("INDEX_LLM_TIMEOUT_SEC", 20)
	if err != nil {
		return c, err
	}
	// API javobi 60 soniyada uziladi, model undan oldin to'xtashi kerak.
	c.LLMTimeout = time.Duration(min(seconds, 40)) * time.Second
	if c.LLMURL != "" && c.LLMModel == "" {
		return c, fmt.Errorf("INDEX_LLM_MODEL: model nomi ko'rsatilmagan")
	}
	if c.SMTPAddr != "" && c.SMTPFrom == "" {
		return c, fmt.Errorf("INDEX_SMTP_FROM: jo'natuvchi manzili ko'rsatilmagan")
	}
	if v := os.Getenv("INDEX_SHUTDOWN_TIMEOUT_SEC"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n <= 0 {
			return c, fmt.Errorf("INDEX_SHUTDOWN_TIMEOUT_SEC: musbat butun son kutilgan, %q berildi", v)
		}
		c.ShutdownTimeout = time.Duration(n) * time.Second
	}
	return c, nil
}

func positiveInt(key string, def int) (int, error) {
	v := os.Getenv(key)
	if v == "" {
		return def, nil
	}
	n, err := strconv.Atoi(v)
	if err != nil || n <= 0 {
		return 0, fmt.Errorf("%s: musbat butun son kutilgan, %q berildi", key, v)
	}
	return n, nil
}

func env(key, def string) string {
	if v, ok := os.LookupEnv(key); ok && v != "" {
		return v
	}
	return def
}

func splitList(s string) []string {
	var out []string
	for _, p := range strings.Split(s, ",") {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}
